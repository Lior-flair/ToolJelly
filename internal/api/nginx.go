package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"zero-devops-shell/internal/model"
	"zero-devops-shell/internal/nginx"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const nginxScanCommand = `if command -v nginx >/dev/null 2>&1; then nginx -T 2>&1; elif [ -x /usr/sbin/nginx ]; then /usr/sbin/nginx -T 2>&1; else echo 'nginx executable not found' >&2; exit 127; fi`

func (a *API) listNginx(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	files, err := a.scanNginx(id)
	if err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	var result []nginx.ServerBlock
	for _, file := range files {
		result = append(result, nginx.Parse(file.Path, file.Content)...)
	}
	a.enrichProjectTitles(id, result)
	if err := a.syncNginxServices(id, result); err != nil {
		fail(c, http.StatusInternalServerError, "configuration was scanned but could not be synchronized")
		return
	}
	c.JSON(http.StatusOK, result)
}

func (a *API) enrichProjectTitles(id uint, blocks []nginx.ServerBlock) {
	const inspectHTML = `import base64,html,json,os,re,sys
paths=json.loads(base64.b64decode(sys.argv[1]))
result={"htmlProject":False,"projectTitle":"","titlePath":""}
for p in paths:
 if not os.path.isfile(p): continue
 result["htmlProject"]=True
 with open(p,"r",encoding="utf-8",errors="replace") as f: text=f.read(2097152)
 m=re.search(r"<title\b[^>]*>(.*?)</title\s*>",text,re.I|re.S)
 if m:
  result["projectTitle"]=html.unescape(m.group(1)).strip(); result["titlePath"]=p
  break
print(json.dumps(result))`
	rt := a.runtimeFor(id)
	for index := range blocks {
		b := &blocks[index]
		b.Container = rt.name
		b.HostPort = rt.port(b.ListenPort)
		_, _, err := rt.siteRoot(b.RootPath)
		b.ReadOnly = err != nil
		originals := map[string]string{}
		var candidates []string
		for _, p := range nginx.HTMLCandidates(*b) {
			if host, e := rt.mapped(p, false); e == nil {
				candidates = append(candidates, host)
				originals[host] = p
			}
		}
		if len(candidates) == 0 {
			continue
		}
		raw, _ := json.Marshal(candidates)
		encoded := base64.StdEncoding.EncodeToString(raw)
		output, err := a.SSH.Run(id, "python3 -c "+shellQuote(inspectHTML)+" "+shellQuote(encoded))
		if err != nil {
			continue
		}
		var result struct {
			HTMLProject  bool   `json:"htmlProject"`
			ProjectTitle string `json:"projectTitle"`
			TitlePath    string `json:"titlePath"`
		}
		if json.Unmarshal(output, &result) == nil {
			blocks[index].HTMLProject = result.HTMLProject
			blocks[index].ProjectTitle = result.ProjectTitle
			blocks[index].TitlePath = originals[result.TitlePath]
		}
	}
}

func (a *API) listNginxFiles(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	files, err := a.scanNginx(id)
	if err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	rt := a.runtimeFor(id)
	for i := range files {
		_, e := rt.mapped(files[i].Path, true)
		files[i].ReadOnly = e != nil
	}
	c.JSON(http.StatusOK, files)
}

