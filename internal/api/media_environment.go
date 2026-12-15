package api

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf16"

	"github.com/gin-gonic/gin"
)

//go:embed install_media.ps1
var mediaInstaller string

const folderPicker = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.Application]::EnableVisualStyles()
$dialog = New-Object System.Windows.Forms.FolderBrowserDialog
$dialog.Description = '__DESCRIPTION__'
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$owner.ShowInTaskbar = $false
$owner.Opacity = 0
try {
    $owner.Show()
    if ($dialog.ShowDialog($owner) -eq [System.Windows.Forms.DialogResult]::OK) {
        [Console]::Write($dialog.SelectedPath)
    }
} finally { $dialog.Dispose(); $owner.Dispose() }
`

type mediaInstallState struct {
	Running   bool   `json:"running"`
	Stage     string `json:"stage"`
	Directory string `json:"directory"`
	Error     string `json:"error"`
}

type mediaEnvironment struct {
	sync.Mutex
	state mediaInstallState
}

func (a *API) mediaConfigPath() string {
	return filepath.Join(a.DataDir, "media-environment.txt")
}

func (a *API) mediaRuntime() (string, []string, string) {
	if a.DataDir != "" {
		data, err := os.ReadFile(a.mediaConfigPath())
		root := string(data)
		if err == nil && filepath.IsAbs(root) {
			bin := filepath.Join(root, "venv", "Scripts")
			whisper := filepath.Join(bin, "whisper.exe")
			if regularFile(whisper) && regularFile(filepath.Join(bin, "ffmpeg.exe")) && regularFile(filepath.Join(bin, "python.exe")) {
				return whisper, []string{}, root
			}
		}
	}
	whisper, missing := mediaDependencies()
	return whisper, missing, ""
}

func regularFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

func mediaCommandEnv(whisper string) []string {
	env := append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1", "PYTHONUNBUFFERED=1")
	if filepath.IsAbs(whisper) {
		env = append(env, "PATH="+filepath.Dir(whisper)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	return env
}

func localMediaRequest(r *http.Request) bool {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(remote).IsLoopback() || r.Header.Get("X-ZDS-Media") != "install" {
		return false
	}
	origin, err := url.Parse(r.Header.Get("Origin"))
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") || !strings.EqualFold(origin.Host, r.Host) {
		return false
	}
	return origin.Hostname() == "localhost" || net.ParseIP(origin.Hostname()).IsLoopback()
}

func mediaPowerShell(ctx context.Context, script string) *exec.Cmd {
	units := utf16.Encode([]rune(script))
	data := make([]byte, len(units)*2)
	for i, u := range units {
		binary.LittleEndian.PutUint16(data[i*2:], u)
	}
	shell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, shell, "-NoProfile", "-STA", "-EncodedCommand", base64.StdEncoding.EncodeToString(data))
	configureHiddenProcess(cmd)
	configureProcessCancellation(cmd)
	return cmd
}

func (a *API) installMedia(c *gin.Context) {
	if !localMediaRequest(c.Request) {
		fail(c, http.StatusForbidden, "请在本机应用中添加环境")
		return
	}
	if !a.canInstallMedia() {
		fail(c, http.StatusNotImplemented, "自动安装仅支持 Windows x64 桌面环境")
		return
	}
	if !a.transcriptionMu.TryLock() {
		fail(c, http.StatusConflict, "正在转写或安装环境，请稍后再试")
		return
	}
	a.mediaEnv.Lock()
	a.mediaEnv.state = mediaInstallState{Running: true, Stage: "请在系统窗口中选择安装目录"}
	a.mediaEnv.Unlock()
	go a.runMediaInstall(strings.HasPrefix(c.GetHeader("Accept-Language"), "en"))
	c.Status(http.StatusAccepted)
}

func (a *API) canInstallMedia() bool {
	return a.DataDir != "" && runtime.GOOS == "windows" && runtime.GOARCH == "amd64"
}

func (a *API) runMediaInstall(english bool) {
	defer a.transcriptionMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Minute)
	defer cancel()
	var result mediaInstallState
	defer func() {
		if ctx.Err() != nil {
			result.Error = "安装超时，请检查网络后重试"
		}
		a.mediaEnv.Lock()
		a.mediaEnv.state = result
		a.mediaEnv.Unlock()
	}()
	description := "选择安装目录。确定后将在新子目录中联网安装 Python、Whisper 和 FFmpeg。"
	if english {
		description = "Select a folder to download and install Python, Whisper and FFmpeg in a new subfolder."
	}
	output, err := mediaPowerShell(ctx, strings.Replace(folderPicker, "__DESCRIPTION__", description, 1)).Output()
	if err != nil {
		result.Error = "无法打开目录选择器，请检查 Windows PowerShell 是否可用"
		return
	}
	parent := strings.TrimPrefix(string(output), "\ufeff")
	if parent == "" {
		return
	}
	if !filepath.IsAbs(parent) || strings.HasPrefix(parent, `\\`) {
		result.Error = "请选择本地磁盘上的文件夹"
		return
	}
	root, err := os.MkdirTemp(parent, "ZeroMedia-")
	if err != nil {
		result.Error = "无法创建环境，请选择有写入权限的目录"
		return
	}
	result.Directory = root
	a.mediaEnv.Lock()
	a.mediaEnv.state.Directory = root
	a.mediaEnv.state.Stage = "正在启动安装脚本"
	a.mediaEnv.Unlock()
	cmd := mediaPowerShell(ctx, mediaInstaller)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "ZDS_MEDIA_DIR="+root)
	if err = a.runMediaScript(cmd, root); err != nil {
		result.Error = err.Error()
		return
	}
	if err = a.saveMediaEnvironment(root); err != nil {
		result.Error = err.Error()
		return
	}
	result.Stage = "安装完成，已启用本机环境"
}

func (a *API) runMediaScript(cmd *exec.Cmd, root string) error {
	log, err := os.OpenFile(filepath.Join(root, "install.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return errors.New("无法创建安装日志")
	}
	defer log.Close()
	cmd.Stderr = log
	out, err := cmd.StdoutPipe()
	if err != nil {
		return errors.New("无法读取安装进度")
	}
	if err = cmd.Start(); err != nil {
		return errors.New("无法启动安装脚本")
	}
	scanner := bufio.NewScanner(io.TeeReader(out, log))
	for scanner.Scan() {
		if stage, ok := strings.CutPrefix(scanner.Text(), "STEP:"); ok {
			a.mediaEnv.Lock()
			a.mediaEnv.state.Stage = stage
			a.mediaEnv.Unlock()
		}
	}
	if scanner.Err() != nil {
		_, _ = io.Copy(io.Discard, out)
	}
	if err = cmd.Wait(); err != nil {
		a.mediaEnv.Lock()
		stage := a.mediaEnv.state.Stage
		a.mediaEnv.Unlock()
		return errors.New(stage + "时出错，请检查网络和磁盘空间，详情见安装目录下的 install.log")
	}
	return nil
}

func (a *API) saveMediaEnvironment(root string) error {
	for _, name := range []string{"python.exe", "ffmpeg.exe", "whisper.exe"} {
		if !regularFile(filepath.Join(root, "venv", "Scripts", name)) {
			return errors.New("安装验证失败，缺少 " + name)
		}
	}
	file, err := os.CreateTemp(a.DataDir, "media-config-")
	if err != nil {
		return errors.New("无法创建环境配置")
	}
	defer os.Remove(file.Name())
	_, writeErr := file.WriteString(root)
	if closeErr := file.Close(); writeErr != nil || closeErr != nil || os.Rename(file.Name(), a.mediaConfigPath()) != nil {
		return errors.New("无法保存环境路径，请检查应用数据目录权限")
	}
	return nil
}
