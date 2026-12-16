package api

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

//go:embed scanner/scanner.mjs
var sourceScannerFiles embed.FS

const maxAnalysisUploadBytes = int64(500 << 20)

type scannerOutput struct {
	MenuHints json.RawMessage `json:"menuHints"`
	Lookup    json.RawMessage `json:"lookup"`
	Units     []struct {
		Path, Kind string
		Imports    []string
	} `json:"units"`
	Usages []struct {
		File, Method, Path, Raw, Status, Evidence string
		Line                                      int
		Dynamic                                   bool
	} `json:"usages"`
	Routes []struct {
		File, Path, Component, Name, Status string
		Line                                int
	} `json:"routes"`
	Permissions []struct {
		File, Code, Status, Kind string
		Line                     int
	} `json:"permissions"`
	Dependencies []struct{ From, To, Status, Evidence string } `json:"dependencies"`
	Warnings     []string                                      `json:"warnings"`
}

func randomUploadID() (string, error) {
	buffer := make([]byte, 20)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer), nil
}

func (a *API) startAnalysisScanUpload(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var count int64
	a.DB.Model(&model.AnalysisProject{}).Where("id = ?", projectID).Count(&count)
	if count == 0 {
		fail(c, http.StatusNotFound, "project not found")
		return
	}
	id, err := randomUploadID()
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create scan upload")
		return
	}
	directory, err := os.MkdirTemp("", "zero-devops-analysis-"+id+"-")
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not create scan workspace")
		return
	}
	session := &uploadSession{ID: id, ServerID: projectID, Directory: directory, CreatedAt: time.Now()}
	a.analysisUploadMu.Lock()
	for oldID, old := range a.analysisUploads {
		if time.Since(old.CreatedAt) > time.Hour {
			cleanupUploadDirectory(old.Directory)
			delete(a.analysisUploads, oldID)
		}
	}
	a.analysisUploads[id] = session
	a.analysisUploadMu.Unlock()
	c.JSON(http.StatusCreated, gin.H{"uploadId": id})
}

func (a *API) uploadAnalysisScanFile(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	uploadID := c.Param("uploadId")
	a.analysisUploadMu.Lock()
	session := a.analysisUploads[uploadID]
	a.analysisUploadMu.Unlock()
	if session == nil || session.ServerID != projectID || time.Since(session.CreatedAt) > time.Hour {
		fail(c, http.StatusNotFound, "scan upload not found or expired")
		return
	}
	relative, err := safeRelativeArtifactPath(c.PostForm("path"))
	if err != nil {
		fail(c, http.StatusBadRequest, err.Error())
		return
	}
	header, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "file is required")
		return
	}
	var currentSize int64
	for _, file := range session.Files {
		currentSize += file.Size
	}
	if header.Size < 0 || currentSize+header.Size > maxAnalysisUploadBytes {
		fail(c, http.StatusRequestEntityTooLarge, "analysis source exceeds 500 MB")
		return
	}
	source, err := header.Open()
	if err != nil {
		fail(c, http.StatusBadRequest, "could not read source file")
		return
	}
	defer source.Close()
	target := filepath.Join(session.Directory, filepath.FromSlash(relative))
	check, relErr := filepath.Rel(session.Directory, target)
	if relErr != nil || check == ".." || strings.HasPrefix(check, ".."+string(os.PathSeparator)) {
		fail(c, http.StatusBadRequest, "unsafe source path")
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		fail(c, http.StatusInternalServerError, "could not stage source folder")
		return
	}
	output, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not stage source file")
		return
	}
	written, copyErr := io.Copy(output, source)
	closeErr := output.Close()
	if copyErr != nil || closeErr != nil {
		fail(c, http.StatusInternalServerError, "could not finish source upload")
		return
	}
	a.analysisUploadMu.Lock()
	if active := a.analysisUploads[uploadID]; active != nil {
		active.Files = append(active.Files, stagedArtifact{RelativePath: relative, LocalPath: target, Size: written})
	}
	a.analysisUploadMu.Unlock()
	c.JSON(http.StatusCreated, gin.H{"path": relative, "size": written})
}

