package api

import (
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	appcrypto "zero-devops-shell/internal/crypto"
	"zero-devops-shell/internal/model"
	"zero-devops-shell/internal/sshmanager"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type API struct {
	nginxSessions    sync.Map
	releaseMu        sync.Mutex
	pickMu           sync.Mutex
	pickedRoot       string
	DataDir          string
	mediaEnv         mediaEnvironment
	DB               *gorm.DB
	Cipher           *appcrypto.Cipher
	SSH              *sshmanager.Manager
	Static           http.FileSystem
	checkMu          sync.Mutex
	checks           map[uint]nginxCheck
	uploadMu         sync.Mutex
	uploads          map[string]*uploadSession
	analysisUploadMu sync.Mutex
	analysisUploads  map[string]*uploadSession
	transcriptionMu  sync.Mutex
	mediaTaskMu      sync.Mutex
	mediaTaskCancels map[uint]func()
}

type nginxCheck struct {
	Token       string
	Fingerprint string
	ExpiresAt   time.Time
}

func New(database *gorm.DB, cipher *appcrypto.Cipher, manager *sshmanager.Manager) *API {
	return &API{
		DB: database, Cipher: cipher, SSH: manager,
		checks: make(map[uint]nginxCheck), uploads: make(map[string]*uploadSession), analysisUploads: make(map[string]*uploadSession),
	}
}

func (a *API) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery(), gin.LoggerWithConfig(gin.LoggerConfig{SkipPaths: []string{"/api/health"}}))
	r.GET("/api/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	api := r.Group("/api")
	if a.DB != nil && a.DB.Migrator().HasTable(&model.Activity{}) {
		api.Use(a.audit)
	}
	api.GET("/releases", localTool, a.history)
	api.POST("/releases/:id/rollback", localTool, a.exclusiveRelease, a.rollback)
	api.POST("/servers/:id/service-release", localTool, a.exclusiveRelease, a.publishService)
	api.GET("/activity", localTool, a.activity)
	api.POST("/activity", localTool, a.activity)
	api.POST("/system/open-url", a.openExternalURL)
	api.POST("/localization/export", a.exportLocalization)
	api.POST("/localization/import", a.importLocalization)
	api.GET("/media/status", a.mediaStatus)
	api.POST("/media/install", a.installMedia)
	api.POST("/media/transcribe", a.transcribeMedia)
	api.GET("/media/tasks", a.listMediaTasks)
	api.GET("/media/tasks/:taskId", a.getMediaTask)
	api.POST("/media/tasks/:taskId/cancel", a.cancelMediaTask)
	api.GET("/workspace", localTool, a.workspace)
	api.PUT("/workspace", localTool, a.workspace)
	api.GET("/servers", a.listServers)
	api.GET("/servers/export", a.exportServers)
	api.POST("/servers", a.createServer)
	api.POST("/servers/test", localTool, a.testServer)
	api.POST("/servers/import", a.importServers)
	api.PUT("/servers/:id", a.exclusiveRelease, a.updateServer)
	api.DELETE("/servers/:id", a.exclusiveRelease, a.deleteServer)
	api.POST("/servers/:id/connect", a.exclusiveRelease, a.connectServer)
	api.DELETE("/servers/:id/connect", a.exclusiveRelease, a.disconnectServer)
	api.GET("/servers/:id/nginx/containers", localTool, a.listContainers)
	api.GET("/servers/:id/nginx", a.listNginx)
	api.GET("/servers/:id/nginx/files", localTool, a.listNginxFiles)
	api.PUT("/servers/:id/nginx/title", a.exclusiveRelease, a.updateProjectTitle)
	api.PUT("/servers/:id/nginx/root", a.exclusiveRelease, a.updateRoot)
	api.PUT("/servers/:id/nginx/files", localTool, a.exclusiveRelease, a.saveNginxFile)
	api.PUT("/servers/:id/nginx/server", a.exclusiveRelease, localTool, a.saveNginxServerBlock)
	api.PUT("/servers/:id/nginx/proxy", a.exclusiveRelease, localTool, a.updateProxyLocation)
	api.POST("/servers/:id/nginx/check", a.exclusiveRelease, localTool, a.checkNginx)
	api.POST("/servers/:id/nginx/reload", a.exclusiveRelease, localTool, a.reloadNginx)
	api.POST("/servers/:id/deploy/validate", a.validateDeployment)
	api.POST("/servers/:id/deploy/suggest", a.suggestDeployment)
	api.POST("/servers/:id/deploy/uploads", a.startUpload)
	api.POST("/servers/:id/deploy/uploads/:uploadId/files", a.uploadFile)
	api.DELETE("/servers/:id/deploy/uploads/:uploadId", a.cancelUpload)
	api.POST("/servers/:id/deploy", a.exclusiveRelease, a.deploy)
	api.POST("/servers/:id/deploy/project", localTool, a.exclusiveRelease, a.deployProject)
	api.GET("/servers/:id/bindings", localTool, a.siteBindings)
	api.PUT("/servers/:id/bindings", localTool, a.siteBindings)
	api.GET("/system/npm-cache", localTool, a.npmCacheStatus)
	api.DELETE("/system/npm-cache", localTool, a.clearNPMCache)
	analysis := api.Group("/analysis", localTool)
	analysis.POST("/projects/:projectId/build", a.buildTool)
	analysis.POST("/menu-window", a.readMenuPage)
	analysis.POST("/pick-project", a.pickProject)
	analysis.POST("/projects/:projectId/folder", a.projectFolder)
	analysis.GET("/projects", a.listAnalysisProjects)
	analysis.POST("/projects", a.createAnalysisProject)
	analysis.PUT("/projects/:projectId", a.updateAnalysisProject)
	analysis.DELETE("/projects/:projectId", a.deleteAnalysisProject)
	analysis.PUT("/projects/:projectId/default-template", a.setDefaultAnalysisTemplate)
	analysis.PUT("/projects/:projectId/allowed-hosts", a.updateAnalysisAllowedHosts)
	analysis.GET("/templates", a.listAnalysisTemplates)
	analysis.POST("/templates", a.createAnalysisTemplate)
	analysis.PUT("/templates/:templateId", a.updateAnalysisTemplate)
	analysis.DELETE("/templates/:templateId", a.deleteAnalysisTemplate)
	analysis.POST("/templates/:templateId/copy", a.copyAnalysisTemplate)
	analysis.GET("/templates/:templateId/export", a.exportAnalysisTemplate)
	analysis.POST("/templates/import", a.importAnalysisTemplate)
	analysis.POST("/templates/preview", a.previewRouteImport)
	analysis.POST("/projects/:projectId/route-imports/preview", a.previewRouteImport)
	analysis.POST("/projects/:projectId/route-imports/commit", a.commitRouteImport)
	analysis.POST("/projects/:projectId/route-imports/fetch", a.fetchRouteImport)
	analysis.GET("/projects/:projectId/route-snapshots", a.listRouteSnapshots)
	analysis.POST("/projects/:projectId/route-snapshots/:snapshotId/activate", a.activateRouteSnapshot)
	analysis.GET("/projects/:projectId/route-snapshots/:snapshotId/diff", a.diffRouteSnapshot)
	analysis.DELETE("/projects/:projectId/route-snapshots/:snapshotId", a.deleteRouteSnapshot)
	analysis.GET("/projects/:projectId/routes", a.listImportedRoutes)
	analysis.POST("/projects/:projectId/scans/uploads", a.startAnalysisScanUpload)
	analysis.POST("/projects/:projectId/scans/uploads/:uploadId/files", a.uploadAnalysisScanFile)
	analysis.DELETE("/projects/:projectId/scans/uploads/:uploadId", a.cancelAnalysisScanUpload)
	analysis.POST("/projects/:projectId/scans", a.runAnalysisScan)
	analysis.GET("/projects/:projectId/scans", a.listAnalysisScans)
	analysis.GET("/scans/:scanId", a.getAnalysisScan)
	analysis.GET("/projects/:projectId/lookup", a.analysisLookup)
	analysis.PUT("/projects/:projectId/menus", a.saveAnalysisMenus)
	analysis.GET("/projects/:projectId/unresolved", a.listUnresolvedMappings)
	analysis.POST("/projects/:projectId/page-route-mappings", a.createPageRouteMapping)
	analysis.DELETE("/projects/:projectId/page-route-mappings/:mappingId", a.deletePageRouteMapping)
	analysis.GET("/projects/:projectId/routes/union", a.listUnionRoutes)
	analysis.GET("/apis", a.listAnalyzedAPIs)
	analysis.GET("/apis/:endpointId/usages", a.getAnalyzedAPIUsages)
	analysis.GET("/pages", a.listAnalyzedPages)
	analysis.GET("/pages/:unitId/apis", a.getAnalyzedPageAPIs)
	analysis.GET("/routes", a.listAnalyzedRoutes)
	analysis.GET("/routes/:routeId/pages", a.getAnalyzedRoutePages)
	analysis.GET("/projects/:projectId/impact-summary", a.getImpactSummary)

	r.NoRoute(func(c *gin.Context) {
		if a.Static == nil {
			c.Status(http.StatusNotFound)
			return
		}
		name := strings.TrimPrefix(filepath.ToSlash(c.Request.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if name == "tools/qrcode/index.html" || name == "index.html" {
			a.serveIndex(c)
			return
		}
		if file, err := a.Static.Open(name); err == nil {
			defer file.Close()
			if info, err := file.Stat(); err == nil && !info.IsDir() {
				c.Status(http.StatusOK)
				http.ServeContent(c.Writer, c.Request, info.Name(), info.ModTime(), file)
				return
			}
		}
		a.serveIndex(c)
	})
	return r
}

func (a *API) serveIndex(c *gin.Context) {
	file, err := a.Static.Open("index.html")
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer file.Close()
	content, err := io.ReadAll(file)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not load visual interface")
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
}

// Local developer tools do not require a password. Reject remote clients,
// cross-origin browser calls and requests with a non-loopback Host.
func localTool(c *gin.Context) {
	r := c.Request
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	host := (&url.URL{Host: r.Host}).Hostname()
	local := err == nil && net.ParseIP(peer).IsLoopback() && (strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback())
	if origin := r.Header.Get("Origin"); origin != "" {
		local = local && strings.EqualFold(origin, "http://"+r.Host)
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		local = false
	}
	if !local {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "local access only"})
		return
	}
	c.Next()
}

func idParam(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, "invalid server id")
		return 0, false
	}
	return uint(id), true
}

func uintParam(c *gin.Context, name string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil || id == 0 {
		fail(c, http.StatusBadRequest, "invalid "+name)
		return 0, false
	}
	return uint(id), true
}

func fail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}

func copyLimited(dst io.Writer, src io.Reader, max int64) error {
	_, err := io.Copy(dst, io.LimitReader(src, max+1))
	return err
}

var _ fs.File
