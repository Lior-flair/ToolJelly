package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestMediaInstallOrigin(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8000/api/media/install", nil)
	req.RemoteAddr = "127.0.0.1:51234"
	req.Header.Set("Origin", "http://127.0.0.1:8000")
	if localMediaRequest(req) {
		t.Fatal("missing action header")
	}
	req.Header.Set("X-ZDS-Media", "install")
	if !localMediaRequest(req) {
		t.Fatal("local app rejected")
	}
	req.Header.Set("Origin", "http://localhost:9000")
	if localMediaRequest(req) {
		t.Fatal("unrelated origin accepted")
	}
	req.Header.Set("Origin", "http://127.0.0.1:8000")
	req.RemoteAddr = "192.0.2.1:1234"
	if localMediaRequest(req) {
		t.Fatal("remote caller accepted")
	}
}

func TestMediaEnvironmentPersistence(t *testing.T) {
	a := &API{DataDir: t.TempDir()}
	root := filepath.Join(t.TempDir(), "中文 目录 & test")
	bin := filepath.Join(root, "venv", "Scripts")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"python.exe", "ffmpeg.exe", "whisper.exe"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.saveMediaEnvironment(root); err != nil {
		t.Fatal(err)
	}
	if err := a.saveMediaEnvironment(t.TempDir()); err == nil {
		t.Fatal("incomplete install activated")
	}
	next := &API{DataDir: a.DataDir}
	whisper, missing, path := next.mediaRuntime()
	if path != root || len(missing) != 0 || whisper != filepath.Join(bin, "whisper.exe") {
		t.Fatal(path, whisper, missing)
	}
	env := mediaCommandEnv(whisper)
	if !strings.HasPrefix(env[len(env)-1], "PATH="+bin+string(os.PathListSeparator)) {
		t.Fatal("missing FFmpeg path")
	}
}

func TestMediaPowerShellProgress(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows installer")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a := &API{}
	// Exercise the same process, UTF-8 stream and parser without opening a picker or downloading packages.
	cmd := mediaPowerShell(ctx, `[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
    $ErrorActionPreference = "Stop"
    [void][scriptblock]::Create(@'
`+mediaInstaller+"\n'@\n)\n"+`
    Write-Output 'STEP:正在检查'
    `)
	if err := a.runMediaScript(cmd, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if a.mediaEnv.state.Stage != "正在检查" {
		t.Fatal(a.mediaEnv.state.Stage)
	}
}