func (a *API) cancelAnalysisScanUpload(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	uploadID := c.Param("uploadId")
	a.analysisUploadMu.Lock()
	session := a.analysisUploads[uploadID]
	if session != nil && session.ServerID == projectID {
		delete(a.analysisUploads, uploadID)
	} else {
		session = nil
	}
	a.analysisUploadMu.Unlock()
	if session == nil {
		fail(c, http.StatusNotFound, "scan upload not found")
		return
	}
	cleanupUploadDirectory(session.Directory)
	c.JSON(http.StatusOK, gin.H{"cancelled": true})
}

func (a *API) takeAnalysisUpload(projectID uint, uploadID string) (*uploadSession, error) {
	a.analysisUploadMu.Lock()
	defer a.analysisUploadMu.Unlock()
	session := a.analysisUploads[uploadID]
	if session == nil || session.ServerID != projectID || time.Since(session.CreatedAt) > time.Hour {
		return nil, errors.New("scan upload not found or expired")
	}
	delete(a.analysisUploads, uploadID)
	return session, nil
}

func (a *API) runAnalysisScan(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var input struct {
		UploadID string `json:"uploadId"`
		Local    bool   `json:"local"`
		Saved    bool   `json:"saved"`
	}
	if c.ShouldBindJSON(&input) != nil || input.Local == (input.UploadID != "") {
		fail(c, 400, "choose local scan or uploadId")
		return
	}
	var taskDir string
	var files []stagedArtifact
	var sourceRoot string
	var err error
	if input.Local {
		var p model.AnalysisProject
		if a.DB.First(&p, projectID).Error != nil {
			fail(c, 404, "project not found")
			return
		}
		if input.Saved {
			sourceRoot, ok = projectDir(p.Root, p.Frontend)
			if !ok || (p.Kind != "frontend" && p.Frontend == "") {
				fail(c, 400, "无法读取所选目录")
				return
			}
		} else {
			description := "选择前端项目目录，确认后立即开始本地只读扫描。"
			if strings.HasPrefix(c.GetHeader("Accept-Language"), "en") {
				description = "Select a frontend project folder to start a read-only local scan."
			}
			output, pickErr := mediaPowerShell(c.Request.Context(), strings.Replace(folderPicker, "__DESCRIPTION__", description, 1)).Output()
			if pickErr != nil {
				fail(c, 500, "无法打开 Windows 目录选择器")
				return
			}
			sourceRoot = strings.TrimPrefix(string(output), "\ufeff")
			if sourceRoot == "" {
				c.Status(http.StatusNoContent)
				return
			}
		}
		info, statErr := os.Stat(sourceRoot)
		if statErr != nil || !info.IsDir() || !filepath.IsAbs(sourceRoot) {
			fail(c, 400, "无法读取所选目录")
			return
		}
		// Only the private task directory may be written to or cleaned up.
		var createErr error
		taskDir, createErr = os.MkdirTemp("", "zds-local-scan-")
		if createErr != nil {
			fail(c, 500, "无法创建扫描工作目录")
			return
		}

	} else {
		session, err := a.takeAnalysisUpload(projectID, input.UploadID)
		if err != nil {
			fail(c, 400, err.Error())
			return
		}
		taskDir = session.Directory
		files = session.Files
		sourceRoot = taskDir
	}
	defer cleanupUploadDirectory(taskDir)
	scan := model.AnalysisScan{ProjectID: projectID, Status: "running", CreatedAt: time.Now()}
	if err := a.DB.Create(&scan).Error; err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.Header("Content-Type", "application/x-ndjson; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Status(http.StatusOK)
	emit := func(event taskEvent) {
		payload, _ := json.Marshal(event)
		_, _ = c.Writer.Write(append(payload, '\n'))
		c.Writer.Flush()
	}
	failScan := func(stage string, cause error) {
		message := cause.Error()
		if len(message) > 1000 {
			message = message[:1000]
		}
		now := time.Now()
		a.DB.Model(&scan).Updates(map[string]any{"status": "error", "error_message": message, "completed_at": &now})
		emit(taskEvent{Type: "stage", Stage: stage, Status: "error", Message: message})
	}
	if !input.Local {
		emit(taskEvent{Type: "stage", Stage: "extract", Status: "running", Message: "正在安全准备只读源码"})

		for _, file := range files {
			if strings.EqualFold(filepath.Ext(file.RelativePath), ".zip") {
				sourceRoot = filepath.Join(taskDir, "source")
				err = extractZIPSecurelyWithProgress(file.LocalPath, sourceRoot, func(current, total, loaded, totalBytes int64, currentPath string) {
					emit(taskEvent{Type: "progress", Stage: "extract", Status: "running", Current: current, Total: total, LoadedBytes: loaded, TotalBytes: totalBytes, Path: currentPath})
				})
				if err != nil {
					failScan("extract", err)
					return
				}
				break
			}
		}
		emit(taskEvent{Type: "stage", Stage: "extract", Status: "done", Message: "安全解压完成，未执行任何项目脚本"})
	} else {
		emit(taskEvent{Type: "stage", Stage: "prepare", Status: "done", Message: "本地目录：" + sourceRoot})
	}
	emit(taskEvent{Type: "stage", Stage: "scan", Status: "running", Message: "正在解析 Vue、TypeScript 和 JavaScript"})
	result, err := executeSourceScanner(c.Request.Context(), taskDir, sourceRoot)
	if err != nil {
		failScan("scan", err)
		return
	}
	emit(taskEvent{Type: "stage", Stage: "scan", Status: "done", Message: fmt.Sprintf("已解析 %d 个代码单元和 %d 个接口调用", len(result.Units), len(result.Usages))})
	emit(taskEvent{Type: "stage", Stage: "persist", Status: "running", Message: "正在保存关系、路径和行号"})
	if err := a.persistAnalysisScan(&scan, result); err != nil {
		failScan("persist", err)
		return
	}
	emit(taskEvent{Type: "stage", Stage: "persist", Status: "done", Message: "扫描结果已保存"})
	emit(taskEvent{Type: "stage", Stage: "complete", Status: "done", Message: "源码扫描完成"})
}

func executeSourceScanner(ctx context.Context, taskDir, sourceRoot string) (scannerOutput, error) {
	var result scannerOutput
	runtime, err := prepareNodeRuntime(taskDir)
	if err != nil {
		return result, err
	}
	script, err := sourceScannerFiles.ReadFile("scanner/scanner.mjs")
	if err != nil {
		return result, err
	}
	scriptPath := filepath.Join(taskDir, "scanner.mjs")
	resultPath := filepath.Join(taskDir, "scanner-result.json")
	if err := os.WriteFile(scriptPath, script, 0600); err != nil {
		return result, err
	}
	command := exec.CommandContext(ctx, runtime.nodePath, scriptPath, sourceRoot, resultPath)
	command.Dir = taskDir
	command.Env = isolatedBuildEnvironment(taskDir, runtime)
	configureHiddenProcess(command)
	configureProcessCancellation(command)
	if output, err := command.CombinedOutput(); err != nil {
		return result, fmt.Errorf("source scanner failed: %w: %s", err, commandOutputSummary(string(output)))
	}
	content, err := os.ReadFile(resultPath)
	if err != nil {
		return result, err
	}
	if len(content) > 100<<20 {
		return result, errors.New("scanner result exceeds 100 MB")
	}
	if err := json.Unmarshal(content, &result); err != nil {
		return result, fmt.Errorf("invalid scanner result: %w", err)
	}
	return result, nil
}

func (a *API) persistAnalysisScan(scan *model.AnalysisScan, output scannerOutput) error {
	return a.DB.Transaction(func(tx *gorm.DB) error {
		unitIDs := map[string]uint{}
		for _, parsed := range output.Units {
			imports, _ := json.Marshal(parsed.Imports)
			unit := model.AnalysisCodeUnit{ScanID: scan.ID, ProjectID: scan.ProjectID, Path: parsed.Path, Kind: parsed.Kind, ImportsJSON: string(imports)}
			if err := tx.Create(&unit).Error; err != nil {
				return err
			}
			unitIDs[parsed.Path] = unit.ID
		}
		endpointIDs := map[string]uint{}
		for _, parsed := range output.Usages {
			key := parsed.Method + " " + parsed.Path
			endpointID := endpointIDs[key]
			if endpointID == 0 {
				endpoint := model.AnalysisEndpoint{ScanID: scan.ID, ProjectID: scan.ProjectID, Method: parsed.Method, Path: parsed.Path, Dynamic: parsed.Dynamic}
				if err := tx.Create(&endpoint).Error; err != nil {
					return err
				}
				endpointID = endpoint.ID
				endpointIDs[key] = endpointID
			}
			confidence := .95
			if parsed.Dynamic {
				confidence = .7
			}
			if parsed.Status == "commented" {
				confidence = .9
			}
			usage := model.AnalysisUsage{ScanID: scan.ID, ProjectID: scan.ProjectID, EndpointID: endpointID, UnitID: unitIDs[parsed.File], File: parsed.File, Line: parsed.Line, Status: parsed.Status, Evidence: parsed.Evidence, Expression: parsed.Raw, Confidence: confidence}
			if err := tx.Create(&usage).Error; err != nil {
				return err
			}
		}
		for _, parsed := range output.Routes {
			route := model.AnalysisLocalRoute{ScanID: scan.ID, ProjectID: scan.ProjectID, File: parsed.File, Line: parsed.Line, Path: parsed.Path, Name: parsed.Name, ComponentKey: parsed.Component, Status: parsed.Status}
			if err := tx.Create(&route).Error; err != nil {
				return err
			}
		}
		for _, parsed := range output.Dependencies {
			dependency := model.AnalysisDependency{ScanID: scan.ID, ProjectID: scan.ProjectID, FromUnitID: unitIDs[parsed.From], ToPath: parsed.To, Status: parsed.Status, Evidence: parsed.Evidence}
			if err := tx.Create(&dependency).Error; err != nil {
				return err
			}
		}
		for _, parsed := range output.Permissions {
			kind := parsed.Kind
			if kind == "" {
				kind = "permission"
			}
			condition := model.AnalysisCondition{ScanID: scan.ID, ProjectID: scan.ProjectID, File: parsed.File, Line: parsed.Line, Kind: kind, Value: parsed.Code, Status: parsed.Status}
			if err := tx.Create(&condition).Error; err != nil {
				return err
			}
		}
		now := time.Now()
		pages := 0
		for _, unit := range output.Units {
			if unit.Kind == "page" {
				pages++
			}
		}
		scan.Status = "complete"
		scan.FileCount = len(output.Units)
		scan.PageCount = pages
		scan.EndpointCount = len(endpointIDs)
		scan.UsageCount = len(output.Usages)
		scan.WarningCount = len(output.Warnings)
		scan.CompletedAt = &now
		if err := tx.Model(scan).Updates(map[string]any{"menu_hints": string(output.MenuHints), "lookup_json": string(output.Lookup), "status": scan.Status, "file_count": scan.FileCount, "page_count": pages, "endpoint_count": scan.EndpointCount, "usage_count": scan.UsageCount, "warning_count": scan.WarningCount, "completed_at": &now}).Error; err != nil {
			return err
		}
		return relinkProjectRoutes(tx, scan.ProjectID, scan.ID)
	})
}

func (a *API) listAnalysisScans(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var scans []model.AnalysisScan
	if err := a.DB.Omit("LookupJSON").Where("project_id = ?", projectID).Order("created_at desc").Find(&scans).Error; err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, scans)
}

