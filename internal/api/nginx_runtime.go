package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"zero-devops-shell/internal/model"
)

// Docker pins a bind root's inode. Move the entries, including dotfiles, while
// keeping the mount point and the private backup on the same filesystem.
func mountSwap(target, source, backup string) string {
	const swap = `import os,sys,shutil
target,source,backup=sys.argv[1:]
for p in (target,source):
 if os.path.islink(p) or not os.path.isdir(p): raise ValueError(p)
os.mkdir(backup,0o700)
prev=backup+"/previous"
stage=backup+"/next"
os.mkdir(prev)
shutil.copytree(source,stage,symlinks=True)
moves=[]
try:
 for src,dst in ((target,prev),(stage,target)):
  for name in os.listdir(src):
   a,b=os.path.join(src,name),os.path.join(dst,name)
   os.rename(a,b)
   moves.append((a,b))
except BaseException:
 for a,b in reversed(moves): os.rename(b,a)
 raise
os.rmdir(stage)`
	return "python3 -c " + shellQuote(swap) + " " + shellQuote(target) + " " + shellQuote(source) + " " + shellQuote(backup)
}

type dockerMount struct {
	Type, Source, Destination string
	RW                        bool
}
type nginxRuntime struct {
	name, container string
	mounts          []dockerMount
	ports           map[int]int
	hostNetwork     bool
	err             error
}

var containerName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$")
var containerID = regexp.MustCompile("^[0-9a-f]{64}$")

func validRuntime(mode, name string) bool {
	switch mode {
	case "", "auto", "host", "none":
		return true
	case "docker":
		return containerName.MatchString(name)
	}
	return false
}

func (a *API) containers(id uint) ([]string, error) {
	out, e := a.SSH.Run(id, "docker ps --format '{{.Names}}'")
	if e != nil {
		return nil, errors.New("无法列出容器，请检查 Docker 服务和 SSH 账号权限")
	}
	names := []string{}
	for _, name := range strings.Fields(string(out)) {
		if containerName.MatchString(name) {
			names = append(names, name)
		}
	}
	return names, nil
}
func (a *API) listContainers(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	names, e := a.containers(id)
	if e != nil {
		fail(c, 502, e.Error())
		return
	}
	c.JSON(200, names)
}

func (a *API) resolveNginx(s model.Server) nginxRuntime {
	r := nginxRuntime{}
	switch s.NginxMode {
	case "none":
		r.err = errors.New("此服务器已停用 Nginx")
		return r
	case "host":
		return r
	case "docker":
		r.name = s.NginxContainer
	default:
		_, hostErr := a.SSH.Run(s.ID, "command -v nginx >/dev/null || test -x /usr/sbin/nginx")
		// Inspect image and startup command without running commands in unrelated containers.
		data, e := a.SSH.Run(s.ID, "docker ps --format '{{.Names}} {{.Image}} {{.Command}}'")
		if e != nil {
			if hostErr != nil {
				r.err = errors.New("未发现宿主机 Nginx，请检查 Docker 权限或指定容器")
			}
			return r
		}
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 || !containerName.MatchString(fields[0]) || !strings.Contains(strings.ToLower(line), "nginx") {
				continue
			}
			if hostErr == nil || r.name != "" {
				r.err = errors.New("发现多个 Nginx 实例，请在服务器管理中指定宿主机或容器")
				return r
			}
			r.name = fields[0]
		}
		if r.name == "" {
			if hostErr != nil {
				r.err = errors.New("未识别 Nginx，请在服务器管理中指定容器")
			}
			return r
		}
	}
	if !containerName.MatchString(r.name) {
		r.err = errors.New("无效的容器名称")
		return r
	}
	const inspect = `docker inspect --type container --format '{"ID":{{json .Id}},"Running":{{json .State.Running}},"Mode":{{json .HostConfig.NetworkMode}},"Mounts":{{json .Mounts}},"Ports":{{json .NetworkSettings.Ports}}}' `
	data, e := a.SSH.Run(s.ID, inspect+shellQuote(r.name))
	var meta struct {
		ID, Mode string
		Running  bool
		Mounts   []dockerMount
		Ports    map[string][]struct{ HostPort string }
	}
	if e != nil || json.Unmarshal(data, &meta) != nil || !meta.Running || !containerID.MatchString(meta.ID) {
		r.err = errors.New("无法读取运行中的 Nginx 容器，请检查容器名及 Docker 权限")
		return r
	}
	r.container = meta.ID
	r.hostNetwork = meta.Mode == "host"
	r.mounts = meta.Mounts
	sort.Slice(r.mounts, func(i, j int) bool { return len(r.mounts[i].Destination) > len(r.mounts[j].Destination) })
	r.ports = map[int]int{}
	for k, bindings := range meta.Ports {
		if !strings.HasSuffix(k, "/tcp") || len(bindings) == 0 {
			continue
		}
		p, _ := strconv.Atoi(strings.TrimSuffix(k, "/tcp"))
		h, _ := strconv.Atoi(bindings[0].HostPort)
		if p > 0 && h > 0 {
			r.ports[p] = h
		}
	}
	return r
}

