package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
)

var scriptName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,79}$")
var envName = regexp.MustCompile("^\\.env([.][a-zA-Z0-9_-]+)*$")

func validEnvironment(env string) bool {
	switch env {
	case "dev", "test", "staging", "production", "other":
		return true
	}
	return false
}

func validateProfiles(profiles map[string]model.BuildProfile) error {
	for env, p := range profiles {
		if !validEnvironment(env) || (p.Manager != "npm" && p.Manager != "pnpm" && p.Manager != "yarn") ||
			(p.Install != "auto" && p.Install != "install" && !(p.Manager == "npm" && p.Install == "ci")) ||
			!scriptName.MatchString(p.Script) || !filepath.IsLocal(p.Output) ||
			(p.EnvFile != "" && !envName.MatchString(p.EnvFile)) {
			return errors.New("invalid build profile")
		}
		for _, part := range strings.Split(filepath.ToSlash(p.Output), "/") {
			if part == ".." || excludedProjectFile(part) {
				return errors.New("invalid build output path")
			}
		}
	}
	return nil
}

func (a *API) saveBinding(b model.SiteBinding) error {
	b.Root = a.runtimeFor(b.ServerID).bindingPrefix() + b.Root
	return a.DB.Clauses(clause.OnConflict{UpdateAll: true}).Create(&b).Error
}

func (a *API) siteBindings(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	if c.Request.Method == "GET" {
		var rows []model.SiteBinding
		if err := a.DB.Where("server_id = ?", id).Find(&rows).Error; err != nil {
			fail(c, 500, err.Error())
			return
		}
		prefix := a.runtimeFor(id).bindingPrefix()
		visible := make([]model.SiteBinding, 0, len(rows))
		for _, row := range rows {
			if strings.HasPrefix(row.Root, prefix+"/") {
				row.Root = strings.TrimPrefix(row.Root, prefix)
				visible = append(visible, row)
			}
		}
		c.JSON(200, visible)
		return
	}
	var b model.SiteBinding
	if c.ShouldBindJSON(&b) != nil || b.Port <= 0 || !safeRoot(b.Root) || b.Root == "/" {
		fail(c, 400, "invalid deployment parameters")
		return
	}
	b.ServerID = id
	if b.ProjectID == 0 {
		b.Root = a.runtimeFor(id).bindingPrefix() + b.Root
		if err := a.DB.Delete(&b).Error; err != nil {
			fail(c, 500, err.Error())
			return
		}
		c.Status(204)
		return
	}
	var p model.AnalysisProject
	if !validEnvironment(b.Environment) || a.DB.First(&p, b.ProjectID).Error != nil || (p.Kind != "frontend" && p.Frontend == "") {
		fail(c, 400, "invalid project")
		return
	}
	var site model.NginxService
	if a.DB.Where("server_id = ? AND root_path = ? AND listen_port = ?", id, b.Root, b.Port).First(&site).Error != nil {
		fail(c, 409, "website changed")
		return
	}
	if err := a.saveBinding(b); err != nil {
		fail(c, 500, err.Error())
		return
	}
	c.Status(204)
}

type projectRelease struct {
	project model.AnalysisProject
	profile model.BuildProfile
	binding model.SiteBinding
}

func (a *API) deployProject(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	pid, err := strconv.ParseUint(c.PostForm("projectId"), 10, 32)
	env := c.PostForm("environment")
	mode := c.PostForm("buildMode")
	if err != nil || pid == 0 || !validEnvironment(env) || (mode != "source" && mode != "prebuilt") || c.PostForm("uploadId") != "" || a.SSH.ActiveID() != id {
		fail(c, 400, "invalid deployment parameters")
		return
	}
	var p model.AnalysisProject
	var state model.Workspace
	if a.DB.First(&state, 1).Error != nil || state.ProjectID != uint(pid) || a.DB.First(&p, uint(pid)).Error != nil ||
		(p.Kind != "frontend" && p.Frontend == "") || p.Root == "" {
		fail(c, 409, "invalid project")
		return
	}
	profile, ok := p.Profiles[env]
	if !ok {
		profile = model.BuildProfile{Manager: "npm", Install: "auto", Script: "build", Output: "dist"}
	}
	if validateProfiles(map[string]model.BuildProfile{env: profile}) != nil || (mode == "source" && filepath.Clean(profile.Output) == ".") {
		fail(c, 400, "invalid build profile")
		return
	}
	port, _ := strconv.Atoi(c.PostForm("port"))
	binding := model.SiteBinding{ServerID: id, ProjectID: p.ID, Root: c.PostForm("root"), Port: port, Environment: env}
	var count int64
	if err := a.DB.Model(&model.SiteBinding{}).Where("server_id=? AND root=? AND port=? AND project_id<>?", id, a.runtimeFor(id).bindingPrefix()+binding.Root, port, p.ID).Count(&count).Error; err != nil || count != 0 {
		fail(c, 409, "website linked to a different project")
		return
	}
	a.publishDeployment(c, &projectRelease{p, profile, binding})
}

