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

	const token = "query-token"
	app := &API{DB: database, sessions: map[string]time.Time{token: time.Now().Add(time.Hour)}}
	router := app.Router()
	apis := requestJSON(router, http.MethodGet, "/api/analysis/apis?projectId=7&path=users", token, nil)
	if apis.Code != http.StatusOK || !bytes.Contains(apis.Body.Bytes(), []byte(`"usageCount":1`)) {
		t.Fatalf("API list failed: %d %s", apis.Code, apis.Body.String())
	}
	detail := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/apis/%d/usages", endpoint.ID), token, nil)
	if detail.Code != http.StatusOK || !bytes.Contains(detail.Body.Bytes(), []byte(`"chain":["src/api/users.ts","src/hooks/useUsers.ts","src/views/users.vue"]`)) || !bytes.Contains(detail.Body.Bytes(), []byte(`"value":"user:list"`)) {
		t.Fatalf("API impact detail failed: %d %s", detail.Code, detail.Body.String())
	}
	pageAPIs := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/pages/%d/apis", page.ID), token, nil)
	if pageAPIs.Code != http.StatusOK || !bytes.Contains(pageAPIs.Body.Bytes(), []byte(`"chain":["src/views/users.vue","src/hooks/useUsers.ts","src/api/users.ts"]`)) {
		t.Fatalf("page API query failed: %d %s", pageAPIs.Code, pageAPIs.Body.String())
	}
	routePages := requestJSON(router, http.MethodGet, fmt.Sprintf("/api/analysis/routes/%d/pages", route.ID), token, nil)
	if routePages.Code != http.StatusOK || !bytes.Contains(routePages.Body.Bytes(), []byte(page.Path)) {
		t.Fatalf("route page query failed: %d %s", routePages.Code, routePages.Body.String())
	}
	summary := requestJSON(router, http.MethodGet, "/api/analysis/projects/7/impact-summary", token, nil)
	if summary.Code != http.StatusOK || !bytes.Contains(summary.Body.Bytes(), []byte(`"routeLinks":1`)) {
		t.Fatalf("impact summary failed: %d %s", summary.Code, summary.Body.String())
	}
}
