package api

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"zero-devops-shell/internal/db"
	"zero-devops-shell/internal/model"
)

func TestProfilesAndBindings(t *testing.T) {
	dir := t.TempDir()
	database, err := db.Open(filepath.Join(dir, "profiles.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := database.DB()
	defer sqlDB.Close()
	root := filepath.Join(dir, "frontend")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	app := &API{DB: database, pickedRoot: root}
	router := app.Router()
	call := func(method, path string, body any, status int) string {
		t.Helper()
		w := requestJSON(router, method, "/api/"+path, body)
		if w.Code != status {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	p := gin.H{"key": "test-frontend", "name": "Web", "kind": "frontend", "root": root}
	call("POST", "analysis/projects", p, 201)
	test := model.BuildProfile{Manager: "npm", Install: "ci", Script: "build:test", Output: "dist", EnvFile: ".env.test"}
	production := model.BuildProfile{Manager: "pnpm", Install: "install", Script: "build", Output: "build"}
	profiles := map[string]model.BuildProfile{"test": test, "production": production}
	p["profiles"] = profiles
	call("PUT", "analysis/projects/1", p, 200)
	var projects []model.AnalysisProject
	if err := json.Unmarshal([]byte(call("GET", "analysis/projects", nil, 200)), &projects); err != nil || len(projects) != 1 || projects[0].Profiles["test"] != test || projects[0].Profiles["production"] != production {
		t.Fatal(err, projects)
	}
	for _, field := range []string{"script", "path", "file"} {
		bad := test
		switch field {
		case "script":
			bad.Script = "build && other"
		case "path":
			bad.Output = "../outside"
		case "file":
			bad.EnvFile = "../.env"
		}
		profiles["test"] = bad
		call("PUT", "analysis/projects/1", p, 400)
	}
	site := model.NginxService{ServerID: 1, RootPath: "/var/www/test", ListenPort: 8200}
	if err := database.Create(&site).Error; err != nil {
		t.Fatal(err)
	}
	link := gin.H{"projectId": 1, "environment": "test", "root": site.RootPath, "port": site.ListenPort}
	call("PUT", "servers/1/bindings", link, 204)
	link["environment"] = "production"
	call("PUT", "servers/1/bindings", link, 204)
	var links []model.SiteBinding
	if err := json.Unmarshal([]byte(call("GET", "servers/1/bindings", nil, 200)), &links); err != nil || len(links) != 1 || links[0].Environment != "production" {
		t.Fatal(err, links)
	}
	call("DELETE", "analysis/projects/1", nil, 200)
	if call("GET", "servers/1/bindings", nil, 200) != "[]" {
		t.Fatal("orphan site link")
	}
}

func TestProjectSnapshot(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	profile := model.BuildProfile{Output: "dist", EnvFile: ".env.test"}
	for _, name := range []string{"index.html", "dist/index.html", "node_modules/pkg/package.json", ".env.test", ".env.production", ".git/config", "server.key"} {
		path := filepath.Join(src, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := snapshotProject(context.Background(), src, dst, true, profile); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dst)
	if err != nil || len(entries) != 2 || entries[0].Name() != ".env.test" || entries[1].Name() != "index.html" {
		t.Fatal(entries, err)
	}
	release := projectRelease{project: model.AnalysisProject{Root: src}, profile: profile}
	files, err := release.prepare(context.Background(), t.TempDir(), "prebuilt", func(taskEvent) {})
	if err != nil || len(files) != 1 || files[0].RelativePath != "index.html" {
		t.Fatal(files, err)
	}
	release.profile.Output = "missing"
	if _, err := release.prepare(context.Background(), t.TempDir(), "prebuilt", func(taskEvent) {}); err == nil {
		t.Fatal("missing output accepted")
	}
}