func (a *API) analysisLookup(c *gin.Context) {
	id, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var scan model.AnalysisScan
	err := a.DB.Where("project_id = ? AND status = ?", id, "complete").Order("created_at desc, id desc").First(&scan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && scan.LookupJSON == "") {
		c.Status(http.StatusNoContent)
		return
	}
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	var project model.AnalysisProject
	var units []model.AnalysisCodeUnit
	if a.DB.Select("menu_json", "menu_source").First(&project, id).Error != nil ||
		a.DB.Select("path", "imports_json").Where("scan_id = ? AND project_id = ?", scan.ID, id).Find(&units).Error != nil {
		fail(c, 500, "cannot load menu index")
		return
	}
	imports := map[string][]string{}
	for _, unit := range units {
		var paths []string
		if json.Unmarshal([]byte(unit.ImportsJSON), &paths) == nil {
			imports[unit.Path] = paths
		}
	}
	if project.MenuJSON == "" {
		project.MenuJSON = "[]"
	}
	if scan.MenuHints == "" {
		scan.MenuHints = "{}"
	}
	if project.MenuSource == "" {
		project.MenuSource = "null"
	}
	c.JSON(200, gin.H{"scan": scan, "rows": json.RawMessage(scan.LookupJSON), "imports": imports, "menuSource": json.RawMessage(project.MenuSource),
		"menus": json.RawMessage(project.MenuJSON), "hints": json.RawMessage(scan.MenuHints)})
}

