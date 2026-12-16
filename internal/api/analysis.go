package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	analysiscore "zero-devops-shell/internal/analysis"
	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var analysisKeyRE = regexp.MustCompile(`^[a-z][a-z0-9-]{1,63}$`)

type analysisProjectInput struct {
	projectSettings
	Name  string `json:"name"`
	Key   string `json:"key"`
	Stack string `json:"stack"`
}

func (a *API) listAnalysisProjects(c *gin.Context) {
	var projects []model.AnalysisProject
	if err := a.DB.Order("updated_at desc").Find(&projects).Error; err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	for i, p := range projects {
		_, projects[i].Valid = projectDir(p.Root, p.Frontend)
	}
	c.JSON(http.StatusOK, projects)
}

func (a *API) createAnalysisProject(c *gin.Context) {
	var input analysisProjectInput
	if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Name) == "" || !analysisKeyRE.MatchString(input.Key) {
		fail(c, http.StatusBadRequest, "name and a 2-64 character lowercase project key are required")
		return
	}
	if !a.validateSettings(c, input, "") {
		return
	}
	if input.Stack == "" && input.Kind == "" {
		input.Stack = "vue"
	}
	project := model.AnalysisProject{Profiles: input.Profiles, Root: input.Root, Frontend: input.Frontend, Kind: input.Kind, Description: input.Description, Name: strings.TrimSpace(input.Name), Key: input.Key, Stack: input.Stack, ScanConfigJSON: "{}", AllowedHostsJSON: "[]"}
	if err := a.DB.Create(&project).Error; err != nil {
		fail(c, http.StatusConflict, "project key already exists")
		return
	}
	c.JSON(http.StatusCreated, project)
}

