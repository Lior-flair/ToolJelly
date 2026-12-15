package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAnalysisRouteImportFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dsn := fmt.Sprintf("file:analysis-%d?mode=memory&cache=shared", time.Now().UnixNano())
	database, err := gorm.Open(sqlite.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(
		&model.AnalysisProject{},
		&model.RouteParseTemplate{},
		&model.RouteSnapshot{},
		&model.ImportedRoute{},
		&model.RoutePermission{},
	); err != nil {
		t.Fatal(err)
	}

	const token = "analysis-test-token"
	app := &API{DB: database, sessions: map[string]time.Time{token: time.Now().Add(time.Hour)}}
	router := app.Router()

	projectResponse := requestJSON(router, http.MethodPost, "/api/analysis/projects", token, gin.H{
		"name": "管理后台",
		"key":  "admin-web",
	})
	if projectResponse.Code != http.StatusCreated {
		t.Fatalf("create project failed: %d %s", projectResponse.Code, projectResponse.Body.String())
	}
	var project model.AnalysisProject
	decodeResponse(t, projectResponse.Body.Bytes(), &project)

	config := gin.H{
		"routeListPath": "data.routes",
		"fields": gin.H{
			"children":    []string{"children"},
			"routeId":     []string{"id"},
			"name":        []string{"name"},
			"path":        []string{"path"},
			"component":   []string{"component"},
			"permissions": []string{"permissions"},
		},
	}
	templateResponse := requestJSON(router, http.MethodPost, "/api/analysis/templates", token, gin.H{
		"projectId": project.ID,
		"name":      "通用后台路由",
		"scene":     "route_response",
		"config":    config,
	})
	if templateResponse.Code != http.StatusCreated {
		t.Fatalf("create template failed: %d %s", templateResponse.Code, templateResponse.Body.String())
	}
	var template model.RouteParseTemplate
	decodeResponse(t, templateResponse.Body.Bytes(), &template)
	defaultResponse := requestJSON(router, http.MethodPut, fmt.Sprintf("/api/analysis/projects/%d/default-template", project.ID), token, gin.H{"templateId": template.ID})
	if defaultResponse.Code != http.StatusOK {
		t.Fatalf("set default template failed: %d %s", defaultResponse.Code, defaultResponse.Body.String())
	}

	payload := gin.H{"data": gin.H{"routes": []gin.H{{
		"id": "users", "name": "用户管理", "path": "/users", "component": "views/users/index.vue",
		"permissions": []string{"user:list"},
	}}}}
	autoPreview := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/projects/%d/route-imports/preview", project.ID), token, gin.H{"payload": payload})
	if autoPreview.Code != http.StatusOK || !bytes.Contains(autoPreview.Body.Bytes(), []byte(fmt.Sprintf(`"matchedTemplateId":%d`, template.ID))) {
		t.Fatalf("automatic template match failed: %d %s", autoPreview.Code, autoPreview.Body.String())
	}
	copyResponse := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/templates/%d/copy", template.ID), token, gin.H{"projectId": project.ID})
	if copyResponse.Code != http.StatusCreated {
		t.Fatalf("copy template failed: %d %s", copyResponse.Code, copyResponse.Body.String())
	}
	exportResponse := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/templates/%d/export", template.ID), token, nil)
	if exportResponse.Code != http.StatusOK || !bytes.Contains(exportResponse.Body.Bytes(), []byte(`"format":"zero-devops-route-template/v1"`)) {
		t.Fatalf("export template failed: %d %s", exportResponse.Code, exportResponse.Body.String())
	}
	var exported any
	decodeResponse(t, exportResponse.Body.Bytes(), &exported)
	importResponse := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/templates/import?projectId=%d", project.ID), token, exported)
	if importResponse.Code != http.StatusCreated {
		t.Fatalf("import template failed: %d %s", importResponse.Code, importResponse.Body.String())
	}
	previewResponse := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/projects/%d/route-imports/preview", project.ID), token, gin.H{
		"templateId": template.ID,
		"payload":    payload,
	})
	if previewResponse.Code != http.StatusOK || !bytes.Contains(previewResponse.Body.Bytes(), []byte(`"componentKey":"views/users/index.vue"`)) {
		t.Fatalf("preview failed: %d %s", previewResponse.Code, previewResponse.Body.String())
	}

	commitResponse := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/projects/%d/route-imports/commit", project.ID), token, gin.H{
		"templateId": template.ID,
		"payload":    payload,
		"sourceType": "login_response",
		"scope":      "role_scoped",
		"roleLabel":  "管理员",
	})
	if commitResponse.Code != http.StatusCreated {
		t.Fatalf("commit failed: %d %s", commitResponse.Code, commitResponse.Body.String())
	}
	var snapshot model.RouteSnapshot
	decodeResponse(t, commitResponse.Body.Bytes(), &snapshot)
	if snapshot.RouteCount != 1 || snapshot.PermissionCount != 1 || !snapshot.IsCurrent {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}

	changedPayload := gin.H{"data": gin.H{"routes": []gin.H{
		{"id": "users", "name": "用户列表", "path": "/users", "component": "views/users/list.vue", "permissions": []string{"user:list"}},
		{"id": "roles", "name": "角色管理", "path": "/roles", "component": "views/roles/index.vue", "permissions": []string{"role:list"}},
	}}}
	secondResponse := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/projects/%d/route-imports/commit", project.ID), token, gin.H{"templateId": template.ID, "payload": changedPayload})
	if secondResponse.Code != http.StatusCreated {
		t.Fatalf("second commit failed: %d %s", secondResponse.Code, secondResponse.Body.String())
	}
	var second model.RouteSnapshot
	decodeResponse(t, secondResponse.Body.Bytes(), &second)
	diffResponse := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/projects/%d/route-snapshots/%d/diff?baseSnapshotId=%d", project.ID, second.ID, snapshot.ID), token, nil)
	if diffResponse.Code != http.StatusOK || !bytes.Contains(diffResponse.Body.Bytes(), []byte(`"addedRoutes":["/roles"]`)) || !bytes.Contains(diffResponse.Body.Bytes(), []byte(`"changedRoutes":["/users"]`)) {
		t.Fatalf("snapshot diff failed: %d %s", diffResponse.Code, diffResponse.Body.String())
	}
	activateResponse := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/projects/%d/route-snapshots/%d/activate", project.ID, snapshot.ID), token, nil)
	if activateResponse.Code != http.StatusOK {
		t.Fatalf("activate snapshot failed: %d %s", activateResponse.Code, activateResponse.Body.String())
	}
	deleteResponse := requestJSON(router, http.MethodDelete, fmt.Sprintf("/api/analysis/projects/%d/route-snapshots/%d", project.ID, second.ID), token, nil)
	if deleteResponse.Code != http.StatusOK {
		t.Fatalf("delete historical snapshot failed: %d %s", deleteResponse.Code, deleteResponse.Body.String())
	}

	const secretHeader = "Bearer stage-two-secret"
	remote := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != secretHeader {
			t.Errorf("authorization header was not forwarded")
		}
		response.Header().Set("Content-Type", "application/json")
		_, _ = response.Write([]byte(`{"data":{"routes":[{"id":"online","name":"在线路由","path":"/online","component":"views/online.vue","permissions":["online:list"]}]}}`))
	}))
	defer remote.Close()
	remoteURL, _ := url.Parse(remote.URL)
	allowResponse := requestJSON(router, http.MethodPut, fmt.Sprintf("/api/analysis/projects/%d/allowed-hosts", project.ID), token, gin.H{"hosts": []string{remoteURL.Host}})
	if allowResponse.Code != http.StatusOK {
		t.Fatalf("update allowed hosts failed: %d %s", allowResponse.Code, allowResponse.Body.String())
	}
	fetchResponse := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/projects/%d/route-imports/fetch", project.ID), token, gin.H{
		"url": remote.URL, "method": "GET", "headers": gin.H{"Authorization": secretHeader}, "templateId": template.ID,
	})
	if fetchResponse.Code != http.StatusOK || !bytes.Contains(fetchResponse.Body.Bytes(), []byte(`"path":"/online"`)) || bytes.Contains(fetchResponse.Body.Bytes(), []byte("stage-two-secret")) {
		t.Fatalf("online preview failed or leaked a secret: %d %s", fetchResponse.Code, fetchResponse.Body.String())
	}
	commitFetchResponse := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/projects/%d/route-imports/fetch", project.ID), token, gin.H{
		"url": remote.URL, "method": "GET", "headers": gin.H{"Authorization": secretHeader}, "templateId": template.ID, "commit": true,
	})
	if commitFetchResponse.Code != http.StatusCreated || bytes.Contains(commitFetchResponse.Body.Bytes(), []byte("stage-two-secret")) {
		t.Fatalf("online commit failed or leaked a secret: %d %s", commitFetchResponse.Code, commitFetchResponse.Body.String())
	}
	blockedFetch := requestJSON(router, http.MethodPost, fmt.Sprintf("/api/analysis/projects/%d/route-imports/fetch", project.ID), token, gin.H{
		"url": "https://not-allowed.example/routes", "headers": gin.H{"Authorization": secretHeader}, "templateId": template.ID,
	})
	if blockedFetch.Code != http.StatusBadRequest || bytes.Contains(blockedFetch.Body.Bytes(), []byte("stage-two-secret")) {
		t.Fatalf("allowlist rejection failed or leaked a secret: %d %s", blockedFetch.Code, blockedFetch.Body.String())
	}

	routesResponse := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/projects/%d/routes", project.ID), token, nil)
	if routesResponse.Code != http.StatusOK || !bytes.Contains(routesResponse.Body.Bytes(), []byte(`"path":"/online"`)) {
		t.Fatalf("routes query failed: %d %s", routesResponse.Code, routesResponse.Body.String())
	}
	var duplicate model.RouteParseTemplate
	decodeResponse(t, copyResponse.Body.Bytes(), &duplicate)
	set := requestJSON(router, http.MethodPut, fmt.Sprintf("/api/analysis/projects/%d/default-template", project.ID), token, gin.H{"templateId": duplicate.ID})
	if set.Code != 200 {
		t.Fatal(set.Body.String())
	}
	deleted := requestJSON(router, http.MethodDelete, fmt.Sprintf("/api/analysis/templates/%d", duplicate.ID), token, nil)
	var refreshed model.AnalysisProject
	if deleted.Code != 200 || database.First(&refreshed, project.ID).Error != nil || refreshed.DefaultTemplateID != nil {
		t.Fatal("deleted template remained default", deleted.Body.String())
	}
}

func decodeResponse(t *testing.T, body []byte, destination any) {
	t.Helper()
	if err := json.Unmarshal(body, destination); err != nil {
		t.Fatalf("decode response: %v (%s)", err, string(body))
	}
}