// Persist only menu metadata. Login responses can also contain credentials.
type analysisMenu struct {
	Title     string `json:"title"`
	Path      string `json:"path"`
	Component string `json:"component"`
	Override  string `json:"override,omitempty"`
}

type menuSource struct {
	Site     string `json:"site"`
	Endpoint string `json:"endpoint"`
	Method   string `json:"method"`
}

func (s menuSource) valid() bool {
	for _, value := range []string{s.Site, s.Endpoint} {
		u, err := url.Parse(value)
		if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(value, "?\\") || len(value) > 2048 {
			return false
		}
		if u.Scheme != "https" && u.Scheme != "http" {
			return false
		}
	}
	return s.Method == "GET" || s.Method == "POST"
}

func (a *API) saveAnalysisMenus(c *gin.Context) {
	id, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8<<20)
	var payload struct {
		Menus  []analysisMenu `json:"menus"`
		Source *menuSource    `json:"source"`
	}
	raw, err := io.ReadAll(c.Request.Body)
	if err == nil && strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		err = json.Unmarshal(raw, &payload.Menus)
	} else if err == nil {
		err = json.Unmarshal(raw, &payload)
	}
	menus := payload.Menus
	if err != nil || menus == nil || len(menus) > 10000 {
		fail(c, 400, "invalid menu list")
		return
	}
	for _, menu := range menus {
		if strings.TrimSpace(menu.Title) == "" {
			fail(c, 400, "missing menu title")
			return
		}
	}
	data, _ := json.Marshal(menus)
	updates := map[string]any{"menu_json": string(data)}
	if payload.Source != nil {
		if !payload.Source.valid() {
			fail(c, 400, "invalid menu source")
			return
		}
		settings, _ := json.Marshal(payload.Source)
		updates["menu_source"] = string(settings)
	}
	result := a.DB.Model(&model.AnalysisProject{}).Where("id = ?", id).UpdateColumns(updates)
	if result.Error != nil {
		fail(c, 500, result.Error.Error())
		return
	}
	if result.RowsAffected == 0 {
		fail(c, 404, "project not found")
		return
	}
	c.Status(204)
}

func (a *API) getAnalysisScan(c *gin.Context) {
	scanID, ok := uintParam(c, "scanId")
	if !ok {
		return
	}
	var scan model.AnalysisScan
	if a.DB.First(&scan, scanID).Error != nil {
		fail(c, http.StatusNotFound, "scan not found")
		return
	}
	c.JSON(http.StatusOK, scan)
}