func (a *API) updateAnalysisProject(c *gin.Context) {
	id, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var input analysisProjectInput
	if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Name) == "" || !analysisKeyRE.MatchString(input.Key) {
		fail(c, http.StatusBadRequest, "invalid project")
		return
	}
	changes := map[string]any{"name": strings.TrimSpace(input.Name), "key": input.Key, "stack": input.Stack}
	if input.Kind != "" || input.Root != "" {
		var old model.AnalysisProject
		if a.DB.First(&old, id).Error != nil {
			fail(c, 404, "project not found")
			return
		}
		if !a.validateSettings(c, input, old.Root) {
			return
		}
		if input.Profiles != nil {
			raw, _ := json.Marshal(input.Profiles)
			changes["profiles"] = string(raw)
		}
		changes["kind"] = input.Kind
		changes["root"] = input.Root
		changes["frontend"] = input.Frontend
		changes["description"] = input.Description
	}
	result := a.DB.Model(&model.AnalysisProject{}).Where("id = ?", id).Updates(changes)
	if result.Error != nil {
		fail(c, http.StatusConflict, result.Error.Error())
		return
	}
	if result.RowsAffected == 0 {
		fail(c, http.StatusNotFound, "project not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

func (a *API) deleteAnalysisProject(c *gin.Context) {
	id, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		var snapshotIDs []uint
		if err := tx.Model(&model.RouteSnapshot{}).Where("project_id = ?", id).Pluck("id", &snapshotIDs).Error; err != nil {
			return err
		}
		if len(snapshotIDs) > 0 {
			if err := tx.Where("snapshot_id IN ?", snapshotIDs).Delete(&model.RoutePermission{}).Error; err != nil {
				return err
			}
			if err := tx.Where("snapshot_id IN ?", snapshotIDs).Delete(&model.ImportedRoute{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("project_id = ?", id).Delete(&model.RouteSnapshot{}).Error; err != nil {
			return err
		}
		if err := tx.Where("project_id = ?", id).Delete(&model.RouteParseTemplate{}).Error; err != nil {
			return err
		}
		for _, record := range []any{&model.SiteBinding{}, &model.PageRouteMapping{}, &model.AnalysisPageRouteLink{}, &model.AnalysisDependency{}, &model.AnalysisCondition{}, &model.AnalysisLocalRoute{}, &model.AnalysisUsage{}, &model.AnalysisEndpoint{}, &model.AnalysisCodeUnit{}, &model.AnalysisScan{}} {
			if tx.Migrator().HasTable(record) {
				if err := tx.Where("project_id = ?", id).Delete(record).Error; err != nil {
					return err
				}
			}
		}
		if tx.Migrator().HasTable(&model.Workspace{}) {
			if err := tx.Model(&model.Workspace{}).Where("project_id = ?", id).Update("project_id", 0).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&model.AnalysisProject{}, id).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

type templateInput struct {
	ProjectID *uint           `json:"projectId"`
	Name      string          `json:"name"`
	Scene     string          `json:"scene"`
	Config    json.RawMessage `json:"config"`
}

func (a *API) listAnalysisTemplates(c *gin.Context) {
	query := a.DB.Order("updated_at desc")
	if projectID := c.Query("projectId"); projectID != "" {
		query = query.Where("project_id IS NULL OR project_id = ?", projectID)
	}
	var templates []model.RouteParseTemplate
	if err := query.Find(&templates).Error; err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, templates)
}

func validateTemplateInput(input templateInput) (string, error) {
	config, err := analysiscore.DecodeConfig(string(input.Config))
	if err != nil {
		return "", err
	}
	if len(config.Fields["path"]) == 0 || len(config.Fields["children"]) == 0 {
		return "", fmt.Errorf("template fields.path and fields.children are required")
	}
	canonical, err := json.Marshal(config)
	return string(canonical), err
}

func (a *API) createAnalysisTemplate(c *gin.Context) {
	var input templateInput
	if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Name) == "" {
		fail(c, http.StatusBadRequest, "template name and config are required")
		return
	}
	configJSON, err := validateTemplateInput(input)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	template := model.RouteParseTemplate{ProjectID: input.ProjectID, Name: strings.TrimSpace(input.Name), Scene: input.Scene, ConfigJSON: configJSON, Version: 1}
	if template.Scene == "" {
		template.Scene = "route_response"
	}
	if err := a.DB.Create(&template).Error; err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusCreated, template)
}

func (a *API) updateAnalysisTemplate(c *gin.Context) {
	id, ok := uintParam(c, "templateId")
	if !ok {
		return
	}
	var input templateInput
	if c.ShouldBindJSON(&input) != nil || strings.TrimSpace(input.Name) == "" {
		fail(c, http.StatusBadRequest, "invalid template")
		return
	}
	configJSON, err := validateTemplateInput(input)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	result := a.DB.Model(&model.RouteParseTemplate{}).Where("id = ?", id).Updates(map[string]any{"project_id": input.ProjectID, "name": strings.TrimSpace(input.Name), "scene": input.Scene, "config_json": configJSON, "version": gorm.Expr("version + 1")})
	if result.Error != nil {
		fail(c, http.StatusBadRequest, result.Error.Error())
		return
	}
	if result.RowsAffected == 0 {
		fail(c, http.StatusNotFound, "template not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

func (a *API) deleteAnalysisTemplate(c *gin.Context) {
	id, ok := uintParam(c, "templateId")
	if !ok {
		return
	}
	var count int64
	a.DB.Model(&model.RouteSnapshot{}).Where("template_id = ?", id).Count(&count)
	if count > 0 {
		fail(c, http.StatusConflict, "template is used by route snapshots")
		return
	}
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.AnalysisProject{}).Where("default_template_id = ?", id).Update("default_template_id", nil).Error; err != nil {
			return err
		}
		return tx.Delete(&model.RouteParseTemplate{}, id).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

type routeParseInput struct {
	Infer      bool            `json:"infer"`
	TemplateID uint            `json:"templateId"`
	Config     json.RawMessage `json:"config"`
	Payload    json.RawMessage `json:"payload"`
	SourceType string          `json:"sourceType"`
	Scope      string          `json:"scope"`
	RoleLabel  string          `json:"roleLabel"`
}

func (a *API) parseRouteInput(input routeParseInput) (analysiscore.Result, uint, error) {
	var configJSON string
	templateID := input.TemplateID
	if templateID > 0 {
		var template model.RouteParseTemplate
		if err := a.DB.First(&template, templateID).Error; err != nil {
			return analysiscore.Result{}, 0, err
		}
		configJSON = template.ConfigJSON
	} else {
		configJSON = string(input.Config)
	}
	config, err := analysiscore.DecodeConfig(configJSON)
	if err != nil {
		return analysiscore.Result{}, 0, err
	}
	var payload any
	decoder := json.NewDecoder(strings.NewReader(string(input.Payload)))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return analysiscore.Result{}, 0, err
	}
	result, err := analysiscore.Parse(config, payload)
	return result, templateID, err
}

func previewInferredTemplate(c *gin.Context, raw json.RawMessage) {
	var payload any
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if !json.Valid(raw) || decoder.Decode(&payload) != nil {
		fail(c, 400, "响应不是有效 JSON")
		return
	}
	config, err := analysiscore.InferTemplate(payload)
	if err != nil {
		fail(c, 422, err.Error())
		return
	}
	result, err := analysiscore.Parse(config, payload)
	if err != nil {
		fail(c, 422, err.Error())
		return
	}
	c.JSON(200, gin.H{"suggestion": config, "routes": result.Routes, "globalPermissions": result.GlobalPermissions, "roles": result.Roles, "warnings": result.Warnings})
}

func (a *API) previewRouteImport(c *gin.Context) {
	var input routeParseInput
	if c.ShouldBindJSON(&input) != nil {
		fail(c, http.StatusBadRequest, "valid JSON payload is required")
		return
	}
	var result analysiscore.Result
	var templateID uint
	var err error
	if input.Infer {
		previewInferredTemplate(c, input.Payload)
		return
	}
	if input.TemplateID == 0 && len(input.Config) == 0 && c.Param("projectId") != "" {
		projectID, paramOK := uintParam(c, "projectId")
		if !paramOK {
			return
		}
		result, templateID, err = a.matchProjectTemplate(projectID, input.Payload)
	} else {
		result, templateID, err = a.parseRouteInput(input)
	}
	if err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"routes": result.Routes, "globalPermissions": result.GlobalPermissions, "roles": result.Roles, "warnings": result.Warnings, "matchedTemplateId": templateID})
}

func (a *API) commitRouteImport(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var input routeParseInput
	if c.ShouldBindJSON(&input) != nil || input.TemplateID == 0 {
		fail(c, http.StatusBadRequest, "saved template and JSON payload are required")
		return
	}
	result, templateID, err := a.parseRouteInput(input)
	if err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	canonical, _ := json.Marshal(result)
	digest := sha256.Sum256(canonical)
	rolesJSON, _ := json.Marshal(result.Roles)
	if input.SourceType == "" {
		input.SourceType = "route_response"
	}
	if input.Scope != "full" {
		input.Scope = "role_scoped"
	}
	snapshot := model.RouteSnapshot{ProjectID: projectID, TemplateID: templateID, SourceType: input.SourceType, Scope: input.Scope, RoleLabel: input.RoleLabel, RolesJSON: string(rolesJSON), ContentSHA: hex.EncodeToString(digest[:]), RouteCount: len(result.Routes), IsCurrent: true, CreatedAt: time.Now()}
	err = a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.RouteSnapshot{}).Where("project_id = ?", projectID).Update("is_current", false).Error; err != nil {
			return err
		}
		if err := tx.Create(&snapshot).Error; err != nil {
			return err
		}
		permissionCount := 0
		for _, parsed := range result.Routes {
			route := model.ImportedRoute{SnapshotID: snapshot.ID, ExternalID: parsed.ExternalID, ParentExternalID: parsed.ParentExternalID, Name: parsed.Name, Path: parsed.Path, ComponentKey: parsed.ComponentKey, Enabled: parsed.Enabled, Redirect: parsed.Redirect, ObservedRolesJSON: string(rolesJSON)}
			if err := tx.Create(&route).Error; err != nil {
				return err
			}
			for _, code := range parsed.Permissions {
				routeID := route.ID
				if err := tx.Create(&model.RoutePermission{SnapshotID: snapshot.ID, RouteID: &routeID, Code: code, ObservedRolesJSON: string(rolesJSON)}).Error; err != nil {
					return err
				}
				permissionCount++
			}
		}
		for _, code := range result.GlobalPermissions {
			if err := tx.Create(&model.RoutePermission{SnapshotID: snapshot.ID, Code: code, ObservedRolesJSON: string(rolesJSON)}).Error; err != nil {
				return err
			}
			permissionCount++
		}
		snapshot.PermissionCount = permissionCount
		return tx.Model(&snapshot).Update("permission_count", permissionCount).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	_ = a.relinkLatestProject(projectID)
	c.JSON(http.StatusCreated, snapshot)
}

func (a *API) listRouteSnapshots(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var snapshots []model.RouteSnapshot
	if err := a.DB.Where("project_id = ?", projectID).Order("created_at desc").Find(&snapshots).Error; err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, snapshots)
}

func (a *API) listImportedRoutes(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var snapshot model.RouteSnapshot
	if err := a.DB.Where("project_id = ? AND is_current = ?", projectID, true).First(&snapshot).Error; err != nil {
		c.JSON(http.StatusOK, []model.ImportedRoute{})
		return
	}
	var routes []model.ImportedRoute
	if err := a.DB.Where("snapshot_id = ?", snapshot.ID).Order("id").Find(&routes).Error; err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, routes)
}
