package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	analysiscore "zero-devops-shell/internal/analysis"
	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const maxRouteResponseBytes = int64(10 << 20)

type routeFetchInput struct {
	Infer      bool              `json:"infer"`
	Config     json.RawMessage   `json:"config"`
	URL        string            `json:"url"`
	Method     string            `json:"method"`
	Headers    map[string]string `json:"headers"`
	Body       json.RawMessage   `json:"body"`
	TemplateID uint              `json:"templateId"`
	SourceType string            `json:"sourceType"`
	Scope      string            `json:"scope"`
	RoleLabel  string            `json:"roleLabel"`
	Commit     bool              `json:"commit"`
}

func normalizeAllowedHost(raw string) (string, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" || strings.ContainsAny(raw, "/?#@") || strings.Contains(raw, "://") {
		return "", errors.New("host must be a hostname with an optional port")
	}
	parsed, err := url.Parse("https://" + raw)
	if err != nil || parsed.Host == "" || parsed.Path != "" {
		return "", errors.New("invalid host")
	}
	return strings.ToLower(parsed.Host), nil
}

func (a *API) updateAnalysisAllowedHosts(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var input struct {
		Hosts []string `json:"hosts"`
	}
	if c.ShouldBindJSON(&input) != nil || len(input.Hosts) > 30 {
		fail(c, http.StatusBadRequest, "hosts must be an array with at most 30 entries")
		return
	}
	unique := map[string]bool{}
	for _, raw := range input.Hosts {
		host, err := normalizeAllowedHost(raw)
		if err != nil {
			fail(c, http.StatusBadRequest, fmt.Sprintf("invalid allowed host %q", raw))
			return
		}
		unique[host] = true
	}
	hosts := make([]string, 0, len(unique))
	for host := range unique {
		hosts = append(hosts, host)
	}
	sort.Strings(hosts)
	encoded, _ := json.Marshal(hosts)
	result := a.DB.Model(&model.AnalysisProject{}).Where("id = ?", projectID).Update("allowed_hosts_json", string(encoded))
	if result.Error != nil || result.RowsAffected == 0 {
		fail(c, http.StatusNotFound, "project not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"hosts": hosts})
}

func projectAllowedHosts(project model.AnalysisProject) map[string]bool {
	var hosts []string
	_ = json.Unmarshal([]byte(project.AllowedHostsJSON), &hosts)
	allowed := make(map[string]bool, len(hosts))
	for _, host := range hosts {
		allowed[strings.ToLower(host)] = true
	}
	return allowed
}

func validateRouteFetchURL(raw string, allowed map[string]bool) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil {
		return nil, errors.New("valid absolute URL is required")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("only http and https URLs are allowed")
	}
	if !allowed[strings.ToLower(parsed.Host)] {
		return nil, errors.New("target host is not in this project's allowlist")
	}
	return parsed, nil
}

func (a *API) fetchRouteImport(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var input routeFetchInput
	if c.ShouldBindJSON(&input) != nil {
		fail(c, http.StatusBadRequest, "valid fetch configuration is required")
		return
	}
	var project model.AnalysisProject
	if a.DB.First(&project, projectID).Error != nil {
		fail(c, http.StatusNotFound, "project not found")
		return
	}
	allowed := projectAllowedHosts(project)
	target, err := validateRouteFetchURL(input.URL, allowed)
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "" {
		method = http.MethodGet
	}
	if method != http.MethodGet && method != http.MethodPost {
		fail(c, http.StatusBadRequest, "only GET and POST are supported")
		return
	}
	var body io.Reader
	if method == http.MethodPost && len(input.Body) > 0 && string(input.Body) != "null" {
		body = bytes.NewReader(input.Body)
	}
	request, err := http.NewRequestWithContext(c.Request.Context(), method, target.String(), body)
	if err != nil {
		fail(c, http.StatusBadRequest, "could not create request")
		return
	}
	for name, value := range input.Headers {
		canonical := http.CanonicalHeaderKey(strings.TrimSpace(name))
		if canonical == "" || canonical == "Host" || canonical == "Content-Length" || canonical == "Connection" || strings.HasPrefix(canonical, "Proxy-") {
			fail(c, http.StatusBadRequest, "one or more headers are not allowed")
			return
		}
		if strings.ContainsAny(value, "\r\n") {
			fail(c, http.StatusBadRequest, "invalid header value")
			return
		}
		request.Header.Set(canonical, value)
	}
	if method == http.MethodPost && request.Header.Get("Content-Type") == "" {
		request.Header.Set("Content-Type", "application/json")
	}
	redirects := 0
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		redirects++
		if redirects > 3 {
			return errors.New("too many redirects")
		}
		_, redirectErr := validateRouteFetchURL(next.URL.String(), allowed)
		return redirectErr
	}}
	response, err := client.Do(request)
	if err != nil {
		fail(c, http.StatusBadGateway, "route request failed or timed out")
		return
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		fail(c, http.StatusBadGateway, fmt.Sprintf("route service returned HTTP %d", response.StatusCode))
		return
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, maxRouteResponseBytes+1))
	if err != nil {
		fail(c, http.StatusBadGateway, "could not read route response")
		return
	}
	if int64(len(payload)) > maxRouteResponseBytes {
		fail(c, http.StatusBadGateway, "route response exceeds 10 MB")
		return
	}
	if input.Infer && !input.Commit {
		previewInferredTemplate(c, payload)
		return
	}
	parseInput := routeParseInput{Config: input.Config, TemplateID: input.TemplateID, Payload: payload, SourceType: input.SourceType, Scope: input.Scope, RoleLabel: input.RoleLabel}
	var parsed analysiscore.Result
	var templateID uint
	if input.TemplateID > 0 || (!input.Commit && len(input.Config) > 0) {
		parsed, templateID, err = a.parseRouteInput(parseInput)
	} else {
		parsed, templateID, err = a.matchProjectTemplate(projectID, payload)
	}
	if err != nil {
		fail(c, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if !input.Commit {
		c.JSON(http.StatusOK, gin.H{"routes": parsed.Routes, "globalPermissions": parsed.GlobalPermissions, "roles": parsed.Roles, "warnings": parsed.Warnings, "matchedTemplateId": templateID})
		return
	}
	snapshot, err := a.persistFetchedSnapshot(projectID, templateID, input, parsed)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not save standardized route snapshot")
		return
	}
	_ = a.relinkLatestProject(projectID)
	c.JSON(http.StatusCreated, snapshot)
}

func (a *API) persistFetchedSnapshot(projectID, templateID uint, input routeFetchInput, result analysiscore.Result) (model.RouteSnapshot, error) {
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
	err := a.DB.Transaction(func(tx *gorm.DB) error {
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
	return snapshot, err
}
