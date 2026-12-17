package api

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"zero-devops-shell/internal/model"
)

//go:embed container_release.py
var containerScript string

var imageReference = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/-]{0,254}(@sha256:[0-9a-f]{64})?$`)
var imageDigest = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
var composeProjectName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,127}$`)

func validContainerRelease(r model.Release) bool {
	if !containerName.MatchString(r.Root) || !imageReference.MatchString(r.Image) || strings.Contains(r.Image, "..") || r.HealthSeconds < 5 || r.HealthSeconds > 120 {
		return false
	}
	if r.HealthURL != "" && !validHealth(r.HealthURL, r.HealthSeconds) {
		return false
	}
	if r.Runtime == "docker" {
		return r.ComposeFile == "" && r.ComposeProject == ""
	}
	p := r.ComposeFile
	return r.Runtime == "compose" && (r.ComposeProject == "" || composeProjectName.MatchString(r.ComposeProject)) && safeRoot(p) && len(p) <= 512 && path.Clean(p) == p && (path.Ext(p) == ".yaml" || path.Ext(p) == ".yml")
}

func (a *API) rollbackContainer(c *gin.Context, prior model.Release) {
	if !imageDigest.MatchString(prior.Snapshot) || !validContainerRelease(prior) {
		fail(c, 409, "snapshot unavailable")
		return
	}
	r := model.Release{ServerID: prior.ServerID, ProjectID: prior.ProjectID, Environment: prior.Environment, Kind: "rollback", Runtime: prior.Runtime, Root: prior.Root, ComposeFile: prior.ComposeFile, ComposeProject: prior.ComposeProject, Image: prior.Snapshot, HealthURL: prior.HealthURL, HealthSeconds: prior.HealthSeconds}
	a.releaseContainer(c, &r, false)
}

func (a *API) releaseContainer(c *gin.Context, r *model.Release, pull bool) {
	if !a.beginRelease(c, r) {
		return
	}
	defer a.finishRelease(c, r)
	payload, _ := json.Marshal(gin.H{"runtime": r.Runtime, "target": r.Root, "file": r.ComposeFile, "project": r.ComposeProject, "image": r.Image, "pull": pull, "url": r.HealthURL, "seconds": r.HealthSeconds})
	// Keep inspect data (including environment variables) on the server.
	command := "python3 -c " + shellQuote(containerScript) + " " + shellQuote(base64.StdEncoding.EncodeToString(payload))
	out, err := a.SSH.Run(r.ServerID, command)
	var result struct {
		Stage, Previous, Image, Recovery string
		OK                               bool
	}
	if err != nil || json.Unmarshal(out, &result) != nil {
		r.Recovery = "unverified"
		fail(c, 502, "container command interrupted, check Python 3 and service state")
		return
	}
	r.PreviousImage = result.Previous
	r.ImageID = result.Image
	r.Recovery = result.Recovery
	if !result.OK || !imageDigest.MatchString(result.Previous) || !imageDigest.MatchString(result.Image) {
		msg := map[string]string{
			"target":   "请检查 Docker 权限、目标名称、Compose 文件和运行状态，目标须为单实例",
			"image":    "镜像不可用，请检查镜像名称、拉取选项或仓库权限",
			"snapshot": "无法保留原镜像，请检查 Docker 镜像权限",
			"prepare":  "无法复用容器配置，请检查网络、挂载或 Docker 本地套接字",
			"switch":   "容器更新失败",
			"health":   "容器健康检查失败",
		}[result.Stage]
		if msg == "" {
			msg = "容器发布失败"
		}
		if result.Recovery == "restored" {
			msg += "，已恢复上一版本并通过检查"
		} else if result.Recovery == "unverified" {
			msg += "，未能确认恢复成功，请立即核查"
		}
		fail(c, 502, msg)
		return
	}
	r.Snapshot = result.Previous
	r.Status = "success"
	c.Status(204)
}
