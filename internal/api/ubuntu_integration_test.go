package api

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	appcrypto "zero-devops-shell/internal/crypto"
	"zero-devops-shell/internal/db"
	"zero-devops-shell/internal/sshmanager"
)

// Only run against the disposable loopback Ubuntu fixture. No production DB is used.
func TestUbuntuDeployment(t *testing.T) {
	password := os.Getenv("JELLY_FIXTURE_SECRET")
	if password == "" {
		t.Skip("requires isolated SSH/Nginx fixture")
	}
	t.Setenv("JELLY_FIXTURE_SECRET", "")
	dir := t.TempDir()
	database, err := db.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := database.DB()
	defer sqlDB.Close()
	cipher, err := appcrypto.New(filepath.Join(dir, "key"), "")
	if err != nil {
		t.Fatal(err)
	}
	ssh := sshmanager.New()
	defer ssh.Close()
	app := New(database, cipher, ssh)
	router := app.Router()
	call := func(method, path string, input any, want int) string {
		t.Helper()
		w := requestJSON(router, method, "/api/"+path, input)
		if w.Code != want {
			t.Fatalf("%s %d %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	input := gin.H{"ip": "127.0.0.1", "port": 23227, "username": "jelly", "password": password, "name": "Ubuntu fixture"}
	call("POST", "servers/test", input, 204)
	if ssh.ActiveID() != 0 {
		t.Fatal("probe persisted a connection")
	}
	call("POST", "servers", input, 201)
	connect := func() {
		reply := call("POST", "servers/1/connect", nil, 200)
		if strings.Contains(reply, "syncError") || ssh.ActiveID() != 1 {
			t.Fatal(reply)
		}
	}
	connect()
	root := fmt.Sprintf("/var/www/jelly-%d", time.Now().Unix())
	expectFailure := false
	publish := func(mode, content, build string) {
		t.Helper()
		var buf bytes.Buffer
		form := multipart.NewWriter(&buf)
		for k, v := range map[string]string{"port": "18277", "root": root, "mode": mode, "defaultTemplate": "true", "serviceFile": "/etc/nginx/conf.d/zero-devops-18277.conf", "serviceIndex": "0"} {
			if err := form.WriteField(k, v); err != nil {
				t.Fatal(err)
			}
		}
		endpoint := "/api/servers/1/deploy"
		if build == "" {
			part, err := form.CreateFormFile("files", "index.html")
			if err != nil {
				t.Fatal(err)
			}
			io.WriteString(part, content)
		} else {
			endpoint += "/project"
			form.WriteField("projectId", "1")
			form.WriteField("environment", "test")
			form.WriteField("buildMode", build)
		}
		form.Close()
		req := httptest.NewRequest("POST", endpoint, &buf)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.RemoteAddr = "127.0.0.1:12345"
		req.Host = "127.0.0.1:8080"
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		expected := `"stage":"complete","status":"done"`
		if expectFailure {
			expected = `"stage":"build","status":"error"`
		}
		if w.Code != 200 || !strings.Contains(w.Body.String(), expected) {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		client := http.Client{Timeout: 2 * time.Second}
		var got string
		for attempt := 0; attempt < 20; attempt++ {
			r, err := client.Get("http://127.0.0.1:18277/")
			if err == nil {
				b, _ := io.ReadAll(r.Body)
				r.Body.Close()
				got = string(b)
				if r.StatusCode == 200 && got == content {
					t.Log(mode, build, expected, r.StatusCode, got)
					return
				}
			} else {
				got = err.Error()
			}
			time.Sleep(150 * time.Millisecond)
		}
		t.Fatal("HTTP verification failed", got)
	}
	publish("create", "ToolJelly version 1", "")
	call("DELETE", "servers/1/connect", nil, 204)
	if ssh.ActiveID() != 0 {
		t.Fatal("disconnect failed")
	}
	connect()
	publish("replace", "ToolJelly version 2", "")
	project := filepath.Join(dir, "project")
	if err := os.MkdirAll(filepath.Join(project, "public-site"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		"public-site/index.html": "ToolJelly prebuilt",
		"package.json":           `{"name":"fixture","version":"1.0.0","scripts":{"build:test":"node build.js"}}`,
		"build.js":               `const fs=require("fs");fs.mkdirSync("public-site");fs.writeFileSync("public-site/index.html",fs.readFileSync(".env.test","utf8"))`,
		".env.test":              "ToolJelly built",
	} {
		if err := os.WriteFile(filepath.Join(project, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	app.pickedRoot = project
	call("POST", "analysis/projects", gin.H{"key": "test-web", "name": "Fixture", "kind": "frontend", "root": project, "profiles": gin.H{"test": gin.H{"output": "public-site", "manager": "npm", "script": "build:test", "install": "auto", "envFile": ".env.test"}}}, 201)
	call("PUT", "workspace", gin.H{"projectId": 1}, 200)
	publish("replace", "ToolJelly prebuilt", "prebuilt")
	publish("replace", "ToolJelly built", "source")
	if err := os.WriteFile(filepath.Join(project, "build.js"), []byte("process.exit(1)"), 0600); err != nil {
		t.Fatal(err)
	}
	expectFailure = true
	publish("replace", "ToolJelly built", "source")
	if data, err := os.ReadFile(filepath.Join(project, "public-site", "index.html")); err != nil || string(data) != "ToolJelly prebuilt" {
		t.Fatal("original modified")
	}
	if !strings.Contains(call("GET", "servers/1/bindings", nil, 200), `"environment":"test"`) {
		t.Fatal("missing binding")
	}
	call("PUT", "servers/1/bindings", gin.H{"root": root, "port": 18277, "projectId": 0}, 204)
	if call("GET", "servers/1/bindings", nil, 200) != "[]" {
		t.Fatal("failed to unlink")
	}
	call("DELETE", "servers/1/connect", nil, 204)
}
