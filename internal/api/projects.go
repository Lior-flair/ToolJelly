package api

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
)

type projectSettings struct {
	Profiles    map[string]model.BuildProfile `json:"profiles"`
	Root        string                        `json:"root"`
	Kind        string                        `json:"kind"`
	Frontend    string                        `json:"frontend"`
	Description string                        `json:"description"`
}

func projectDir(root, sub string) (string, bool) {
	if !filepath.IsAbs(root) || (sub != "" && !filepath.IsLocal(sub)) {
		return "", false
	}
	base, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", false
	}
	dest, err := filepath.EvalSymlinks(filepath.Join(base, sub))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(base, dest)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	info, err := os.Stat(dest)
	return dest, err == nil && info.IsDir()
}

func (a *API) validateSettings(c *gin.Context, input analysisProjectInput, old string) bool {
	if err := validateProfiles(input.Profiles); err != nil {
		fail(c, 400, err.Error())
		return false
	}
	if input.Kind == "" && input.Root == "" {
		return old == ""
	}
	switch input.Kind {
	case "frontend", "backend", "tool", "other":
	default:
		fail(c, 400, "invalid project")
		return false
	}
	a.pickMu.Lock()
	picked := a.pickedRoot
	a.pickMu.Unlock()
	if input.Root == "" || (input.Root != old && input.Root != picked) {
		fail(c, 400, "无法读取所选目录")
		return false
	}
	if _, valid := projectDir(input.Root, input.Frontend); !valid {
		fail(c, 400, "无法读取所选目录")
		return false
	}
	return true
}

func inspectProject(root string) gin.H {
	has := func(name string) bool {
		info, err := os.Stat(filepath.Join(root, name))
		return err == nil && info.Mode().IsRegular()
	}
	kind, front := "other", ""
	var stack []string
	for _, item := range [][2]string{{"go.mod", "Go"}, {"pom.xml", "Java"}, {"build.gradle", "Gradle"}, {"pyproject.toml", "Python"}, {"requirements.txt", "Python"}, {"Cargo.toml", "Rust"}} {
		if has(item[0]) && (len(stack) == 0 || stack[len(stack)-1] != item[1]) {
			stack = append(stack, item[1])
			kind = "backend"
		}
	}
	for _, sub := range []string{"", "web", "frontend", "client", "ui"} {
		path := filepath.Join(sub, "package.json")
		vite := has(filepath.Join(sub, "vite.config.ts")) || has(filepath.Join(sub, "vite.config.js"))
		if !vite && !has(path) && !has(filepath.Join(sub, "index.html")) && !has(filepath.Join(sub, "angular.json")) {
			continue
		}
		if _, ok := projectDir(root, sub); !ok {
			continue
		}
		var pkg struct{ Dependencies, DevDependencies map[string]string }
		if has(path) {
			if f, err := os.Open(filepath.Join(root, path)); err == nil {
				_ = json.NewDecoder(io.LimitReader(f, 2<<20)).Decode(&pkg)
				f.Close()
			}
		}
		framework := ""
		for _, pair := range [][2]string{{"next", "Next.js"}, {"nuxt", "Nuxt"}, {"vue", "Vue"}, {"react", "React"}, {"@angular/core", "Angular"}, {"svelte", "Svelte"}, {"vite", "Vite"}} {
			if pkg.Dependencies[pair[0]] != "" || pkg.DevDependencies[pair[0]] != "" {
				framework = pair[1]
				break
			}
		}
		if framework == "" && vite {
			framework = "Vite"
		}
		if framework == "" && has(filepath.Join(sub, "angular.json")) {
			framework = "Angular"
		}
		if framework == "" && has(filepath.Join(sub, "vue.config.js")) {
			framework = "Vue"
		}
		if framework == "" && has(filepath.Join(sub, "index.html")) {
			framework = "HTML"
		}
		if framework == "" {
			if kind == "other" {
				kind = "backend"
				stack = append(stack, "Node.js")
			}
			continue
		}
		stack = append(stack, framework)
		front = sub
		if kind == "backend" {
			kind = "tool"
			if front == "" {
				front = "."
			}
		} else {
			kind = "frontend"
		}
		break
	}
	return gin.H{"name": filepath.Base(root), "root": root, "kind": kind, "frontend": front, "stack": strings.Join(stack, " · ")}
}

func (a *API) pickProject(c *gin.Context) {
	desc := "选择项目根目录"
	if strings.HasPrefix(c.GetHeader("Accept-Language"), "en") {
		desc = "Select the project root folder"
	}
	out, err := mediaPowerShell(c.Request.Context(), strings.Replace(folderPicker, "__DESCRIPTION__", desc, 1)).Output()
	if err != nil {
		fail(c, 500, "无法打开 Windows 目录选择器")
		return
	}
	raw := strings.TrimPrefix(string(out), "\ufeff")
	if raw == "" {
		c.Status(204)
		return
	}
	root, ok := projectDir(raw, "")
	if !ok {
		fail(c, 400, "无法读取所选目录")
		return
	}
	a.pickMu.Lock()
	a.pickedRoot = root
	a.pickMu.Unlock()
	c.JSON(200, inspectProject(root))
}

func (a *API) projectFolder(c *gin.Context) {
	id, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var p model.AnalysisProject
	if a.DB.First(&p, id).Error != nil {
		fail(c, 404, "project not found")
		return
	}
	root, valid := projectDir(p.Root, "")
	if !valid {
		fail(c, 400, "无法读取所选目录")
		return
	}
	if c.Query("open") != "true" {
		c.JSON(200, inspectProject(root))
		return
	}
	if runtime.GOOS != "windows" {
		fail(c, 400, "Windows only")
		return
	}
	cmd := exec.Command("explorer.exe", root)
	if err := cmd.Start(); err != nil {
		fail(c, 500, err.Error())
		return
	}
	go cmd.Wait()
	c.Status(204)
}
