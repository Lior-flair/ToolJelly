package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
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

	payload := gin.H{"data": gin.H{"routes": []gin.H{{
		"id": "users", "name": "用户管理", "path": "/users", "component": "views/users/index.vue",
		"permissions": []string{"user:list"},
	}}}}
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

	routesResponse := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/projects/%d/routes", project.ID), token, nil)
	if routesResponse.Code != http.StatusOK || !bytes.Contains(routesResponse.Body.Bytes(), []byte(`"path":"/users"`)) {
		t.Fatalf("routes query failed: %d %s", routesResponse.Code, routesResponse.Body.String())
	}
}

func decodeResponse(t *testing.T, body []byte, destination any) {
	t.Helper()
	if err := json.Unmarshal(body, destination); err != nil {
		t.Fatalf("decode response: %v (%s)", err, string(body))
	}
}
