package api

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"

	"zero-devops-shell/internal/model"
	"zero-devops-shell/internal/nginx"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/ssh"
)

func (a *API) history(c *gin.Context) {
	var rows []model.Release
	if err := a.DB.Order("id DESC").Limit(500).Find(&rows).Error; err != nil {
		fail(c, 500, err.Error())
		return
	}
	for i := range rows {
		rows[i].Restorable = rows[i].Snapshot != ""
	}
	c.JSON(200, rows)
}

func (a *API) beginRelease(c *gin.Context, r *model.Release) bool {
	s, ok := a.server(c, r.ServerID)
	if !ok {
		return false
	}
	if a.SSH.ActiveID() != s.ID {
		fail(c, 409, "server is not connected")
		return false
	}
	r.Host = fmt.Sprintf("%s@%s:%d", s.Username, s.IP, s.Port)
	r.Status = "running"
	if r.Environment == "" {
		r.Environment = s.Environment
	}
	if err := a.DB.Create(r).Error; err != nil {
		fail(c, 500, "could not save history")
		return false
	}
	return true
}
func (a *API) finishRelease(c *gin.Context, r *model.Release) {
	if r.Status == "running" {
		r.Status = "failed"
		c.Set("taskFailed", true)
	}
	if err := a.DB.Save(r).Error; err != nil {
		c.Set("taskFailed", true)
		_ = c.Error(err)
	}
}

var unitPattern = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_@.-]{0,110}\\.service$")
var serviceFilePattern = regexp.MustCompile("^/(opt|srv)/[a-zA-Z0-9_-]+/([a-zA-Z0-9_-]+/)*[a-zA-Z0-9][a-zA-Z0-9_.-]*$")

// Keep the original beside the target in a private directory. Both renames stay on one filesystem.
func swapScript(r model.Release, source, backup string) string {
	root := shellQuote(r.Root)
	script := "set -eu\ntarget=" + root + "\nsource=" + shellQuote(source) + "\nbackup=" + shellQuote(backup) + "\n"
	if r.Unit == "" {
		script += `test -d "$target" && test -d "$source" || exit 1
`
	} else {
		if r.HealthURL != "" {
			script += healthScript(r)
		}
		script += `test -f "$target" && test -s "$source" || exit 1
`
	}
	script += `test ! -L "$target"
test ! -L "$source"
mkdir -m 700 -- "$backup"
cp -a -- "$source" "$backup/next"
chmod --reference="$target" "$backup/next"
mv -T -- "$target" "$backup/previous"
if ! mv -T -- "$backup/next" "$target"; then
 mv -T -- "$backup/previous" "$target"
 exit 1
fi
`
	if r.Unit != "" {
		unit := shellQuote(r.Unit)
		check := "systemctl is-active --quiet " + unit
		if r.HealthURL != "" {
			check = "healthy"
		}
		script += "if ! systemctl restart -- " + unit + " || ! " + check + "; then\n" +
			` mv -T -- "$target" "$backup/failed" || exit 82
 mv -T -- "$backup/previous" "$target" || exit 82
 systemctl restart -- ` + unit + " || exit 82\n " + check + " || exit 82\n exit 81\nfi\n"
	}
	return script
}

func (a *API) replaceTarget(ctx context.Context, r *model.Release, source string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !safeRoot(r.Root) || path.Clean(r.Root) != r.Root || path.Dir(r.Root) == "/" || (r.Unit != "" && (!unitPattern.MatchString(r.Unit) || !serviceFilePattern.MatchString(r.Root))) {
		return errors.New("invalid deployment parameters")
	}
	if r.Unit != "" && !validHealth(r.HealthURL, r.HealthSeconds) {
		return errors.New("invalid health check")
	}
	remote := *r
	exact := false
	if r.Unit == "" {
		rt := a.runtimeFor(r.ServerID)
		target, mounted, e := rt.siteRoot(r.Root)
		if e != nil {
			return e
		}
		if rt.name != r.NginxContainer || r.HostRoot != "" && r.HostRoot != target {
			return errors.New("website changed")
		}
		if e := a.checkWrite(r.ServerID, target); e != nil {
			return e
		}
		remote.Root = target
		exact = mounted
	}
	backup := path.Join(path.Dir(remote.Root), ".tooljelly-"+rand.Text())
	script := swapScript(remote, source, backup)
	if exact {
		script = mountSwap(remote.Root, source, backup)
	}
	if _, err := a.SSH.Run(r.ServerID, script); err != nil {
		var remote *ssh.ExitError
		if r.Unit != "" && errors.As(err, &remote) {
			switch remote.ExitStatus() {
			case 80:
				return errors.New("health check requires curl and systemd InvocationID")
			case 81:
				r.Recovery = "restored"
				return errors.New("service check failed, previous version restored")
			case 82:
				r.Recovery = "unverified"
				return errors.New("service check failed, verify recovery manually")
			}
		}
		return err
	}
	r.Snapshot = path.Join(backup, "previous")
	return nil
}