func (a *API) runtimeFor(id uint) nginxRuntime {
	if v, ok := a.nginxSessions.Load(id); ok {
		return v.(nginxRuntime)
	}
	return nginxRuntime{err: errors.New("请重新连接服务器以识别 Nginx")}
}
func (r nginxRuntime) port(p int) int {
	if r.container == "" || r.hostNetwork {
		return p
	}
	return r.ports[p]
}
func (r nginxRuntime) command(flags string) string {
	if r.container != "" {
		return "docker exec " + r.container + " nginx " + flags + " 2>&1"
	}
	if flags == "-T" {
		return nginxScanCommand
	}
	return "if command -v nginx >/dev/null; then nginx " + flags + " 2>&1; else /usr/sbin/nginx " + flags + " 2>&1; fi"
}
func (a *API) runNginx(id uint, flags string) ([]byte, error) {
	r := a.runtimeFor(id)
	if r.err != nil {
		return nil, r.err
	}
	return a.SSH.Run(id, r.command(flags))
}

// Refuse stale container sessions and paths redirected outside a bind mount.
func (a *API) checkWrite(id uint, host string) error {
	r := a.runtimeFor(id)
	if r.err != nil {
		return r.err
	}
	if r.container == "" {
		return nil
	}
	q := shellQuote(host)
	cmd := `test "$(docker inspect --type container --format '{{.Id}} {{.State.Running}}' ` + shellQuote(r.name) + `)" = ` + shellQuote(r.container+" true") + ` && test "$(realpath -m -- ` + q + `)" = ` + q
	if _, e := a.SSH.Run(id, cmd); e != nil {
		return errors.New("容器已变化或挂载路径含符号链接，请检查后重新连接")
	}
	return nil
}

// Preserve existing host binding keys, and isolate the same path and port
// across containers without rebuilding the SQLite composite primary key.
func (r nginxRuntime) bindingPrefix() string {
	if r.name == "" {
		return ""
	}
	return "docker://" + r.name
}

// Docker resolves nested mounts before their parents. Never fall through a
// named volume or read-only mount to the same pathname on the SSH host.
func (r nginxRuntime) mapped(p string, write bool) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	if r.container == "" {
		return p, nil
	}
	if !safeRoot(p) || path.Clean(p) != p || p == "/" {
		return "", errors.New("无效的容器路径")
	}
	for _, m := range r.mounts {
		if p != m.Destination && !strings.HasPrefix(p, m.Destination+"/") {
			continue
		}
		if m.Type != "bind" || write && !m.RW || !safeRoot(m.Source) || m.Source == "/" {
			break
		}
		return path.Join(m.Source, strings.TrimPrefix(p, m.Destination)), nil
	}
	return "", fmt.Errorf("容器路径 %s 缺少可用的 bind 挂载，请检查目录映射及读写权限", p)
}
func (r nginxRuntime) siteRoot(p string) (string, bool, error) {
	target, err := r.mapped(p, true)
	if err != nil {
		return "", false, err
	}
	exact := false
	for _, m := range r.mounts {
		if strings.HasPrefix(m.Destination, p+"/") {
			return "", false, errors.New("网站目录含嵌套挂载，不能整体替换")
		}
		if p == m.Destination {
			exact = true
		}
	}
	return target, exact, nil
}
func (r nginxRuntime) validDefaultRoot(root string) bool {
	return path.Dir(root) == r.siteParent(defaultSiteParent) && defaultSiteRootRE.MatchString(path.Join(defaultSiteParent, path.Base(root)))
}
func (r nginxRuntime) siteParent(parent string) string {
	if _, e := r.mapped(parent, true); e == nil {
		return parent
	}
	for _, m := range r.mounts {
		if m.Type == "bind" && m.RW && (m.Destination == "/usr/share/nginx/html" || m.Destination == "/var/www") {
			return m.Destination
		}
	}
	return parent
}
func (r nginxRuntime) suggestPort(reference int, custom *int, used map[int]bool) (int, error) {
	best := 0
	for p := range r.ports {
		if custom != nil && *custom != p || used[p] {
			continue
		}
		if best == 0 || p > reference && best <= reference || (p > reference) == (best > reference) && p < best {
			best = p
		}
	}
	if best == 0 {
		return 0, errors.New("没有可用的容器端口，请先发布未被 Nginx 占用的 TCP 端口")
	}
	return best, nil
}
