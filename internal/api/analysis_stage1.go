package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	analysiscore "zero-devops-shell/internal/analysis"
	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (a *API) setDefaultAnalysisTemplate(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var input struct {
		TemplateID uint `json:"templateId"`
	}
	if c.ShouldBindJSON(&input) != nil || input.TemplateID == 0 {
		fail(c, http.StatusBadRequest, "templateId is required")
		return
	}
	var count int64
	a.DB.Model(&model.RouteParseTemplate{}).Where("id = ? AND (project_id IS NULL OR project_id = ?)", input.TemplateID, projectID).Count(&count)
	if count == 0 {
		fail(c, http.StatusNotFound, "template is not available to this project")
		return
	}
	if result := a.DB.Model(&model.AnalysisProject{}).Where("id = ?", projectID).Update("default_template_id", input.TemplateID); result.Error != nil || result.RowsAffected == 0 {
		fail(c, http.StatusNotFound, "project not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

func (a *API) copyAnalysisTemplate(c *gin.Context) {
	templateID, ok := uintParam(c, "templateId")
	if !ok {
		return
	}
	var source model.RouteParseTemplate
	if a.DB.First(&source, templateID).Error != nil {
		fail(c, http.StatusNotFound, "template not found")
		return
	}
	var input struct {
		ProjectID *uint  `json:"projectId"`
		Name      string `json:"name"`
	}
	_ = c.ShouldBindJSON(&input)
	copy := model.RouteParseTemplate{ProjectID: input.ProjectID, Name: strings.TrimSpace(input.Name), Scene: source.Scene, ConfigJSON: source.ConfigJSON, Version: 1}
	if copy.Name == "" {
		copy.Name = source.Name + " - 副本"
	}
	if err := a.DB.Create(&copy).Error; err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusCreated, copy)
}

type templateBundle struct {
	Format string          `json:"format"`
	Name   string          `json:"name"`
	Scene  string          `json:"scene"`
	Config json.RawMessage `json:"config"`
}

func (a *API) exportAnalysisTemplate(c *gin.Context) {
	templateID, ok := uintParam(c, "templateId")
	if !ok {
		return
	}
	var template model.RouteParseTemplate
	if a.DB.First(&template, templateID).Error != nil {
		fail(c, http.StatusNotFound, "template not found")
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="route-template-%d.json"`, template.ID))
	c.JSON(http.StatusOK, templateBundle{Format: "zero-devops-route-template/v1", Name: template.Name, Scene: template.Scene, Config: json.RawMessage(template.ConfigJSON)})
}

func (a *API) importAnalysisTemplate(c *gin.Context) {
	var bundle templateBundle
	if c.ShouldBindJSON(&bundle) != nil || bundle.Format != "zero-devops-route-template/v1" {
		fail(c, http.StatusBadRequest, "unsupported template file")
		return
	}
	var projectID *uint
	if raw := c.Query("projectId"); raw != "" {
		value, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || value == 0 {
			fail(c, http.StatusBadRequest, "invalid projectId")
			return
		}
		converted := uint(value)
		projectID = &converted
	}
	input := templateInput{ProjectID: projectID, Name: bundle.Name, Scene: bundle.Scene, Config: bundle.Config}
	configJSON, err := validateTemplateInput(input)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	template := model.RouteParseTemplate{ProjectID: projectID, Name: strings.TrimSpace(bundle.Name), Scene: bundle.Scene, ConfigJSON: configJSON, Version: 1}
	if template.Name == "" {
		template.Name = "导入模板"
	}
	if template.Scene == "" {
		template.Scene = "route_response"
	}
	if err := a.DB.Create(&template).Error; err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusCreated, template)
}

func (a *API) orderedProjectTemplates(projectID uint) ([]model.RouteParseTemplate, error) {
	var project model.AnalysisProject
	if err := a.DB.First(&project, projectID).Error; err != nil {
		return nil, err
	}
	var templates []model.RouteParseTemplate
	if err := a.DB.Where("project_id = ? OR project_id IS NULL", projectID).Order("project_id IS NULL, updated_at desc").Find(&templates).Error; err != nil {
		return nil, err
	}
	if project.DefaultTemplateID != nil {
		for index := range templates {
			if templates[index].ID == *project.DefaultTemplateID {
				templates[0], templates[index] = templates[index], templates[0]
				break
			}
		}
	}
	return templates, nil
}

func decodeRoutePayload(raw json.RawMessage) (any, error) {
	var payload any
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	err := decoder.Decode(&payload)
	return payload, err
}

func (a *API) matchProjectTemplate(projectID uint, raw json.RawMessage) (analysiscore.Result, uint, error) {
	payload, err := decodeRoutePayload(raw)
	if err != nil {
		return analysiscore.Result{}, 0, err
	}
	templates, err := a.orderedProjectTemplates(projectID)
	if err != nil {
		return analysiscore.Result{}, 0, err
	}
	errorsFound := make([]string, 0, len(templates))
	for _, template := range templates {
		config, configErr := analysiscore.DecodeConfig(template.ConfigJSON)
		if configErr != nil {
			continue
		}
		result, parseErr := analysiscore.Parse(config, payload)
		if parseErr == nil {
			return result, template.ID, nil
		}
		errorsFound = append(errorsFound, template.Name+": "+parseErr.Error())
	}
	if len(templates) == 0 {
		return analysiscore.Result{}, 0, fmt.Errorf("未找到可用模板，请新增模板后继续")
	}
	return analysiscore.Result{}, 0, fmt.Errorf("没有模板匹配当前 JSON，请新增模板后继续（%s）", strings.Join(errorsFound, "; "))
}

type snapshotDiff struct {
	BaseSnapshotID     uint     `json:"baseSnapshotId"`
	SnapshotID         uint     `json:"snapshotId"`
	AddedRoutes        []string `json:"addedRoutes"`
	RemovedRoutes      []string `json:"removedRoutes"`
	ChangedRoutes      []string `json:"changedRoutes"`
	AddedPermissions   []string `json:"addedPermissions"`
	RemovedPermissions []string `json:"removedPermissions"`
}

func (a *API) activateRouteSnapshot(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	snapshotID, ok := uintParam(c, "snapshotId")
	if !ok {
		return
	}
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.RouteSnapshot{}).Where("id = ? AND project_id = ?", snapshotID, projectID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return gorm.ErrRecordNotFound
		}
		if err := tx.Model(&model.RouteSnapshot{}).Where("project_id = ?", projectID).Update("is_current", false).Error; err != nil {
			return err
		}
		return tx.Model(&model.RouteSnapshot{}).Where("id = ?", snapshotID).Update("is_current", true).Error
	})
	if err != nil {
		fail(c, http.StatusNotFound, "snapshot not found")
		return
	}
	_ = a.relinkLatestProject(projectID)
	c.JSON(http.StatusOK, gin.H{"activated": true})
}

func routeIdentity(route model.ImportedRoute) string {
	if route.ExternalID != "" {
		return route.ExternalID
	}
	return route.Path
}

func (a *API) diffRouteSnapshot(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	snapshotID, ok := uintParam(c, "snapshotId")
	if !ok {
		return
	}
	baseID, _ := strconv.ParseUint(c.Query("baseSnapshotId"), 10, 64)
	if baseID == 0 {
		var current model.RouteSnapshot
		if a.DB.Where("project_id = ? AND is_current = ? AND id <> ?", projectID, true, snapshotID).First(&current).Error == nil {
			baseID = uint64(current.ID)
		}
	}
	if baseID == 0 {
		c.JSON(http.StatusOK, snapshotDiff{SnapshotID: snapshotID})
		return
	}
	loadRoutes := func(id uint) ([]model.ImportedRoute, []model.RoutePermission) {
		var routes []model.ImportedRoute
		var permissions []model.RoutePermission
		a.DB.Where("snapshot_id = ?", id).Find(&routes)
		a.DB.Where("snapshot_id = ?", id).Find(&permissions)
		return routes, permissions
	}
	baseRoutes, basePermissions := loadRoutes(uint(baseID))
	routes, permissions := loadRoutes(snapshotID)
	diff := snapshotDiff{BaseSnapshotID: uint(baseID), SnapshotID: snapshotID}
	baseMap := map[string]model.ImportedRoute{}
	currentMap := map[string]model.ImportedRoute{}
	for _, route := range baseRoutes {
		baseMap[routeIdentity(route)] = route
	}
	for _, route := range routes {
		currentMap[routeIdentity(route)] = route
	}
	for key, route := range currentMap {
		base, exists := baseMap[key]
		if !exists {
			diff.AddedRoutes = append(diff.AddedRoutes, route.Path)
		} else if base.Path != route.Path || base.ComponentKey != route.ComponentKey || base.Enabled != route.Enabled || base.Name != route.Name {
			diff.ChangedRoutes = append(diff.ChangedRoutes, route.Path)
		}
	}
	for key, route := range baseMap {
		if _, exists := currentMap[key]; !exists {
			diff.RemovedRoutes = append(diff.RemovedRoutes, route.Path)
		}
	}
	basePerms := map[string]bool{}
	currentPerms := map[string]bool{}
	for _, item := range basePermissions {
		basePerms[item.Code] = true
	}
	for _, item := range permissions {
		currentPerms[item.Code] = true
	}
	for code := range currentPerms {
		if !basePerms[code] {
			diff.AddedPermissions = append(diff.AddedPermissions, code)
		}
	}
	for code := range basePerms {
		if !currentPerms[code] {
			diff.RemovedPermissions = append(diff.RemovedPermissions, code)
		}
	}
	c.JSON(http.StatusOK, diff)
}

func (a *API) deleteRouteSnapshot(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	snapshotID, ok := uintParam(c, "snapshotId")
	if !ok {
		return
	}
	var snapshot model.RouteSnapshot
	if a.DB.Where("id = ? AND project_id = ?", snapshotID, projectID).First(&snapshot).Error != nil {
		fail(c, http.StatusNotFound, "snapshot not found")
		return
	}
	if snapshot.IsCurrent {
		fail(c, http.StatusConflict, "current snapshot cannot be deleted")
		return
	}
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("snapshot_id = ?", snapshotID).Delete(&model.RoutePermission{}).Error; err != nil {
			return err
		}
		if err := tx.Where("snapshot_id = ?", snapshotID).Delete(&model.ImportedRoute{}).Error; err != nil {
			return err
		}
		return tx.Delete(&snapshot).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}
