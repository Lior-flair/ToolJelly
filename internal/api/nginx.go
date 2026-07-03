package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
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
	if err := a.syncNginxServices(id, result); err != nil {
		fail(c, http.StatusInternalServerError, "configuration was scanned but could not be synchronized")
		return
	}
	c.JSON(http.StatusOK, result)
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
	c.JSON(http.StatusOK, files)
}

func (a *API) scanNginx(id uint) ([]nginx.ConfigFile, error) {
	dump, err := a.SSH.Run(id, nginxScanCommand)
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
	output, err := a.SSH.Run(id, "nginx -t 2>&1")
	text := strings.TrimSpace(string(output))
	lower := strings.ToLower(text)
	success := err == nil && (strings.Contains(lower, "successful") || strings.Contains(lower, "syntax is ok"))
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
	output, err := a.SSH.Run(id, "nginx -s reload 2>&1")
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

func (a *API) saveNginxFile(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input nginxFileUpdate
	if err := c.ShouldBindJSON(&input); err != nil || filepath.Ext(input.Path) != ".conf" || strings.ContainsRune(input.Content, '\x00') {
		fail(c, http.StatusBadRequest, "valid .conf path and content are required")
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
	temp := fmt.Sprintf("/tmp/zero-devops-nginx-%d-%d.conf", id, time.Now().UnixNano())
	if err := a.SSH.Upload(id, temp, strings.NewReader(input.Content)); err != nil {
		fail(c, http.StatusBadGateway, "could not upload configuration draft")
		return
	}
	defer a.SSH.Run(id, "rm -f -- "+shellQuote(temp))
	backup := temp + ".backup"
	replace := "cp -- " + shellQuote(input.Path) + " " + shellQuote(backup) + " && cat -- " + shellQuote(temp) + " > " + shellQuote(input.Path)
	if output, err := a.SSH.Run(id, replace); err != nil {
		fail(c, http.StatusBadGateway, fmt.Sprintf("could not replace configuration: %v: %s", err, output))
		return
	}
	_, _ = a.SSH.Run(id, "rm -f -- "+shellQuote(backup))
	a.invalidateCheck(id)
	c.JSON(http.StatusOK, gin.H{"saved": true})
}

func (a *API) validateAndReload(id uint) (string, string, error) {
	testRaw, testErr := a.SSH.Run(id, "nginx -t 2>&1")
	testOutput := strings.TrimSpace(string(testRaw))
	lower := strings.ToLower(testOutput)
	explicitSuccess := strings.Contains(lower, "successful") || strings.Contains(lower, "syntax is ok")
	if testErr != nil || !explicitSuccess {
		return testOutput, "", fmt.Errorf("Nginx validation failed; reload was blocked")
	}
	reloadRaw, reloadErr := a.SSH.Run(id, "nginx -s reload 2>&1")
	reloadOutput := strings.TrimSpace(string(reloadRaw))
	if reloadErr != nil {
		return testOutput, reloadOutput, fmt.Errorf("configuration is valid but Nginx reload failed")
	}
	return testOutput, reloadOutput, nil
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
