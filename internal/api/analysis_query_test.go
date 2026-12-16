package api

import (
	"bytes"
	"fmt"
	"net/http"
	"testing"
	"time"

	"zero-devops-shell/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAnalysisLookupUsesLastSuccessfulProjectScan(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.AnalysisScan{}, &model.AnalysisCodeUnit{}, &model.AnalysisProject{}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"first", "second"} {
		if err := db.Create(&model.AnalysisProject{Name: key, Key: key}).Error; err != nil {
			t.Fatal(err)
		}
	}
	scans := []model.AnalysisScan{
		{ProjectID: 1, Status: "complete", LookupJSON: `[{"path":"/old"}]`},
		{ProjectID: 1, Status: "complete", LookupJSON: `[{"path":"/users"}]`},
		{ProjectID: 1, Status: "failed"},
		{ProjectID: 2, Status: "complete", LookupJSON: `[]`},
		{ProjectID: 3, Status: "complete"},
	}
	if err := db.Create(&scans).Error; err != nil {
		t.Fatal(err)
	}
	router := (&API{DB: db}).Router()
	save := requestJSON(router, http.MethodPut, "/api/analysis/projects/1/menus", []map[string]string{
		{"title": "Accounts", "path": "/users", "token": "not-persisted"},
	})
	if save.Code != http.StatusNoContent {
		t.Fatal(save.Body.String())
	}
	const sourceURL = "https://portal.example.org/api/menus"
	payload := map[string]any{
		"menus":  []map[string]string{{"title": "Accounts", "path": "/users"}},
		"source": map[string]string{"site": "https://portal.example.org/#/login", "method": "GET", "endpoint": sourceURL, "token": "not-persisted"},
	}
	if out := requestJSON(router, http.MethodPut, "/api/analysis/projects/1/menus", payload); out.Code != http.StatusNoContent {
		t.Fatal(out.Body.String())
	}
	payload["source"] = map[string]string{"site": "https://portal.example.org/login", "method": "GET", "endpoint": sourceURL + "?key=not-persisted"}
	if out := requestJSON(router, http.MethodPut, "/api/analysis/projects/1/menus", payload); out.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status: %d", out.Code)
	}
	for id, expected := range map[int]string{1: `"rows":[{"path":"/users"}]`, 2: `"rows":[]`, 3: "", 4: ""} {
		res := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/projects/%d/lookup", id), nil)
		if bytes.Contains(res.Body.Bytes(), []byte("not-persisted")) || bytes.Contains(res.Body.Bytes(), []byte("Accounts")) != (id == 1) || bytes.Contains(res.Body.Bytes(), []byte(sourceURL)) != (id == 1) {
			t.Fatalf("unexpected menu in project %d: %s", id, res.Body.String())
		}
		status := http.StatusOK
		if expected == "" {
			status = http.StatusNoContent
		}
		if res.Code != status || !bytes.Contains(res.Body.Bytes(), []byte(expected)) {
			t.Fatalf("project %d: %d %s", id, res.Code, res.Body.String())
		}
	}
}

