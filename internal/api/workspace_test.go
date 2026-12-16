package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"zero-devops-shell/internal/db"
	"zero-devops-shell/internal/model"
)

func TestWorkspaceProjectLifecycle(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "workspace.db")
	open := func() *API {
		store, err := db.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, err := store.DB()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { sqlDB.Close() })
		return &API{DB: store}
	}
	app := open()
	router := app.Router()
	check := func(method, path string, body any, code int) string {
		t.Helper()
		response := requestJSON(router, method, "/api/"+path, body)
		if response.Code != code {
			t.Fatalf("%s %s: %d %s", method, path, response.Code, response.Body)
		}
		return response.Body.String()
	}
	root := filepath.Join(dir, "app")
	if err := os.MkdirAll(filepath.Join(root, "web"), 0700); err != nil {
		t.Fatal(err)
	}
	for path, contents := range map[string]string{"go.mod": "module example", "web/package.json": `{"dependencies":{"vue":"3"}}`} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := projectDir(root, "../"); ok {
		t.Fatal("accepted parent folder")
	}
	form := inspectProject(root)
	if form["kind"] != "tool" || form["frontend"] != "web" {
		t.Fatal(form)
	}
	form["key"] = "local-project"
	check("POST", "analysis/projects", form, 400)
	app.pickedRoot = root
	check("POST", "analysis/projects", form, 201)
	form["key"] = "duplicate"
	check("POST", "analysis/projects", form, 409)
	form["key"] = "local-project"
	form["name"] = "renamed"
	check("PUT", "analysis/projects/1", form, 200)
	check("PUT", "workspace", gin.H{"projectId": 1}, 200)
	check("PUT", "workspace", gin.H{"collapsed": true}, 200)
	check("PUT", "workspace", gin.H{"projectId": 2}, 409)
	router = open().Router()
	state := func() model.Workspace {
		var w model.Workspace
		if err := json.Unmarshal([]byte(check("GET", "workspace", nil, 200)), &w); err != nil {
			t.Fatal(err)
		}
		return w
	}
	if w := state(); !w.Collapsed || w.ProjectID != 1 {
		t.Fatal(w)
	}
	var rows []model.AnalysisProject
	if err := json.Unmarshal([]byte(check("GET", "analysis/projects", nil, 200)), &rows); err != nil || len(rows) != 1 || !rows[0].Valid || rows[0].Name != "renamed" || rows[0].LastUsed == nil {
		t.Fatal(err, rows)
	}
	check("DELETE", "analysis/projects/1", nil, 200)
	if w := state(); !w.Collapsed || w.ProjectID != 0 {
		t.Fatal(w)
	}
	if _, err := os.Stat(filepath.Join(root, "web", "package.json")); err != nil {
		t.Fatal(err)
	}
}
