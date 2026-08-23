package api

import (
	"net/http"
	pathpkg "path"
	"sort"
	"strings"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func normalizeComponentKey(value string) string {
	value = strings.TrimSpace(strings.ReplaceAll(value, "\\", "/"))
	value = strings.TrimPrefix(value, "@/")
	value = strings.TrimPrefix(value, "~/")
	value = strings.TrimPrefix(value, "/")
	value = strings.TrimPrefix(value, "src/")
	value = strings.TrimSuffix(value, ".vue")
	value = strings.TrimSuffix(value, ".tsx")
	value = strings.TrimSuffix(value, ".ts")
	value = strings.TrimSuffix(value, ".jsx")
	value = strings.TrimSuffix(value, ".js")
	value = strings.TrimSuffix(value, "/index")
	value = pathpkg.Clean(value)
	if value == "." {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(value, "./"))
}

func resolvedLocalComponent(route model.AnalysisLocalRoute) string {
	component := strings.TrimSpace(route.ComponentKey)
	if strings.HasPrefix(component, ".") {
		component = pathpkg.Join(pathpkg.Dir(route.File), component)
	}
	return normalizeComponentKey(component)
}

func relinkProjectRoutes(tx *gorm.DB, projectID, scanID uint) error {
	if err := tx.Where("project_id = ?", projectID).Delete(&model.AnalysisPageRouteLink{}).Error; err != nil {
		return err
	}
	var units []model.AnalysisCodeUnit
	if err := tx.Where("project_id = ? AND scan_id = ? AND kind = ?", projectID, scanID, "page").Find(&units).Error; err != nil {
		return err
	}
	pageByKey := map[string]model.AnalysisCodeUnit{}
	for _, unit := range units {
		pageByKey[normalizeComponentKey(unit.Path)] = unit
	}
	var snapshot model.RouteSnapshot
	if tx.Where("project_id = ? AND is_current = ?", projectID, true).First(&snapshot).Error != nil {
		return nil
	}
	var routes []model.ImportedRoute
	if err := tx.Where("snapshot_id = ?", snapshot.ID).Find(&routes).Error; err != nil {
		return err
	}
	var locals []model.AnalysisLocalRoute
	_ = tx.Where("project_id = ? AND scan_id = ?", projectID, scanID).Find(&locals).Error
	localByPath := map[string]string{}
	for _, route := range locals {
		if key := resolvedLocalComponent(route); key != "" {
			localByPath[route.Path] = key
		}
	}
	linked := map[uint]bool{}
	for _, route := range routes {
		key := normalizeComponentKey(route.ComponentKey)
		source := "component_key"
		confidence := .98
		unit, found := pageByKey[key]
		if !found {
			if localKey := localByPath[route.Path]; localKey != "" {
				unit, found = pageByKey[localKey]
				source = "route_path"
				confidence = .9
			}
		}
		if found {
			link := model.AnalysisPageRouteLink{ProjectID: projectID, ScanID: scanID, RouteID: route.ID, UnitID: unit.ID, Source: source, Confidence: confidence}
			if err := tx.Create(&link).Error; err != nil {
				return err
			}
			linked[route.ID] = true
		}
	}
	var mappings []model.PageRouteMapping
	_ = tx.Where("project_id = ?", projectID).Find(&mappings).Error
	for _, mapping := range mappings {
		unit, exists := pageByKey[normalizeComponentKey(mapping.PageKey)]
		if !exists {
			continue
		}
		for _, route := range routes {
			if linked[route.ID] || (mapping.RouteExternalID != "" && mapping.RouteExternalID != route.ExternalID) || (mapping.RoutePath != "" && mapping.RoutePath != route.Path) {
				continue
			}
			link := model.AnalysisPageRouteLink{ProjectID: projectID, ScanID: scanID, RouteID: route.ID, UnitID: unit.ID, Source: "manual", Confidence: 1}
			if err := tx.Create(&link).Error; err != nil {
				return err
			}
			linked[route.ID] = true
		}
	}
	return nil
}

func (a *API) relinkLatestProject(projectID uint) error {
	var scan model.AnalysisScan
	if a.DB.Where("project_id = ? AND status = ?", projectID, "complete").Order("created_at desc").First(&scan).Error != nil {
		return nil
	}
	return a.DB.Transaction(func(tx *gorm.DB) error { return relinkProjectRoutes(tx, projectID, scan.ID) })
}

func (a *API) listUnresolvedMappings(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var scan model.AnalysisScan
	if a.DB.Where("project_id = ? AND status = ?", projectID, "complete").Order("created_at desc").First(&scan).Error != nil {
		c.JSON(http.StatusOK, gin.H{"routes": []any{}, "pages": []any{}})
		return
	}
	var linkedRouteIDs, linkedUnitIDs []uint
	a.DB.Model(&model.AnalysisPageRouteLink{}).Where("project_id = ? AND scan_id = ?", projectID, scan.ID).Pluck("route_id", &linkedRouteIDs)
	a.DB.Model(&model.AnalysisPageRouteLink{}).Where("project_id = ? AND scan_id = ?", projectID, scan.ID).Pluck("unit_id", &linkedUnitIDs)
	var snapshot model.RouteSnapshot
	var routes []model.ImportedRoute
	if a.DB.Where("project_id = ? AND is_current = ?", projectID, true).First(&snapshot).Error == nil {
		query := a.DB.Where("snapshot_id = ?", snapshot.ID)
		if len(linkedRouteIDs) > 0 {
			query = query.Where("id NOT IN ?", linkedRouteIDs)
		}
		query.Find(&routes)
	}
	var pages []model.AnalysisCodeUnit
	query := a.DB.Where("project_id = ? AND scan_id = ? AND kind = ?", projectID, scan.ID, "page")
	if len(linkedUnitIDs) > 0 {
		query = query.Where("id NOT IN ?", linkedUnitIDs)
	}
	query.Find(&pages)
	c.JSON(http.StatusOK, gin.H{"routes": routes, "pages": pages})
}

func (a *API) createPageRouteMapping(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var input struct{ PageKey, RouteExternalID, RoutePath string }
	if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.PageKey) == "" || (input.RouteExternalID == "" && input.RoutePath == "") {
		fail(c, http.StatusBadRequest, "pageKey and route identity are required")
		return
	}
	mapping := model.PageRouteMapping{ProjectID: projectID, PageKey: input.PageKey, RouteExternalID: input.RouteExternalID, RoutePath: input.RoutePath, Source: "manual"}
	if err := a.DB.Create(&mapping).Error; err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	_ = a.relinkLatestProject(projectID)
	c.JSON(http.StatusCreated, mapping)
}

