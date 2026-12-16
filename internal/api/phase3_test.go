package api

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"zero-devops-shell/internal/db"
	"zero-devops-shell/internal/model"
)

func TestActivityExcludesPayload(t *testing.T) {
	store, err := db.Open(filepath.Join(t.TempDir(), "activity.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := store.DB()
	defer sqlDB.Close()
	router := (&API{DB: store}).Router()
	req := gin.H{"page": "home", "action": "工作台", "password": "private-value"}
	if w := requestJSON(router, "POST", "/api/activity", req); w.Code != 204 {
		t.Fatal(w.Body)
	}
	requestJSON(router, "PUT", "/api/workspace?hidden=private-value", req)
	for range 2 {
		w := requestJSON(router, "GET", "/api/activity", nil)
		var list []model.Activity
		if json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list) != 2 || strings.Contains(w.Body.String(), "private-value") || list[0].Action != "PUT /api/workspace" || list[1].Action != "工作台" {
			t.Fatal(w.Body)
		}
	}
}

func TestToolBuildDownload(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("Go required")
	}
	dir := t.TempDir()
	store, err := db.Open(filepath.Join(dir, "tool.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := store.DB()
	defer sqlDB.Close()
	root := filepath.Join(dir, "src")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"go.mod": "module fixture\n\ngo 1.23\n", "main.go": "package main\nfunc main(){}"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.Create(&model.AnalysisProject{Kind: "tool", Root: root, Key: "tool-fixture", Name: "fixture"}).Error; err != nil {
		t.Fatal(err)
	}
	router := (&API{DB: store}).Router()
	w := requestJSON(router, "POST", "/api/analysis/projects/1/build", gin.H{"entry": ".", "engine": "go", "environment": "test"})
	if w.Code != 200 || w.Body.Len() < 1024 || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(w.Code, w.Body.Len(), w.Header())
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 2 {
		t.Fatal("checkout changed")
	}
}

func TestRemoteSwapAndRollback(t *testing.T) {
	cmd := exec.Command("sh", "-s")
	if runtime.GOOS == "windows" {
		if os.Getenv("JELLY_WSL_SWAP_TEST") != "1" {
			t.Skip("requires local WSL")
		}
		cmd = exec.Command("wsl.exe", "-d", "Ubuntu-26.04", "--exec", "sh", "-s")
	}
	r := model.Release{Root: "site"}
	fixture := `set -eu
tmp=$(mktemp -d)
cd "$tmp"
trap 'rm -rf -- "$tmp"' EXIT
mkdir site incoming
echo old > site/index.html
echo new > incoming/index.html
` + swapScript(r, "incoming", "saved") + `
test "$(cat site/index.html)" = new
test "$(cat saved/previous/index.html)" = old
` + swapScript(r, "saved/previous", "undo") + `
test "$(cat site/index.html)" = old
test "$(cat undo/previous/index.html)" = new
`
	service := model.Release{Root: "app.jar", Unit: "fixture.service"}
	fixture += `
echo old > app.jar
echo new > new.jar
systemctl(){ if [ "$1" = is-active ];then return 1;fi;return 0; }
if (
` + swapScript(service, "new.jar", "backup") + `
);then exit 1;fi
test "$(cat app.jar)" = old
`
	cmd.Stdin = strings.NewReader(fixture)
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
}

func TestReleaseHistoryHidesSnapshotAndMarksInterruption(t *testing.T) {
	file := filepath.Join(t.TempDir(), "history.db")
	store, err := db.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Create(&model.Release{Kind: "replace", Root: "/var/www/site", Host: "local", Status: "running", Snapshot: "/private-backup/previous"}).Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := store.DB()
	sqlDB.Close()
	store, err = db.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ = store.DB()
	defer sqlDB.Close()
	w := requestJSON((&API{DB: store}).Router(), "GET", "/api/releases", nil)
	var list []model.Release
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list) != 1 || list[0].Status != "interrupted" || !list[0].Restorable || strings.Contains(w.Body.String(), "private-backup") {
		t.Fatal(w.Body)
	}
}