func excludedProjectFile(name string) bool {
	name = strings.ToLower(name)
	switch name {
	case ".git", ".svn", ".hg", ".idea", ".vscode", "node_modules", ".npmrc", ".yarnrc", ".yarnrc.yml", ".ssh", ".aws":
		return true
	}
	return strings.HasPrefix(name, ".env") || strings.HasSuffix(name, ".pem") || strings.HasSuffix(name, ".key")
}

// Copy a snapshot so installation and build commands never run in the user's checkout.
func snapshotProject(ctx context.Context, src, dst string, source bool, profile model.BuildProfile) error {
	var total int64
	var count int
	if err := os.MkdirAll(dst, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer root.Close()
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == src {
			return nil
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if strings.EqualFold(path, dst) {
			return filepath.SkipDir
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("symbolic links are not supported in project releases")
		}
		if excludedProjectFile(d.Name()) && !(source && !d.IsDir() && rel == profile.EnvFile) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if source && d.IsDir() && strings.EqualFold(rel, filepath.Clean(profile.Output)) {
			return filepath.SkipDir
		}
		if !source && (d.Name() == "package.json" || d.Name() == "package-lock.json" || d.Name() == "pnpm-lock.yaml" || d.Name() == "yarn.lock") {
			return errors.New("select a built website directory")
		}
		dest := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(dest, 0700)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("unsupported file type")
		}
		count++
		total += info.Size()
		if count > maxZIPFiles || total > 500<<20 {
			return errors.New("project exceeds file or size limit")
		}
		input, err := root.Open(rel)
		if err != nil {
			return err
		}
		defer input.Close()
		output, err := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
		if err != nil {
			return err
		}
		n, err := io.Copy(output, io.LimitReader(input, info.Size()+1))
		closeErr := output.Close()
		if err != nil {
			return err
		}
		if n != info.Size() {
			return errors.New("file changed while copying")
		}
		return closeErr
	})
}

func buildRegistered(ctx context.Context, task, dir string, p model.BuildProfile, report localBuildReporter) error {
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		return errors.New("package.json not found")
	}
	node, err := prepareNodeRuntime(task)
	if err != nil {
		return err
	}
	env := isolatedBuildEnvironment(task, node)
	run := func(args ...string) error {
		if p.Manager == "npm" {
			_, err := runNPMStreaming(ctx, dir, env, node, report, args...)
			return err
		}
		binary, err := exec.LookPath(p.Manager)
		if err != nil {
			return err
		}
		display := p.Manager + " " + strings.Join(args, " ")
		if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(binary), ".cmd") {
			// All arguments are fixed verbs or validated script names.
			args = append([]string{"/d", "/s", "/c", binary}, args...)
			binary = "cmd.exe"
		}
		_, err = runCommandStreaming(ctx, dir, env, report, display, binary, args...)
		return err
	}
	install := p.Install
	if install == "auto" {
		install = "install"
		if p.Manager == "npm" && hasUsableNPMLock(dir) {
			install = "ci"
		}
	}
	args := []string{install}
	if p.Manager == "npm" {
		args = append(args, "--no-audit", "--no-fund")
	}
	if err := run(args...); err != nil {
		return fmt.Errorf("dependency installation failed: %w", err)
	}
	return run("run", p.Script)
}

func (r *projectRelease) prepare(ctx context.Context, task, mode string, report localBuildReporter) ([]stagedArtifact, error) {
	dir, ok := projectDir(r.project.Root, r.project.Frontend)
	if !ok {
		return nil, errors.New("无法读取所选目录")
	}
	reportStage(report, "build", "running", r.project.Name+" · "+r.binding.Environment)
	if mode == "source" {
		src := filepath.Join(task, "source")
		if err := snapshotProject(ctx, dir, src, true, r.profile); err != nil {
			return nil, err
		}
		if r.profile.EnvFile != "" {
			if _, err := os.Stat(filepath.Join(src, r.profile.EnvFile)); err != nil {
				return nil, err
			}
		}
		if err := buildRegistered(ctx, task, src, r.profile, report); err != nil {
			return nil, err
		}
		dir = src
	}
	output, ok := projectDir(dir, r.profile.Output)
	if !ok {
		return nil, errors.New("invalid build output path")
	}
	dest := filepath.Join(task, "artifacts")
	if err := snapshotProject(ctx, output, dest, false, r.profile); err != nil {
		return nil, err
	}
	if info, err := os.Stat(filepath.Join(dest, "index.html")); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("index.html missing from build output")
	}
	files, err := collectLocalArtifacts(dest)
	if err == nil {
		reportStage(report, "build", "done", fmt.Sprintf("%s · %d files", r.profile.Output, len(files)))
	}
	return files, err
}
