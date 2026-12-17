package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"zero-devops-shell/internal/model"
	"zero-devops-shell/internal/nginx"

	"github.com/gin-gonic/gin"
)

type proxyRule struct {
	Path   string `json:"path"`
	Target string `json:"target"`
}

type deploymentInput struct {
	Port    int         `json:"port"`
	Root    string      `json:"root"`
	Proxies []proxyRule `json:"proxies"`
	Mode    string      `json:"mode"`
}

type deploymentSuggestionInput struct {
	ReferencePort int    `json:"referencePort"`
	ReferenceRoot string `json:"referenceRoot"`
	SiteName      string `json:"siteName"`
	Port          *int   `json:"port"`
}

var siteNameRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{1,31}$`)

const defaultSiteParent = "/var/www"
const defaultSiteTemplate = `server {
    listen 8080;
    server_name _;
    root /var/www/site;
    index index.html;
    location / {
        try_files $uri $uri/ /index.html;
    }
}
`

var defaultSiteRootRE = regexp.MustCompile("^" + defaultSiteParent + "/[a-z][a-z0-9-]{1,31}(-[0-9a-f]{4})?$")

func (input deploymentSuggestionInput) base() (string, int, error) {
	if input.ReferencePort == 0 && input.ReferenceRoot == "" {
		// selectDeploymentPort starts at reference + 1.
		return defaultSiteParent, 8079, nil
	}
	parent := path.Dir(strings.TrimRight(input.ReferenceRoot, "/"))
	if input.ReferencePort < 1 || input.ReferencePort > 65535 || !safeRoot(input.ReferenceRoot) || parent == "/" || parent == "." {
		return "", 0, errors.New("参考网站的端口或目录无效，请重新选择或直接新建")
	}
	return parent, input.ReferencePort, nil
}

func (a *API) suggestDeployment(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input deploymentSuggestionInput
	if err := c.ShouldBindJSON(&input); err != nil || !siteNameRE.MatchString(input.SiteName) {
		fail(c, http.StatusBadRequest, "请输入 2–32 位网站英文名称")
		return
	}

	parent, reference, err := input.base()
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	if input.Port != nil && (*input.Port < 1 || *input.Port > 65535) {
		fail(c, http.StatusBadRequest, "端口需为 1–65535 的整数")
		return
	}

	blocks, err := a.scanAndSyncNginx(id)
	if err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	used := make(map[int]bool, len(blocks))
	for _, block := range blocks {
		if block.ListenPort > 0 {
			used[block.ListenPort] = true
		}
	}

	rt := a.runtimeFor(id)
	parent = rt.siteParent(parent)
	var firewallKind string
	var firewallEnabled bool
	if rt.container == "" || rt.hostNetwork {
		firewallKind, firewallEnabled = a.remoteFirewallState(id)
	}
	port, portErr := selectDeploymentPort(reference, input.Port, used, func(candidate int) bool {
		return !firewallEnabled || a.remoteFirewallAllows(id, firewallKind, candidate)
	})
	if rt.container != "" && !rt.hostNetwork {
		port, portErr = rt.suggestPort(reference, input.Port, used)
	}
	if portErr != nil {
		fail(c, http.StatusConflict, portErr.Error())
		return
	}
	portAllowed := true

	baseName := strings.ToLower(input.SiteName)
	root := path.Join(parent, baseName)
	renamed := false
	for attempt := 0; attempt < 8; attempt++ {
		host, e := rt.mapped(root, true)
		if e != nil {
			fail(c, 409, e.Error())
			return
		}
		output, runErr := a.SSH.Run(id, `if [ -e `+shellQuote(host)+` ]; then echo exists; else echo available; fi`)
		if runErr != nil {
			fail(c, http.StatusBadGateway, "could not inspect the destination directory")
			return
		}
		if strings.TrimSpace(string(output)) == "available" {
			c.JSON(http.StatusOK, gin.H{
				"hostPort": rt.port(port), "port": port, "root": root, "renamed": renamed,
				"firewallEnabled": firewallEnabled, "firewallKind": firewallKind, "portAllowed": portAllowed,
			})
			return
		}
		suffix := make([]byte, 2)
		if _, err := rand.Read(suffix); err != nil {
			fail(c, http.StatusInternalServerError, "could not generate a unique site directory")
			return
		}
		root = path.Join(parent, baseName+"-"+hex.EncodeToString(suffix))
		renamed = true
	}
	fail(c, http.StatusConflict, "could not find a unique destination directory")
}

func selectDeploymentPort(reference int, custom *int, used map[int]bool, allowed func(int) bool) (int, error) {
	if custom != nil {
		if *custom < 1 || *custom > 65535 {
			return 0, errors.New("端口需为 1–65535 的整数")
		}
		if used[*custom] {
			return 0, errors.New("自定义端口已被 Nginx 占用，请选择其他端口")
		}
		if !allowed(*custom) {
			return 0, errors.New("防火墙尚未放行自定义端口，请先放行或选择其他端口")
		}
		return *custom, nil
	}
	for distance := 1; distance <= 100; distance++ {
		for _, candidate := range []int{reference + distance, reference - distance} {
			if candidate >= 1 && candidate <= 65535 && !used[candidate] && allowed(candidate) {
				return candidate, nil
			}
		}
	}
	return 0, errors.New("附近没有未占用且已被防火墙放行的端口，请在高级选项中自定义端口")
}

func (a *API) remoteFirewallState(id uint) (string, bool) {
	output, _ := a.SSH.Run(id, `if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -qi '^Status: active'; then echo ufw; elif command -v firewall-cmd >/dev/null 2>&1 && firewall-cmd --state 2>/dev/null | grep -qi running; then echo firewalld; else echo inactive; fi`)
	kind := strings.TrimSpace(string(output))
	return kind, kind == "ufw" || kind == "firewalld"
}

func (a *API) remoteFirewallAllows(id uint, kind string, port int) bool {
	var command string
	switch kind {
	case "ufw":
		command = fmt.Sprintf(`ufw status 2>/dev/null | grep -Eq '^[[:space:]]*%d(/tcp)?([[:space:]]|$).*ALLOW'`, port)
	case "firewalld":
		command = fmt.Sprintf(`firewall-cmd --quiet --query-port=%d/tcp`, port)
	default:
		return true
	}
	_, err := a.SSH.Run(id, command)
	return err == nil
}

func (a *API) validateDeployment(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input deploymentInput
	if err := c.ShouldBindJSON(&input); err != nil || input.Port < 1 || input.Port > 65535 || !safeRoot(input.Root) {
		fail(c, http.StatusBadRequest, "valid port and absolute root path are required")
		return
	}
	rt := a.runtimeFor(id)
	host, e := rt.mapped(input.Root, true)
	if e != nil {
		fail(c, 409, e.Error())
		return
	}
	input.Root = host
	blocks, e := a.scanAndSyncNginx(id)
	if e != nil {
		fail(c, 502, e.Error())
		return
	}
	used := rt.port(input.Port) == 0
	for _, b := range blocks {
		if b.ListenPort == input.Port {
			used = true
		}
	}
	pathOutput, _ := a.SSH.Run(id, `if [ -d `+shellQuote(input.Root)+` ]; then if [ -n "$(find `+shellQuote(input.Root)+` -mindepth 1 -maxdepth 1 -print -quit)" ]; then echo nonempty; else echo empty; fi; elif [ -e `+shellQuote(input.Root)+` ]; then echo file; else echo missing; fi`)
	c.JSON(http.StatusOK, gin.H{"portInUse": used, "pathState": strings.TrimSpace(string(pathOutput))})
}

func (a *API) deploy(c *gin.Context) { a.publishDeployment(c, nil) }

func (a *API) publishDeployment(c *gin.Context, release *projectRelease) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	port, _ := strconv.Atoi(c.PostForm("port"))
	root, mode := c.PostForm("root"), c.DefaultPostForm("mode", "create")
	buildMode := c.DefaultPostForm("buildMode", "auto")
	rt := a.runtimeFor(id)
	hostRoot, _, mapErr := rt.siteRoot(root)
	if mapErr != nil {
		fail(c, 409, mapErr.Error())
		return
	}
	if mode == "create" && rt.port(port) == 0 {
		fail(c, 409, "请先在 Docker 中发布该容器端口")
		return
	}
	var template *nginx.ServerBlock
	var configCandidates []string
	if (mode != "create" && mode != "replace") || (mode == "create" && (port < 1 || port > 65535 || !safeRoot(root))) {
		fail(c, http.StatusBadRequest, "invalid deployment parameters")
		return
	}
	if mode == "replace" {
		serviceFile := c.PostForm("serviceFile")
		serviceIndex, indexErr := strconv.Atoi(c.PostForm("serviceIndex"))
		if serviceFile == "" || serviceIndex < 0 || indexErr != nil {
			fail(c, http.StatusBadRequest, "an existing Nginx service must be selected")
			return
		}
		files, scanErr := a.scanNginx(id)
		if scanErr != nil {
			fail(c, http.StatusBadGateway, scanErr.Error())
			return
		}
		found := false
		for _, file := range files {
			for _, block := range nginx.Parse(file.Path, file.Content) {
				if block.File == serviceFile && block.Index == serviceIndex && safeRoot(block.RootPath) && path.Clean(block.RootPath) != "/" && block.RootPath == root && block.ListenPort == port {
					root, port, found = block.RootPath, block.ListenPort, true
					break
				}
			}
		}
		if !found {
			fail(c, http.StatusConflict, "网站已变化或目录不可更新，请刷新网站列表后重试")
			return
		}
	}
	if mode == "create" {
		templateFile := c.PostForm("templateFile")
		templateIndex, indexErr := strconv.Atoi(c.PostForm("templateIndex"))
		useDefault := c.PostForm("defaultTemplate") == "true"
		if useDefault {
			if templateFile != "" || c.PostForm("templateIndex") != "" || !rt.validDefaultRoot(root) {
				fail(c, http.StatusBadRequest, "默认网站目录或配置无效")
				return
			}
			template = &nginx.ServerBlock{Raw: defaultSiteTemplate}
		} else if templateFile == "" || templateIndex < 0 || indexErr != nil {
			fail(c, http.StatusBadRequest, "an existing Nginx website must be selected as the template")
			return
		}
		files, scanErr := a.scanNginx(id)
		if scanErr != nil {
			fail(c, http.StatusBadGateway, scanErr.Error())
			return
		}
		for _, file := range files {
			for _, block := range nginx.Parse(file.Path, file.Content) {
				if block.ListenPort == port || (block.RootPath != "" && path.Clean(block.RootPath) == path.Clean(root)) {
					fail(c, http.StatusConflict, "端口或网站目录已被使用，请重新检查")
					return
				}
				if !useDefault && block.File == templateFile && block.Index == templateIndex && safeRoot(block.RootPath) {
					copy := block
					template = &copy
				}
			}
		}
		if template == nil {
			fail(c, http.StatusConflict, "参考网站已不存在，请刷新网站列表后重试")
			return
		}
		configCandidates = deploymentConfigCandidates(template.File, files, port)
		if len(configCandidates) == 0 {
			fail(c, http.StatusConflict, "未找到可加载新网站配置的目录，请检查网站配置的 include 规则")
			return
		}
		writable := []string{}
		for _, p := range configCandidates {
			if mapped, e := rt.mapped(p, true); e == nil {
				writable = append(writable, mapped)
			}
		}
		if len(writable) == 0 {
			fail(c, 409, "请将 Nginx 配置目录以可写 bind 方式挂载")
			return
		}
		configCandidates = writable
	}
	form, err := c.MultipartForm()
	if err != nil {
		fail(c, http.StatusBadRequest, "invalid deployment form")
		return
	}
	var staged *uploadSession
	uploadID := c.PostForm("uploadId")
	if uploadID != "" {
		staged, err = a.takeUpload(id, uploadID)
		if err != nil {
			fail(c, http.StatusBadRequest, err.Error())
			return
		}
		defer cleanupUploadDirectory(staged.Directory)
	}
	if release == nil && len(form.File["files"]) == 0 && (staged == nil || len(staged.Files) == 0) {
		fail(c, http.StatusBadRequest, "at least one artifact is required")
		return
	}
	record := model.Release{NginxContainer: rt.name, HostRoot: hostRoot, ServerID: id, Root: root, Port: port, Kind: mode}
	if release != nil {
		record.ProjectID = release.project.ID
		record.Environment = release.binding.Environment
	}
	if !a.beginRelease(c, &record) {
		return
	}
	defer a.finishRelease(c, &record)
	workspace := fmt.Sprintf("/tmp/zero-devops-%d-%d", id, time.Now().UnixNano())
	c.Header("Content-Type", "application/x-ndjson; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Status(http.StatusOK)
	emitEvent := func(event taskEvent) {
		payload, _ := json.Marshal(event)
		_, _ = c.Writer.Write(append(payload, '\n'))
		c.Writer.Flush()
	}
	emit := func(stage, status, message string) {
		emitEvent(taskEvent{Type: "stage", Stage: stage, Status: status, Message: message})
	}
	emitRemoteProgress := func(relative string, loaded, total int64) {
		emitEvent(taskEvent{Type: "progress", Stage: "remote_file", Status: "running", Path: relative, LoadedBytes: loaded, TotalBytes: total})
	}
	failStream := func(stage string, err error) {
		emit(stage, "error", err.Error())
	}
	emit("prepare", "running", fmt.Sprintf("Deployment target verified: %s:%d -> %s", mode, port, root))

	if release != nil {
		task, err := os.MkdirTemp("", "tooljelly-project-")
		if err != nil {
			failStream("build", err)
			return
		}
		defer cleanupUploadDirectory(task)
		files, err := release.prepare(c.Request.Context(), task, buildMode, emitEvent)
		if err != nil {
			failStream("build", err)
			return
		}
		staged = &uploadSession{Directory: task, Files: files}
	} else if staged != nil {
		emit("prepare", "running", fmt.Sprintf("Staged upload session contains %d source files", len(staged.Files)))
		artifacts, buildErr := prepareLocalArtifacts(c.Request.Context(), staged, buildMode, emitEvent)
		if buildErr != nil {
			failStream("build", buildErr)
			return
		}
		staged.Files = artifacts
	}
	if e := a.checkWrite(id, hostRoot); e != nil {
		failStream("publish", e)
		return
	}
	createRoot := "mkdir -p -- " + shellQuote(hostRoot)
	if mode == "create" {
		// Reserve a new directory exclusively, even if the suggestion is stale.
		createRoot = "mkdir -p -- " + shellQuote(path.Dir(hostRoot)) + " && mkdir -- " + shellQuote(hostRoot)
	}
	if output, err := a.SSH.Run(id, createRoot); err != nil {
		failStream("publish", fmt.Errorf("could not create deployment root %s: %v: %s", root, err, output))
		return
	}
	emit("prepare", "done", fmt.Sprintf("Remote target and temporary workspace are ready: %s", workspace))
	if _, err := a.SSH.Run(id, "mkdir -p "+shellQuote(workspace)); err != nil {
		failStream("remote_upload", err)
		return
	}
	defer a.SSH.Run(id, "rm -rf -- "+shellQuote(workspace))

	paths := form.Value["paths"]
	emit("remote_upload", "running", "Transferring artifacts to the remote workspace")
	transferred := 0
	if staged != nil {
		for _, artifact := range staged.Files {
			source, openErr := os.Open(artifact.LocalPath)
			if openErr != nil {
				failStream("remote_upload", fmt.Errorf("cannot read staged artifact %s", artifact.RelativePath))
				return
			}
			remoteFile := path.Join(workspace, artifact.RelativePath)
			lastUpdate := time.Time{}
			uploadErr := a.SSH.UploadWithProgress(id, remoteFile, source, func(loaded int64) {
				if loaded >= artifact.Size || time.Since(lastUpdate) >= 100*time.Millisecond {
					emitRemoteProgress(artifact.RelativePath, loaded, artifact.Size)
					lastUpdate = time.Now()
				}
			})
			source.Close()
			if uploadErr != nil {
				failStream("remote_upload", fmt.Errorf("artifact upload failed for %s: %w", artifact.RelativePath, uploadErr))
				return
			}
			emitRemoteProgress(artifact.RelativePath, artifact.Size, artifact.Size)
			transferred++
		}
	} else {
		for index, header := range form.File["files"] {
			source, openErr := header.Open()
			if openErr != nil {
				failStream("remote_upload", fmt.Errorf("cannot read artifact %s", header.Filename))
				return
			}
			relative := header.Filename
			if index < len(paths) && paths[index] != "" {
				relative = paths[index]
			}
			relative, pathErr := safeRelativeArtifactPath(relative)
			if pathErr != nil {
				source.Close()
				failStream("remote_upload", pathErr)
				return
			}
			if strings.EqualFold(path.Ext(relative), ".zip") {
				source.Close()
				failStream("unzip", errors.New("ZIP packages must use the local staged-upload workflow"))
				return
			}
			remoteFile := path.Join(workspace, relative)
			total := header.Size
			lastUpdate := time.Time{}
			uploadErr := a.SSH.UploadWithProgress(id, remoteFile, source, func(loaded int64) {
				if loaded >= total || time.Since(lastUpdate) >= 100*time.Millisecond {
					emitRemoteProgress(relative, loaded, total)
					lastUpdate = time.Now()
				}
			})
			source.Close()
			if uploadErr != nil {
				failStream("remote_upload", fmt.Errorf("artifact upload failed for %s: %w", relative, uploadErr))
				return
			}
			emitRemoteProgress(relative, total, total)
			transferred++
		}
	}
	emit("remote_upload", "done", fmt.Sprintf("Transferred %d files", transferred))

	emit("publish", "running", "Publishing final artifacts to the Nginx root")
	if mode == "replace" {
		if err := a.replaceTarget(c.Request.Context(), &record, workspace); err != nil {
			failStream("publish", err)
			return
		}
	} else if output, err := a.SSH.Run(id, "cp -a "+shellQuote(workspace)+"/. "+shellQuote(hostRoot)+"/"); err != nil {
		failStream("publish", fmt.Errorf("final artifact publication failed: %v: %s", err, output))
		return
	}
	emit("publish", "done", "Final artifacts published")
	if mode == "create" {
		conf, cloneErr := cloneServerBlock(template.Raw, port, root)
		if cloneErr != nil {
			failStream("nginx", cloneErr)
			return
		}
		confPath, writeErr := a.writeDeploymentConfig(id, configCandidates, conf)
		if writeErr != nil {
			failStream("nginx", writeErr)
			return
		}
		testOutput, reloadOutput, validationErr := a.validateAndReload(id)
		if validationErr != nil {
			_, _ = a.SSH.Run(id, "rm -f -- "+shellQuote(confPath))
			failStream("nginx", fmt.Errorf("%v: %s %s", validationErr, testOutput, reloadOutput))
			return
		}
		emit("nginx", "done", strings.TrimSpace(testOutput+" "+reloadOutput))
	}
	if release != nil {
		if err := a.saveBinding(release.binding); err != nil {
			emit("binding", "error", "site published but project association failed")
			return
		}
	}
	record.Status = "success"
	emit("complete", "done", "Deployment completed")
}

var includeDirectiveRE = regexp.MustCompile(`(?m)\binclude\s+([^;{}]+);`)

// A standalone HTTP site cannot be included inside a server, location or stream block.
func inHTTPContext(prefix string) bool {
	var stack []string
	start := 0
	for i, ch := range prefix {
		switch ch {
		case '{':
			stack = append(stack, strings.TrimSpace(prefix[start:i]))
		case '}':
			if len(stack) == 0 {
				return false
			}
			stack = stack[:len(stack)-1]
		case ';':
		default:
			continue
		}
		start = i + 1
	}
	return len(stack) == 1 && stack[0] == "http"
}

func deploymentConfigCandidates(templateFile string, files []nginx.ConfigFile, port int) []string {
	if (templateFile != "" && !path.IsAbs(templateFile)) || len(files) == 0 {
		return nil
	}
	configRoot := path.Dir(files[0].Path)
	preferred := make([]string, 0)
	fallback := make([]string, 0)
	seen := make(map[string]bool)
	for _, file := range files {
		content := stripNginxLineComments(file.Content)
		for _, loc := range includeDirectiveRE.FindAllStringSubmatchIndex(content, -1) {
			if templateFile == "" && !inHTTPContext(content[:loc[0]]) {
				continue
			}
			pattern := strings.Trim(strings.TrimSpace(content[loc[2]:loc[3]]), `"'`)
			if pattern == "" || strings.Contains(pattern, "$") || !strings.ContainsAny(pattern, "*?[") {
				continue
			}
			if !path.IsAbs(pattern) {
				pattern = path.Join(configRoot, pattern)
			}
			candidate := configPathForPattern(pattern, port)
			if candidate == "" || seen[candidate] {
				continue
			}
			seen[candidate] = true
			if matched, _ := path.Match(pattern, templateFile); matched {
				preferred = append(preferred, candidate)
			} else {
				fallback = append(fallback, candidate)
			}
		}
	}
	return append(preferred, fallback...)
}