func TestAnalysisBidirectionalQueriesReturnShortestDependencyChain(t *testing.T) {
	database, err := gorm.Open(sqlite.Open("file:query-test?mode=memory&cache=shared"))
	if err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(&model.AnalysisScan{}, &model.AnalysisCodeUnit{}, &model.AnalysisDependency{}, &model.AnalysisEndpoint{}, &model.AnalysisUsage{}, &model.RouteSnapshot{}, &model.ImportedRoute{}, &model.AnalysisPageRouteLink{}, &model.AnalysisCondition{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	scan := model.AnalysisScan{ProjectID: 7, Status: "complete", FileCount: 3, PageCount: 1, EndpointCount: 1, UsageCount: 1, CreatedAt: now, CompletedAt: &now}
	database.Create(&scan)
	service := model.AnalysisCodeUnit{ScanID: scan.ID, ProjectID: 7, Path: "src/api/users.ts", Kind: "service", ImportsJSON: "[]"}
	database.Create(&service)
	hook := model.AnalysisCodeUnit{ScanID: scan.ID, ProjectID: 7, Path: "src/hooks/useUsers.ts", Kind: "hook", ImportsJSON: "[]"}
	database.Create(&hook)
	page := model.AnalysisCodeUnit{ScanID: scan.ID, ProjectID: 7, Path: "src/views/users.vue", Kind: "page", ImportsJSON: "[]"}
	database.Create(&page)
	database.Create(&model.AnalysisDependency{ScanID: scan.ID, ProjectID: 7, FromUnitID: hook.ID, ToPath: service.Path, Status: "active", Evidence: "import"})
	database.Create(&model.AnalysisDependency{ScanID: scan.ID, ProjectID: 7, FromUnitID: page.ID, ToPath: hook.Path, Status: "active", Evidence: "import"})
	endpoint := model.AnalysisEndpoint{ScanID: scan.ID, ProjectID: 7, Method: "GET", Path: "/api/users"}
	database.Create(&endpoint)
	database.Create(&model.AnalysisUsage{ScanID: scan.ID, ProjectID: 7, EndpointID: endpoint.ID, UnitID: service.ID, File: service.Path, Line: 12, Status: "active", Evidence: "http_call", Expression: "api.get('/api/users')", Confidence: .95})
	snapshot := model.RouteSnapshot{ProjectID: 7, TemplateID: 1, SourceType: "route_response", Scope: "full", ContentSHA: "query", IsCurrent: true, CreatedAt: now}
	database.Create(&snapshot)
	route := model.ImportedRoute{SnapshotID: snapshot.ID, ExternalID: "users", Path: "/users", ComponentKey: "views/users.vue", Enabled: true}
	database.Create(&route)
	database.Create(&model.AnalysisPageRouteLink{ProjectID: 7, ScanID: scan.ID, RouteID: route.ID, UnitID: page.ID, Source: "component_key", Confidence: .98})
	database.Create(&model.AnalysisCondition{ScanID: scan.ID, ProjectID: 7, File: page.Path, Line: 3, Kind: "permission", Value: "user:list", Status: "active"})

	app := &API{DB: database}
	router := app.Router()
	apis := requestJSON(router, http.MethodGet, "/api/analysis/apis?projectId=7&path=users", nil)
	if apis.Code != http.StatusOK || !bytes.Contains(apis.Body.Bytes(), []byte(`"usageCount":1`)) {
		t.Fatalf("API list failed: %d %s", apis.Code, apis.Body.String())
	}
	detail := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/apis/%d/usages", endpoint.ID), nil)
	if detail.Code != http.StatusOK || !bytes.Contains(detail.Body.Bytes(), []byte(`"chain":["src/api/users.ts","src/hooks/useUsers.ts","src/views/users.vue"]`)) || !bytes.Contains(detail.Body.Bytes(), []byte(`"value":"user:list"`)) {
		t.Fatalf("API impact detail failed: %d %s", detail.Code, detail.Body.String())
	}
	pageAPIs := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/pages/%d/apis", page.ID), nil)
	if pageAPIs.Code != http.StatusOK || !bytes.Contains(pageAPIs.Body.Bytes(), []byte(`"chain":["src/views/users.vue","src/hooks/useUsers.ts","src/api/users.ts"]`)) {
		t.Fatalf("page API query failed: %d %s", pageAPIs.Code, pageAPIs.Body.String())
	}
	routePages := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/routes/%d/pages", route.ID), nil)
	if routePages.Code != http.StatusOK || !bytes.Contains(routePages.Body.Bytes(), []byte(page.Path)) {
		t.Fatalf("route page query failed: %d %s", routePages.Code, routePages.Body.String())
	}
	summary := requestJSON(router, http.MethodGet, "/api/analysis/projects/7/impact-summary", nil)
	if summary.Code != http.StatusOK || !bytes.Contains(summary.Body.Bytes(), []byte(`"routeLinks":1`)) {
		t.Fatalf("impact summary failed: %d %s", summary.Code, summary.Body.String())
	}
}