func (a *API) deletePageRouteMapping(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	mappingID, ok := uintParam(c, "mappingId")
	if !ok {
		return
	}
	result := a.DB.Where("id = ? AND project_id = ?", mappingID, projectID).Delete(&model.PageRouteMapping{})
	if result.Error != nil || result.RowsAffected == 0 {
		fail(c, http.StatusNotFound, "mapping not found")
		return
	}
	_ = a.relinkLatestProject(projectID)
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

type unionRoute struct {
	Path, Name, ComponentKey string
	Enabled                  bool
	Roles                    []string
}

func (a *API) listUnionRoutes(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var snapshots []model.RouteSnapshot
	a.DB.Where("project_id = ?", projectID).Order("created_at desc").Find(&snapshots)
	latest := map[string]model.RouteSnapshot{}
	for _, snapshot := range snapshots {
		key := snapshot.RoleLabel
		if key == "" {
			key = snapshot.Scope
		}
		if _, exists := latest[key]; !exists {
			latest[key] = snapshot
		}
	}
	union := map[string]*unionRoute{}
	for role, snapshot := range latest {
		var routes []model.ImportedRoute
		a.DB.Where("snapshot_id = ?", snapshot.ID).Find(&routes)
		for _, route := range routes {
			key := route.Path + "\x00" + route.ComponentKey
			item := union[key]
			if item == nil {
				item = &unionRoute{Path: route.Path, Name: route.Name, ComponentKey: route.ComponentKey, Enabled: route.Enabled}
				union[key] = item
			}
			item.Roles = append(item.Roles, role)
		}
	}
	result := make([]unionRoute, 0, len(union))
	for _, item := range union {
		sort.Strings(item.Roles)
		result = append(result, *item)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	c.JSON(http.StatusOK, result)
}