func configPathForPattern(pattern string, port int) string {
	directory, filePattern := path.Dir(pattern), path.Base(pattern)
	base := fmt.Sprintf("zero-devops-%d", port)
	names := []string{
		base + ".conf",
		base,
		strings.NewReplacer("*", base, "?", "x").Replace(filePattern),
	}
	for _, name := range names {
		candidate := path.Join(directory, name)
		if matched, err := path.Match(pattern, candidate); err == nil && matched {
			return candidate
		}
	}
	return ""
}

func stripNginxLineComments(source string) string {
	lines := strings.Split(source, "\n")
	for index, line := range lines {
		if comment := strings.Index(line, "#"); comment >= 0 {
			lines[index] = line[:comment]
		}
	}
	return strings.Join(lines, "\n")
}

func (a *API) writeDeploymentConfig(id uint, candidates []string, content string) (string, error) {
	attempts := make([]string, 0, len(candidates))
	for _, configPath := range candidates {
		if e := a.checkWrite(id, configPath); e != nil {
			return "", e
		}
		directory := path.Dir(configPath)
		command := `if [ ! -d ` + shellQuote(directory) + ` ]; then echo 'include directory does not exist' >&2; exit 44; fi
if [ -e ` + shellQuote(configPath) + ` ]; then echo 'configuration file already exists' >&2; exit 45; fi
printf %s ` + shellQuote(content) + ` > ` + shellQuote(configPath)
		output, err := a.SSH.Run(id, command)
		if err == nil {
			return configPath, nil
		}
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		attempts = append(attempts, fmt.Sprintf("%s: %s", configPath, message))
	}
	return "", fmt.Errorf("nginx update failed; none of the active include paths was writable (%s)", strings.Join(attempts, "; "))
}

