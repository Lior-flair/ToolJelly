package api

import (
	"testing"
	"time"

	"zero-devops-shell/internal/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestRouteRelinkingUsesNormalizedComponentsAndPreservesManualMappings(t *testing.T) {
	database, err := gorm.Open(sqlite.Open("file:link-test?mode=memory&cache=shared"))
	if err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(&model.AnalysisProject{}, &model.RouteSnapshot{}, &model.ImportedRoute{}, &model.AnalysisScan{}, &model.AnalysisCodeUnit{}, &model.AnalysisLocalRoute{}, &model.AnalysisPageRouteLink{}, &model.PageRouteMapping{}); err != nil {
		t.Fatal(err)
	}
	project := model.AnalysisProject{Name: "test", Key: "link-test", Stack: "vue"}
	database.Create(&project)
	snapshot := model.RouteSnapshot{ProjectID: project.ID, TemplateID: 1, SourceType: "route_response", Scope: "full", ContentSHA: "hash", IsCurrent: true, CreatedAt: time.Now()}
	database.Create(&snapshot)
	automaticRoute := model.ImportedRoute{SnapshotID: snapshot.ID, ExternalID: "users", Path: "/users", ComponentKey: "@/views/users/index.vue", Enabled: true}
	database.Create(&automaticRoute)
	manualRoute := model.ImportedRoute{SnapshotID: snapshot.ID, ExternalID: "audit", Path: "/audit", ComponentKey: "platform/unknown", Enabled: true}
	database.Create(&manualRoute)
	scan := model.AnalysisScan{ProjectID: project.ID, Status: "complete", CreatedAt: time.Now()}
	database.Create(&scan)
	usersPage := model.AnalysisCodeUnit{ScanID: scan.ID, ProjectID: project.ID, Path: "src/views/users/index.vue", Kind: "page", ImportsJSON: "[]"}
	database.Create(&usersPage)
	auditPage := model.AnalysisCodeUnit{ScanID: scan.ID, ProjectID: project.ID, Path: "src/views/audit.vue", Kind: "page", ImportsJSON: "[]"}
	database.Create(&auditPage)
	mapping := model.PageRouteMapping{ProjectID: project.ID, PageKey: auditPage.Path, RouteExternalID: "audit", Source: "manual"}
	database.Create(&mapping)
	if err := relinkProjectRoutes(database, project.ID, scan.ID); err != nil {
		t.Fatal(err)
	}
	var links []model.AnalysisPageRouteLink
	database.Order("route_id").Find(&links)
	if len(links) != 2 || links[0].Source != "component_key" || links[1].Source != "manual" {
		t.Fatalf("unexpected links: %#v", links)
	}
	if err := relinkProjectRoutes(database, project.ID, scan.ID); err != nil {
		t.Fatal(err)
	}
	links = nil
	database.Find(&links)
	if len(links) != 2 {
		t.Fatalf("relink should preserve manual mapping without duplicates: %#v", links)
	}
}

func TestNormalizeComponentKey(t *testing.T) {
	for input, expected := range map[string]string{"@/views/Users/index.vue": "views/users", "src/pages/home.tsx": "pages/home", "\\src\\views\\Audit.vue": "views/audit"} {
		if got := normalizeComponentKey(input); got != expected {
			t.Fatalf("normalize %q: got %q want %q", input, got, expected)
		}
	}
}