func (a *API) scanNginx(id uint) ([]nginx.ConfigFile, error) {
	dump, err := a.runNginx(id, "-T")
	files := nginx.ParseDump(string(dump))
	if err != nil && len(files) == 0 {
		return nil, fmt.Errorf("could not expand Nginx configuration: %v", err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("nginx -T returned no configuration files")
	}
	return files, nil
}

func (a *API) scanAndSyncNginx(id uint) ([]nginx.ServerBlock, error) {
	files, err := a.scanNginx(id)
	if err != nil {
		return nil, err
	}
	var blocks []nginx.ServerBlock
	for _, file := range files {
		blocks = append(blocks, nginx.Parse(file.Path, file.Content)...)
	}
	if err := a.syncNginxServices(id, blocks); err != nil {
		return nil, err
	}
	return blocks, nil
}

func (a *API) syncNginxServices(serverID uint, blocks []nginx.ServerBlock) error {
	return a.DB.Transaction(func(tx *gorm.DB) error {
		var existing []model.NginxService
		if err := tx.Where("server_id = ?", serverID).Find(&existing).Error; err != nil {
			return err
		}
		bySource := make(map[string]model.NginxService, len(existing))
		for _, record := range existing {
			bySource[fmt.Sprintf("%s\x00%d", record.File, record.BlockIndex)] = record
		}
		for _, block := range blocks {
			sum := sha256.Sum256([]byte(block.Raw))
			record := model.NginxService{
				ServerID: serverID, File: block.File, BlockIndex: block.Index,
				ListenPort: block.ListenPort, RootPath: block.RootPath, HasProxy: block.HasProxy,
				Raw: block.Raw, ContentSHA: hex.EncodeToString(sum[:]),
			}
			key := fmt.Sprintf("%s\x00%d", block.File, block.Index)
			if old, found := bySource[key]; found {
				delete(bySource, key)
				if old.ContentSHA == record.ContentSHA && old.ListenPort == record.ListenPort && old.RootPath == record.RootPath && old.HasProxy == record.HasProxy {
					continue
				}
				record.ID = old.ID
				if err := tx.Save(&record).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
		}
		for _, stale := range bySource {
			if err := tx.Delete(&stale).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func nginxFingerprint(files []nginx.ConfigFile) string {
	hash := sha256.New()
	for _, file := range files {
		_, _ = hash.Write([]byte(file.Path))
		_, _ = hash.Write([]byte{0})
		_, _ = hash.Write([]byte(file.Content))
		_, _ = hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func (a *API) invalidateCheck(id uint) {
	a.checkMu.Lock()
	delete(a.checks, id)
	a.checkMu.Unlock()
}

func (a *API) checkNginx(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	output, err := a.runNginx(id, "-t")
	text := strings.TrimSpace(string(output))
	success := nginxTestSucceeded(text, err)
	if !success {
		a.invalidateCheck(id)
		c.JSON(http.StatusOK, gin.H{"success": false, "output": text})
		return
	}
	files, scanErr := a.scanNginx(id)
	if scanErr != nil {
		a.invalidateCheck(id)
		fail(c, http.StatusBadGateway, scanErr.Error())
		return
	}
	tokenBytes := make([]byte, 24)
	if _, err := rand.Read(tokenBytes); err != nil {
		fail(c, http.StatusInternalServerError, "could not create validation token")
		return
	}
	token := hex.EncodeToString(tokenBytes)
	a.checkMu.Lock()
	a.checks[id] = nginxCheck{Token: token, Fingerprint: nginxFingerprint(files), ExpiresAt: time.Now().Add(5 * time.Minute)}
	a.checkMu.Unlock()
	c.JSON(http.StatusOK, gin.H{"success": true, "output": text, "token": token})
}

type reloadInput struct {
	Token string `json:"token" binding:"required"`
}

func (a *API) reloadNginx(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input reloadInput
	if err := c.ShouldBindJSON(&input); err != nil {
		fail(c, http.StatusBadRequest, "a successful check token is required")
		return
	}
	a.checkMu.Lock()
	check, exists := a.checks[id]
	delete(a.checks, id)
	a.checkMu.Unlock()
	if !exists || check.Token != input.Token || time.Now().After(check.ExpiresAt) {
		fail(c, http.StatusConflict, "run a successful Nginx check before reloading")
		return
	}
	files, err := a.scanNginx(id)
	if err != nil || nginxFingerprint(files) != check.Fingerprint {
		fail(c, http.StatusConflict, "configuration changed after the last check; check again")
		return
	}
	output, err := a.runNginx(id, "-s reload")
	text := strings.TrimSpace(string(output))
	if err != nil {
		c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": "Nginx reload failed", "output": text})
		return
	}
	c.JSON(http.StatusOK, gin.H{"reloaded": true, "output": text})
}

type rootUpdate struct {
	File    string `json:"file" binding:"required"`
	Index   int    `json:"index" binding:"min=0"`
	OldRoot string `json:"oldRoot" binding:"required"`
	NewRoot string `json:"newRoot" binding:"required"`
}

type projectTitleUpdate struct {
	File      string `json:"file" binding:"required"`
	Index     int    `json:"index" binding:"min=0"`
	TitlePath string `json:"titlePath" binding:"required"`
	OldTitle  string `json:"oldTitle"`
	NewTitle  string `json:"newTitle"`
}

func (a *API) updateProjectTitle(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input projectTitleUpdate
	if err := c.ShouldBindJSON(&input); err != nil || len(input.NewTitle) > 512 ||
		strings.ContainsRune(input.NewTitle, '\x00') {
		fail(c, http.StatusBadRequest, "valid project title details are required")
		return
	}
	files, err := a.scanNginx(id)
	if err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	allowed := false
	for _, file := range files {
		for _, block := range nginx.Parse(file.Path, file.Content) {
			if block.File != input.File || block.Index != input.Index {
				continue
			}
			for _, candidate := range nginx.HTMLCandidates(block) {
				if candidate == input.TitlePath {
					allowed = true
					break
				}
			}
		}
	}
	if !allowed {
		fail(c, http.StatusConflict, "the HTML entry file no longer belongs to this Nginx service")
		return
	}
	input.TitlePath, err = a.runtimeFor(id).mapped(input.TitlePath, true)
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	if e := a.checkWrite(id, input.TitlePath); e != nil {
		fail(c, 409, e.Error())
		return
	}
	payload, _ := json.Marshal(input)
	encoded := base64.StdEncoding.EncodeToString(payload)
	const replaceTitle = `import base64,html,json,os,re,sys,tempfile
p=json.loads(base64.b64decode(sys.argv[1])); target=p["titlePath"]
with open(target,"r",encoding="utf-8",errors="strict") as f: text=f.read()
m=re.search(r"<title\b[^>]*>(.*?)</title\s*>",text,re.I|re.S)
assert m is not None,"title tag is missing"
assert html.unescape(m.group(1)).strip()==p["oldTitle"],"title changed since it was scanned"
replacement=m.group(0)[:m.start(1)-m.start(0)]+html.escape(p["newTitle"],quote=False)+m.group(0)[m.end(1)-m.start(0):]
updated=text[:m.start()]+replacement+text[m.end():]
fd,temp=tempfile.mkstemp(prefix=".zero-title-",dir=os.path.dirname(target))
try:
 with os.fdopen(fd,"w",encoding="utf-8") as f: f.write(updated)
 os.chmod(temp,os.stat(target).st_mode); os.replace(temp,target)
except:
 try: os.unlink(temp)
 except: pass
 raise`
	if output, err := a.SSH.Run(id, "python3 -c "+shellQuote(replaceTitle)+" "+shellQuote(encoded)); err != nil {
		fail(c, http.StatusBadGateway, fmt.Sprintf("could not update project title: %v: %s", err, output))
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

func (a *API) updateRoot(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input rootUpdate
	if err := c.ShouldBindJSON(&input); err != nil || !safeNginxFile(input.File) || !safeRoot(input.NewRoot) {
		fail(c, http.StatusBadRequest, "invalid file or root path")
		return
	}
	rt := a.runtimeFor(id)
	mapped, err := rt.mapped(input.File, true)
	if err != nil {
		fail(c, 409, err.Error())
		return
	}
	if _, err = rt.mapped(input.NewRoot, false); err != nil {
		fail(c, 409, err.Error())
		return
	}
	if e := a.checkWrite(id, mapped); e != nil {
		fail(c, 409, e.Error())
		return
	}
	input.File = mapped
	payload, _ := json.Marshal(map[string]any{"file": input.File, "index": input.Index, "old": input.OldRoot, "new": input.NewRoot})
	backup := fmt.Sprintf("/tmp/zero-devops-root-%d-%d.backup", id, time.Now().UnixNano())
	script := `cp -- ` + shellQuote(input.File) + " " + shellQuote(backup) + ` && python3 -c ` + shellQuote(`import json,re,sys
p=json.loads(sys.argv[1]); s=open(p["file"]).read()
starts=list(re.finditer(r"\bserver\s*\{",s)); start=starts[p["index"]].start(); depth=0; end=None
for i in range(starts[p["index"]].end()-1,len(s)):
 depth += (s[i]=="{")-(s[i]=="}")
 if depth==0: end=i+1; break
b=s[start:end]; old=re.escape(p["old"]); b,n=re.subn(r"(?m)^(\s*root\s+)"+old+r"(\s*;)",r"\g<1>"+p["new"]+r"\2",b,count=1)
assert n==1,"root directive changed or missing"
open(p["file"],"w").write(s[:start]+b+s[end:])`) + " " + shellQuote(string(payload))
	if output, err := a.SSH.Run(id, script); err != nil {
		fail(c, http.StatusBadGateway, fmt.Sprintf("%v: %s", err, output))
		return
	}
	_, _ = a.SSH.Run(id, "rm -f -- "+shellQuote(backup))
	a.invalidateCheck(id)
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

type nginxFileUpdate struct {
	Path    string `json:"path" binding:"required"`
	Content string `json:"content"`
}

type proxyLocationUpdate struct {
	File        string `json:"file" binding:"required"`
	Index       int    `json:"index" binding:"min=0"`
	OldLocation string `json:"oldLocation"`
	Location    string `json:"location" binding:"required"`
	Upstream    string `json:"upstream" binding:"required"`
	Content     string `json:"content"`
}

type nginxServerBlockUpdate struct {
	File    string `json:"file" binding:"required"`
	Index   int    `json:"index" binding:"min=0"`
	Content string `json:"content" binding:"required"`
}

var proxyLocationPathRE = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*$`)

func validProxyTarget(value string) bool {
	value = strings.TrimSpace(value)
	if strings.ContainsAny(value, "$;{} \t\r\n") {
		return false
	}
	parsed, err := url.ParseRequestURI(value)
	return err == nil && parsed.Host != "" && parsed.User == nil && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

func (a *API) updateProxyLocation(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input proxyLocationUpdate
	if err := c.ShouldBindJSON(&input); err != nil || !proxyLocationPathRE.MatchString(input.Location) || !validProxyTarget(input.Upstream) || len(input.Content) > 512*1024 || strings.ContainsRune(input.Content, '\x00') {
		fail(c, http.StatusBadRequest, "a valid location path and HTTP(S) proxy target are required")
		return
	}
	files, err := a.scanNginx(id)
	if err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	for _, file := range files {
		if file.Path != input.File {
			continue
		}
		blocks := nginx.Parse(file.Path, file.Content)
		if input.Index < 0 || input.Index >= len(blocks) {
			break
		}
		updatedBlock, updateErr := nginx.UpsertProxyLocationContent(blocks[input.Index].Raw, input.OldLocation, input.Location, input.Upstream, input.Content)
		if updateErr != nil {
			fail(c, http.StatusConflict, updateErr.Error())
			return
		}
		updatedFile, replaceErr := nginx.ReplaceServerBlock(file.Content, input.Index, updatedBlock)
		if replaceErr != nil {
			fail(c, http.StatusConflict, replaceErr.Error())
			return
		}
		if replaceErr = a.replaceNginxFile(id, input.File, updatedFile); replaceErr != nil {
			fail(c, http.StatusBadGateway, replaceErr.Error())
			return
		}
		a.invalidateCheck(id)
		c.JSON(http.StatusOK, gin.H{"updated": true})
		return
	}
	fail(c, http.StatusConflict, "the selected Nginx server block is no longer active")
}

func (a *API) saveNginxServerBlock(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input nginxServerBlockUpdate
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Content) > 1024*1024 || strings.ContainsRune(input.Content, '\x00') {
		fail(c, http.StatusBadRequest, "valid server configuration is required")
		return
	}
	parsed := nginx.Parse(input.File, input.Content)
	if len(parsed) != 1 || strings.TrimSpace(parsed[0].Raw) != strings.TrimSpace(input.Content) {
		fail(c, http.StatusBadRequest, "content must contain exactly one complete server block")
		return
	}
	files, err := a.scanNginx(id)
	if err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	for _, file := range files {
		if file.Path != input.File {
			continue
		}
		blocks := nginx.Parse(file.Path, file.Content)
		if input.Index < 0 || input.Index >= len(blocks) {
			break
		}
		updatedFile, replaceErr := nginx.ReplaceServerBlock(file.Content, input.Index, strings.TrimSpace(input.Content))
		if replaceErr != nil {
			fail(c, http.StatusConflict, replaceErr.Error())
			return
		}
		if replaceErr = a.replaceNginxFile(id, input.File, updatedFile); replaceErr != nil {
			fail(c, http.StatusBadGateway, replaceErr.Error())
			return
		}
		a.invalidateCheck(id)
		c.JSON(http.StatusOK, gin.H{"saved": true})
		return
	}
	fail(c, http.StatusConflict, "the selected Nginx server block is no longer active")
}

func (a *API) saveNginxFile(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input nginxFileUpdate
	if err := c.ShouldBindJSON(&input); err != nil || strings.ContainsRune(input.Content, '\x00') || len(input.Content) > 4*1024*1024 {
		fail(c, http.StatusBadRequest, "valid configuration path and content are required")
		return
	}
	files, err := a.scanNginx(id)
	if err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	active := false
	for _, file := range files {
		if file.Path == input.Path {
			active = true
			break
		}
	}
	if !active {
		fail(c, http.StatusForbidden, "only active Nginx source files can be edited")
		return
	}
	if err := a.replaceNginxFile(id, input.Path, input.Content); err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	a.invalidateCheck(id)
	c.JSON(http.StatusOK, gin.H{"saved": true})
}

func (a *API) replaceNginxFile(id uint, filePath string, content string) error {
	mapped, e := a.runtimeFor(id).mapped(filePath, true)
	if e != nil {
		return e
	}
	if e := a.checkWrite(id, mapped); e != nil {
		return e
	}
	filePath = mapped
	temp := fmt.Sprintf("/tmp/zero-devops-nginx-%d-%d.conf", id, time.Now().UnixNano())
	if err := a.SSH.Upload(id, temp, strings.NewReader(content)); err != nil {
		return fmt.Errorf("could not upload configuration draft: %w", err)
	}
	defer a.SSH.Run(id, "rm -f -- "+shellQuote(temp))
	backup := temp + ".backup"
	replace := "cp -- " + shellQuote(filePath) + " " + shellQuote(backup) + " && cat -- " + shellQuote(temp) + " > " + shellQuote(filePath)
	if output, err := a.SSH.Run(id, replace); err != nil {
		return fmt.Errorf("could not replace configuration: %v: %s", err, output)
	}
	_, _ = a.SSH.Run(id, "rm -f -- "+shellQuote(backup))
	return nil
}

func (a *API) validateAndReload(id uint) (string, string, error) {
	testRaw, testErr := a.runNginx(id, "-t")
	testOutput := strings.TrimSpace(string(testRaw))
	if !nginxTestSucceeded(testOutput, testErr) {
		return testOutput, "", fmt.Errorf("Nginx validation failed; reload was blocked")
	}
	reloadRaw, reloadErr := a.runNginx(id, "-s reload")
	reloadOutput := strings.TrimSpace(string(reloadRaw))
	if reloadErr != nil {
		return testOutput, reloadOutput, fmt.Errorf("configuration is valid but Nginx reload failed")
	}
	return testOutput, reloadOutput, nil
}

func nginxTestSucceeded(output string, commandErr error) bool {
	lower := strings.ToLower(output)
	return commandErr == nil && strings.Contains(lower, "syntax is ok") && strings.Contains(lower, "successful")
}

func failWithOutput(c *gin.Context, err error, testOutput, reloadOutput string) {
	c.AbortWithStatusJSON(http.StatusBadGateway, gin.H{"error": err.Error(), "testOutput": testOutput, "reloadOutput": reloadOutput})
}

func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" }
func safeNginxFile(value string) bool {
	return strings.HasPrefix(value, "/etc/nginx/") && strings.HasSuffix(value, ".conf")
}
func safeRoot(value string) bool {
	return strings.HasPrefix(value, "/") && !strings.ContainsAny(value, "\r\n\x00")
}