var (
	listenDirectiveRE = regexp.MustCompile(`(?m)^(\s*listen\s+)([^;]+)(;)`)
	rootDirectiveRE   = regexp.MustCompile(`(?m)^(\s*root\s+)([^;]+)(;)`)
)

func cloneServerBlock(raw string, port int, root string) (string, error) {
	listenChanged := false
	rootChanged := false
	cloned := listenDirectiveRE.ReplaceAllStringFunc(raw, func(line string) string {
		parts := listenDirectiveRE.FindStringSubmatch(line)
		if len(parts) != 4 {
			return line
		}
		fields := strings.Fields(parts[2])
		if len(fields) == 0 {
			return line
		}
		fields[0] = replaceListenPort(fields[0], port)
		listenChanged = true
		return parts[1] + strings.Join(fields, " ") + parts[3]
	})
	cloned = rootDirectiveRE.ReplaceAllStringFunc(cloned, func(line string) string {
		if rootChanged {
			return line
		}
		parts := rootDirectiveRE.FindStringSubmatch(line)
		if len(parts) != 4 {
			return line
		}
		rootChanged = true
		return parts[1] + root + parts[3]
	})
	if !listenChanged || !rootChanged {
		return "", errors.New("the template website must contain listen and root directives")
	}
	return cloned, nil
}

func replaceListenPort(address string, port int) string {
	replacement := strconv.Itoa(port)
	if strings.HasPrefix(address, "[") {
		if separator := strings.LastIndex(address, "]:"); separator >= 0 {
			return address[:separator+2] + replacement
		}
	}
	if separator := strings.LastIndex(address, ":"); separator >= 0 {
		return address[:separator+1] + replacement
	}
	return replacement
}

func safeRelativeArtifactPath(value string) (string, error) {
	value = strings.ReplaceAll(value, "\\", "/")
	clean := path.Clean(strings.TrimSpace(value))
	if clean == "." || clean == "" || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || strings.ContainsRune(clean, '\x00') {
		return "", fmt.Errorf("invalid artifact path %q", value)
	}
	return clean, nil
}