func (a *API) rollback(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var prior model.Release
	if a.DB.First(&prior, id).Error != nil || prior.Snapshot == "" {
		fail(c, 404, "snapshot unavailable")
		return
	}
	s, ok := a.server(c, prior.ServerID)
	if !ok {
		return
	}
	if prior.Host != fmt.Sprintf("%s@%s:%d", s.Username, s.IP, s.Port) {
		fail(c, 409, "website changed")
		return
	}
	if prior.Runtime == "docker" || prior.Runtime == "compose" {
		a.rollbackContainer(c, prior)
		return
	}
	if prior.Unit == "" {
		rt := a.runtimeFor(s.ID)
		mapped, _, mapErr := rt.siteRoot(prior.Root)
		if mapErr != nil || rt.name != prior.NginxContainer || prior.HostRoot != "" && prior.HostRoot != mapped {
			fail(c, 409, "website changed")
			return
		}
		files, err := a.scanNginx(s.ID)
		if err != nil {
			fail(c, 502, err.Error())
			return
		}
		found := false
		for _, file := range files {
			for _, block := range nginx.Parse(file.Path, file.Content) {
				if block.RootPath == prior.Root && block.ListenPort == prior.Port {
					found = true
				}
			}
		}
		if !found {
			fail(c, 409, "website changed")
			return
		}
	}
	record := model.Release{Runtime: prior.Runtime, NginxContainer: prior.NginxContainer, HostRoot: prior.HostRoot, ServerID: s.ID, Root: prior.Root, Unit: prior.Unit, ProjectID: prior.ProjectID, Port: prior.Port, Environment: prior.Environment, Kind: "rollback"}
	record.HealthURL, record.HealthSeconds = prior.HealthURL, prior.HealthSeconds
	if !a.beginRelease(c, &record) {
		return
	}
	defer a.finishRelease(c, &record)
	if err := a.replaceTarget(c.Request.Context(), &record, prior.Snapshot); err != nil {
		fail(c, 502, err.Error())
		return
	}
	record.Status = "success"
	c.Status(204)
}

func (a *API) publishService(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	var input struct {
		ProjectID                                                       uint
		Artifact, Target, Unit                                          string
		Runtime, Image, Container, ComposeFile, ComposeProject, Service string
		Pull                                                            bool
		HealthURL                                                       string
		HealthSeconds                                                   int
	}
	if c.ShouldBindJSON(&input) != nil || input.ProjectID == 0 {
		fail(c, 400, "invalid deployment parameters")
		return
	}
	if input.Runtime == "docker" || input.Runtime == "compose" {
		target := input.Container
		if input.Runtime == "compose" {
			target = input.Service
		}
		r := model.Release{ServerID: id, ProjectID: input.ProjectID, Kind: "service", Runtime: input.Runtime, Root: target, Image: input.Image, ComposeFile: input.ComposeFile, ComposeProject: input.ComposeProject, HealthURL: input.HealthURL, HealthSeconds: input.HealthSeconds}
		if r.HealthSeconds == 0 {
			r.HealthSeconds = 15
		}
		var project model.AnalysisProject
		if !validContainerRelease(r) || a.DB.First(&project, input.ProjectID).Error != nil || project.Kind != "backend" {
			fail(c, 400, "invalid container deployment")
			return
		}
		a.releaseContainer(c, &r, input.Pull)
		return
	}
	if (input.Runtime != "" && input.Runtime != "systemd") || !unitPattern.MatchString(input.Unit) || !serviceFilePattern.MatchString(input.Target) || !filepath.IsLocal(input.Artifact) || excludedProjectFile(filepath.Base(input.Artifact)) {
		fail(c, 400, "invalid deployment parameters")
		return
	}
	if input.HealthURL != "" && input.HealthSeconds == 0 {
		input.HealthSeconds = 15
	}
	if !validHealth(input.HealthURL, input.HealthSeconds) {
		fail(c, 400, "invalid health check")
		return
	}
	var project model.AnalysisProject
	if a.DB.First(&project, input.ProjectID).Error != nil || project.Kind != "backend" || project.Root == "" {
		fail(c, 400, "invalid project")
		return
	}
	base, err := os.OpenRoot(project.Root)
	if err != nil {
		fail(c, 400, "无法读取所选目录")
		return
	}
	defer base.Close()
	f, err := base.Open(input.Artifact)
	if err != nil {
		fail(c, 400, "invalid build output path")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > 500<<20 {
		fail(c, 400, "invalid build output path")
		return
	}
	r := model.Release{Runtime: "systemd", ServerID: id, ProjectID: project.ID, Kind: "service", Root: input.Target, Unit: input.Unit}
	r.HealthURL, r.HealthSeconds = input.HealthURL, input.HealthSeconds
	if !a.beginRelease(c, &r) {
		return
	}
	defer a.finishRelease(c, &r)
	temp := path.Join(path.Dir(r.Root), ".upload-"+rand.Text())
	defer a.SSH.Run(id, "rm -f -- "+shellQuote(temp))
	if err := a.SSH.Upload(id, temp, f); err != nil {
		fail(c, 502, err.Error())
		return
	}
	if _, err := a.SSH.Run(id, "test $(wc -c < "+shellQuote(temp)+") -eq "+strconv.FormatInt(info.Size(), 10)); err != nil {
		fail(c, 502, "artifact size mismatch")
		return
	}
	if err := a.replaceTarget(c.Request.Context(), &r, temp); err != nil {
		fail(c, 502, err.Error())
		return
	}
	r.Status = "success"
	c.Status(204)
}

func (a *API) exclusiveRelease(c *gin.Context) {
	if !a.releaseMu.TryLock() {
		c.AbortWithStatusJSON(409, gin.H{"error": "deployment in progress"})
		return
	}
	defer a.releaseMu.Unlock()
	c.Next()
}
