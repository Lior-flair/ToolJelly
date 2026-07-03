package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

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
	portOutput, _ := a.SSH.Run(id, fmt.Sprintf(`nginx -T 2>/dev/null | grep -Eq '^[[:space:]]*listen[[:space:]]+%d([[:space:];]|$)' && echo used || true`, input.Port))
	pathOutput, _ := a.SSH.Run(id, `if [ -d `+shellQuote(input.Root)+` ]; then if [ -n "$(find `+shellQuote(input.Root)+` -mindepth 1 -maxdepth 1 -print -quit)" ]; then echo nonempty; else echo empty; fi; elif [ -e `+shellQuote(input.Root)+` ]; then echo file; else echo missing; fi`)
	c.JSON(http.StatusOK, gin.H{"portInUse": strings.TrimSpace(string(portOutput)) == "used", "pathState": strings.TrimSpace(string(pathOutput))})
}

func (a *API) deploy(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	port, _ := strconv.Atoi(c.PostForm("port"))
	root, mode := c.PostForm("root"), c.DefaultPostForm("mode", "create")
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
				if block.File == serviceFile && block.Index == serviceIndex && safeRoot(block.RootPath) {
					root, port, found = block.RootPath, block.ListenPort, true
					break
				}
			}
		}
		if !found {
			fail(c, http.StatusConflict, "the selected Nginx service no longer exists or has no deployable root")
			return
		}
	}
	if mode == "create" {
		check, _ := a.SSH.Run(id, fmt.Sprintf(`nginx -T 2>/dev/null | grep -Eq '^[[:space:]]*listen[[:space:]]+%d([[:space:];]|$)' && echo used || true`, port))
		if strings.TrimSpace(string(check)) == "used" {
			fail(c, http.StatusConflict, "port is already configured")
			return
		}
	}
	if output, err := a.SSH.Run(id, "mkdir -p -- "+shellQuote(root)); err != nil {
		fail(c, http.StatusBadGateway, fmt.Sprintf("could not create deployment root %s: %v: %s", root, err, output))
		return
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
		defer os.RemoveAll(staged.Directory)
	}
	if len(form.File["files"]) == 0 && (staged == nil || len(staged.Files) == 0) {
		fail(c, http.StatusBadRequest, "at least one artifact is required")
		return
	}
	workspace := fmt.Sprintf("/tmp/zero-devops-%d-%d", id, time.Now().UnixNano())
	if _, err := a.SSH.Run(id, "mkdir -p "+shellQuote(workspace)); err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	defer a.SSH.Run(id, "rm -rf -- "+shellQuote(workspace))
	c.Header("Content-Type", "application/x-ndjson; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Status(http.StatusOK)
	emit := func(stage, status, message string) {
		payload, _ := json.Marshal(gin.H{"stage": stage, "status": status, "message": message})
		_, _ = c.Writer.Write(append(payload, '\n'))
		c.Writer.Flush()
	}
	emitRemoteProgress := func(relative string, loaded, total int64) {
		payload, _ := json.Marshal(gin.H{
			"stage": "remote_file", "status": "running", "path": relative,
			"loaded": loaded, "total": total,
		})
		_, _ = c.Writer.Write(append(payload, '\n'))
		c.Writer.Flush()
	}
	failStream := func(stage string, err error) {
		emit(stage, "error", err.Error())
	}

	paths := form.Value["paths"]
	var archiveRemote string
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
			if archiveRemote == "" && strings.EqualFold(path.Ext(relative), ".zip") {
				archiveRemote = remoteFile
			}
			transferred++
		}
	}
	emit("remote_upload", "done", fmt.Sprintf("Transferred %d files", transferred))

	outputMarker := path.Join(workspace, ".zero-output")
	if archiveRemote != "" {
		emit("unzip", "running", "Unzipping package on the remote server")
		unzipCommand := `set -eu
command -v unzip >/dev/null 2>&1 || { echo "Remote build prerequisite missing: unzip" >&2; exit 20; }
mkdir -p ` + shellQuote(path.Join(workspace, "source")) + `
unzip -q -o ` + shellQuote(archiveRemote) + ` -d ` + shellQuote(path.Join(workspace, "source"))
		if output, err := a.SSH.Run(id, unzipCommand); err != nil {
			failStream("unzip", fmt.Errorf("remote unzip failed: %v: %s", err, output))
			return
		}
		emit("unzip", "done", "Package unzipped")

		emit("build", "running", "Installing dependencies and running the production build")
		build := `set -eu
HOME=${HOME:-$(getent passwd "$(id -u)" 2>/dev/null | cut -d: -f6)}
export PATH="$HOME/.local/bin:/usr/local/bin:/usr/bin:/bin:$PATH"
if [ -s "$HOME/.nvm/nvm.sh" ]; then
  export NVM_DIR="$HOME/.nvm"
  . "$NVM_DIR/nvm.sh"
  nvm use default >/dev/null 2>&1 || nvm use --lts >/dev/null 2>&1 || true
fi
cd ` + shellQuote(path.Join(workspace, "source")) + `
pkg=$(find . -name package.json -not -path '*/node_modules/*' -print -quit)
if [ -n "$pkg" ]; then
  cd "$(dirname "$pkg")"
  command -v node >/dev/null 2>&1 || { echo "Remote build prerequisite missing: node. Install Node.js system-wide or under ~/.nvm." >&2; exit 21; }
  command -v npm >/dev/null 2>&1 || { echo "Remote build prerequisite missing: npm. Non-interactive SSH PATH=$PATH" >&2; exit 22; }
  echo "Using node $(node --version), npm $(npm --version)"
  if [ -f package-lock.json ]; then npm ci --no-audit --no-fund; else npm install --no-audit --no-fund; fi
  npm run build
  out=
  for candidate in dist build out .output/public; do [ -d "$candidate" ] && out=$candidate && break; done
  [ -n "$out" ] || { echo "Build completed but no output directory was found (checked dist, build, out, .output/public)." >&2; exit 23; }
  printf %s "$PWD/$out" > ` + shellQuote(outputMarker) + `
else
  printf %s "$PWD" > ` + shellQuote(outputMarker) + `
fi`
		if output, err := a.SSH.Run(id, build); err != nil {
			failStream("build", fmt.Errorf("build failed: %v: %s", err, output))
			return
		}
		emit("build", "done", "Dependencies installed and build completed")
	} else {
		if _, err := a.SSH.Run(id, "printf %s "+shellQuote(workspace)+" > "+shellQuote(outputMarker)); err != nil {
			failStream("remote_upload", fmt.Errorf("could not prepare uploaded folder: %w", err))
			return
		}
	}

	emit("publish", "running", "Publishing final artifacts to the Nginx root")
	publish := `set -eu
out=$(cat ` + shellQuote(outputMarker) + `)
[ -d "$out" ] || { echo "Build output does not exist: $out" >&2; exit 24; }
find ` + shellQuote(root) + ` -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +
cp -a "$out"/. ` + shellQuote(root) + `/`
	if output, err := a.SSH.Run(id, publish); err != nil {
		failStream("publish", fmt.Errorf("final artifact publication failed: %v: %s", err, output))
		return
	}
	emit("publish", "done", "Final artifacts published")
	if mode == "create" {
		proxies := c.PostFormArray("proxyPath")
		targets := c.PostFormArray("proxyTarget")
		var locations strings.Builder
		for i := range proxies {
			if i >= len(targets) || !strings.HasPrefix(proxies[i], "/") || strings.ContainsAny(targets[i], "\r\n{};") {
				continue
			}
			fmt.Fprintf(&locations, "  location %s { proxy_pass %s; proxy_set_header Host $host; proxy_set_header X-Real-IP $remote_addr; }\n", proxies[i], targets[i])
		}
		conf := fmt.Sprintf("server {\n  listen %d;\n  root %s;\n  index index.html;\n%s  location / { try_files $uri $uri/ /index.html; }\n}\n", port, root, locations.String())
		confPath := fmt.Sprintf("/etc/nginx/conf.d/zero-devops-%d.conf", port)
		command := "printf %s " + shellQuote(conf) + " > " + shellQuote(confPath)
		if output, err := a.SSH.Run(id, command); err != nil {
			failStream("nginx", fmt.Errorf("nginx update failed: %v: %s", err, output))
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
	emit("complete", "done", "Deployment completed")
}

func safeRelativeArtifactPath(value string) (string, error) {
	value = strings.ReplaceAll(value, "\\", "/")
	clean := path.Clean(strings.TrimSpace(value))
	if clean == "." || clean == "" || path.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, "../") || strings.ContainsRune(clean, '\x00') {
		return "", fmt.Errorf("invalid artifact path %q", value)
	}
	return clean, nil
}
