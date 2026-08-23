package api

import (
	"net/http"
	"strconv"
	"strings"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
)

func queryProjectID(c *gin.Context) (uint, bool) {
	value, err := strconv.ParseUint(c.Query("projectId"), 10, 64)
	if err != nil || value == 0 {
		fail(c, http.StatusBadRequest, "projectId is required")
		return 0, false
	}
	return uint(value), true
}

func (a *API) latestCompleteScan(projectID uint) (model.AnalysisScan, bool) {
	var scan model.AnalysisScan
	err := a.DB.Where("project_id = ? AND status = ?", projectID, "complete").Order("created_at desc").First(&scan).Error
	return scan, err == nil
}

func (a *API) listAnalyzedAPIs(c *gin.Context) {
	projectID, ok := queryProjectID(c)
	if !ok {
		return
	}
	scan, exists := a.latestCompleteScan(projectID)
	if !exists {
		c.JSON(http.StatusOK, []any{})
		return
	}
	query := a.DB.Where("scan_id = ?", scan.ID)
	if method := strings.ToUpper(strings.TrimSpace(c.Query("method"))); method != "" {
		query = query.Where("method = ?", method)
	}
	if path := strings.TrimSpace(c.Query("path")); path != "" {
		query = query.Where("path LIKE ?", "%"+path+"%")
	}
	var endpoints []model.AnalysisEndpoint
	query.Order("path, method").Find(&endpoints)
	status := strings.TrimSpace(c.Query("status"))
	result := make([]gin.H, 0, len(endpoints))
	for _, endpoint := range endpoints {
		usageQuery := a.DB.Model(&model.AnalysisUsage{}).Where("endpoint_id = ?", endpoint.ID)
		if status != "" {
			usageQuery = usageQuery.Where("status = ?", status)
		}
		var usageCount, pageCount int64
		usageQuery.Count(&usageCount)
		if usageCount == 0 && status != "" {
			continue
		}
		var unitIDs []uint
		usageQuery.Distinct("unit_id").Pluck("unit_id", &unitIDs)
		if len(unitIDs) > 0 {
			a.DB.Model(&model.AnalysisCodeUnit{}).Where("id IN ? AND kind = ?", unitIDs, "page").Count(&pageCount)
		}
		result = append(result, gin.H{"id": endpoint.ID, "method": endpoint.Method, "path": endpoint.Path, "dynamic": endpoint.Dynamic, "usageCount": usageCount, "directPageCount": pageCount, "scanId": scan.ID, "scannedAt": scan.CompletedAt})
	}
	c.JSON(http.StatusOK, result)
}

type graphData struct {
	units   map[uint]model.AnalysisCodeUnit
	byPath  map[string]model.AnalysisCodeUnit
	reverse map[string][]model.AnalysisCodeUnit
	forward map[uint][]model.AnalysisCodeUnit
}

func (a *API) loadGraph(scanID uint) graphData {
	var units []model.AnalysisCodeUnit
	var dependencies []model.AnalysisDependency
	a.DB.Where("scan_id = ?", scanID).Find(&units)
	a.DB.Where("scan_id = ?", scanID).Find(&dependencies)
	graph := graphData{units: map[uint]model.AnalysisCodeUnit{}, byPath: map[string]model.AnalysisCodeUnit{}, reverse: map[string][]model.AnalysisCodeUnit{}, forward: map[uint][]model.AnalysisCodeUnit{}}
	for _, unit := range units {
		graph.units[unit.ID] = unit
		graph.byPath[unit.Path] = unit
	}
	for _, dependency := range dependencies {
		if from, ok := graph.units[dependency.FromUnitID]; ok {
			graph.reverse[dependency.ToPath] = append(graph.reverse[dependency.ToPath], from)
			if to, found := graph.byPath[dependency.ToPath]; found {
				graph.forward[from.ID] = append(graph.forward[from.ID], to)
			}
		}
	}
	return graph
}

type pageChain struct {
	Unit  model.AnalysisCodeUnit
	Chain []string
}

func pagesDependingOn(start model.AnalysisCodeUnit, graph graphData) []pageChain {
	type state struct {
		unit  model.AnalysisCodeUnit
		chain []string
	}
	queue := []state{{start, []string{start.Path}}}
	visited := map[uint]bool{start.ID: true}
	result := []pageChain{}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current.unit.Kind == "page" {
			result = append(result, pageChain{current.unit, current.chain})
			continue
		}
		for _, parent := range graph.reverse[current.unit.Path] {
			if visited[parent.ID] {
				continue
			}
			visited[parent.ID] = true
			chain := append(append([]string{}, current.chain...), parent.Path)
			queue = append(queue, state{parent, chain})
		}
	}
	return result
}

func (a *API) getAnalyzedAPIUsages(c *gin.Context) {
	endpointID, ok := uintParam(c, "endpointId")
	if !ok {
		return
	}
	var endpoint model.AnalysisEndpoint
	if a.DB.First(&endpoint, endpointID).Error != nil {
		fail(c, http.StatusNotFound, "API endpoint not found")
		return
	}
	var usages []model.AnalysisUsage
	query := a.DB.Where("endpoint_id = ?", endpointID).Order("file, line")
	if status := c.Query("status"); status != "" {
		query = query.Where("status = ?", status)
	}
	query.Find(&usages)
	graph := a.loadGraph(endpoint.ScanID)
	impacts := []gin.H{}
	pageIDs := map[uint]bool{}
	routeIDs := map[uint]bool{}
	conditionIDs := map[uint]bool{}
	statusCounts := map[string]int{}
	for _, usage := range usages {
		statusCounts[usage.Status]++
		unit := graph.units[usage.UnitID]
		pages := pagesDependingOn(unit, graph)
		if len(pages) == 0 {
			impacts = append(impacts, gin.H{"usage": usage, "page": nil, "chain": []string{unit.Path}, "routes": []any{}, "conditions": []any{}})
			continue
		}
		for _, page := range pages {
			pageIDs[page.Unit.ID] = true
			var links []model.AnalysisPageRouteLink
			a.DB.Where("project_id = ? AND scan_id = ? AND unit_id = ?", endpoint.ProjectID, endpoint.ScanID, page.Unit.ID).Find(&links)
			var routes []model.ImportedRoute
			if len(links) > 0 {
				ids := make([]uint, 0, len(links))
				for _, link := range links {
					ids = append(ids, link.RouteID)
				}
				a.DB.Where("id IN ?", ids).Find(&routes)
				for _, route := range routes {
					routeIDs[route.ID] = true
				}
			}
			var conditions []model.AnalysisCondition
			a.DB.Where("scan_id = ? AND file = ?", endpoint.ScanID, page.Unit.Path).Find(&conditions)
			for _, condition := range conditions {
				conditionIDs[condition.ID] = true
			}
			impacts = append(impacts, gin.H{"usage": usage, "page": page.Unit, "chain": page.Chain, "routes": routes, "conditions": conditions})
		}
	}
	c.JSON(http.StatusOK, gin.H{"endpoint": endpoint, "impacts": impacts, "summary": gin.H{"pages": len(pageIDs), "routes": len(routeIDs), "conditions": len(conditionIDs), "statuses": statusCounts}})
}

func (a *API) listAnalyzedPages(c *gin.Context) {
	projectID, ok := queryProjectID(c)
	if !ok {
		return
	}
	scan, exists := a.latestCompleteScan(projectID)
	if !exists {
		c.JSON(http.StatusOK, []any{})
		return
	}
	query := a.DB.Where("scan_id = ? AND kind = ?", scan.ID, "page")
	if value := strings.TrimSpace(c.Query("query")); value != "" {
		query = query.Where("path LIKE ?", "%"+value+"%")
	}
	var pages []model.AnalysisCodeUnit
	query.Order("path").Find(&pages)
	c.JSON(http.StatusOK, pages)
}

func shortestPathFromPage(page model.AnalysisCodeUnit, targetID uint, graph graphData) []string {
	type state struct {
		unit  model.AnalysisCodeUnit
		chain []string
	}
	queue := []state{{page, []string{page.Path}}}
	visited := map[uint]bool{page.ID: true}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if current.unit.ID == targetID {
			return current.chain
		}
		for _, next := range graph.forward[current.unit.ID] {
			if !visited[next.ID] {
				visited[next.ID] = true
				queue = append(queue, state{next, append(append([]string{}, current.chain...), next.Path)})
			}
		}
	}
	return nil
}

func (a *API) getAnalyzedPageAPIs(c *gin.Context) {
	unitID, ok := uintParam(c, "unitId")
	if !ok {
		return
	}
	var page model.AnalysisCodeUnit
	if a.DB.Where("id = ? AND kind = ?", unitID, "page").First(&page).Error != nil {
		fail(c, http.StatusNotFound, "page not found")
		return
	}
	graph := a.loadGraph(page.ScanID)
	results := []gin.H{}
	var usages []model.AnalysisUsage
	a.DB.Where("scan_id = ?", page.ScanID).Find(&usages)
	for _, usage := range usages {
		chain := shortestPathFromPage(page, usage.UnitID, graph)
		if len(chain) == 0 {
			continue
		}
		var endpoint model.AnalysisEndpoint
		if a.DB.First(&endpoint, usage.EndpointID).Error == nil {
			results = append(results, gin.H{"endpoint": endpoint, "usage": usage, "chain": chain})
		}
	}
	c.JSON(http.StatusOK, gin.H{"page": page, "apis": results})
}

func (a *API) listAnalyzedRoutes(c *gin.Context) {
	projectID, ok := queryProjectID(c)
	if !ok {
		return
	}
	var snapshot model.RouteSnapshot
	if a.DB.Where("project_id = ? AND is_current = ?", projectID, true).First(&snapshot).Error != nil {
		c.JSON(http.StatusOK, []any{})
		return
	}
	query := a.DB.Where("snapshot_id = ?", snapshot.ID)
	if value := strings.TrimSpace(c.Query("query")); value != "" {
		like := "%" + value + "%"
		query = query.Where("path LIKE ? OR name LIKE ? OR component_key LIKE ?", like, like, like)
	}
	var routes []model.ImportedRoute
	query.Order("path").Find(&routes)
	c.JSON(http.StatusOK, routes)
}

func (a *API) getAnalyzedRoutePages(c *gin.Context) {
	routeID, ok := uintParam(c, "routeId")
	if !ok {
		return
	}
	var route model.ImportedRoute
	if a.DB.First(&route, routeID).Error != nil {
		fail(c, http.StatusNotFound, "route not found")
		return
	}
	var links []model.AnalysisPageRouteLink
	a.DB.Where("route_id = ?", routeID).Find(&links)
	pages := []gin.H{}
	for _, link := range links {
		var unit model.AnalysisCodeUnit
		if a.DB.First(&unit, link.UnitID).Error == nil {
			pages = append(pages, gin.H{"page": unit, "source": link.Source, "confidence": link.Confidence})
		}
	}
	c.JSON(http.StatusOK, gin.H{"route": route, "pages": pages})
}

func (a *API) getImpactSummary(c *gin.Context) {
	projectID, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	scan, exists := a.latestCompleteScan(projectID)
	if !exists {
		c.JSON(http.StatusOK, gin.H{"ready": false})
		return
	}
	counts := gin.H{"ready": true, "scanId": scan.ID, "scannedAt": scan.CompletedAt, "files": scan.FileCount, "pages": scan.PageCount, "endpoints": scan.EndpointCount, "usages": scan.UsageCount}
	for _, status := range []string{"active", "commented", "conditional", "unresolved"} {
		var count int64
		a.DB.Model(&model.AnalysisUsage{}).Where("scan_id = ? AND status = ?", scan.ID, status).Count(&count)
		counts[status] = count
	}
	var routeLinks, conditions int64
	a.DB.Model(&model.AnalysisPageRouteLink{}).Where("project_id = ? AND scan_id = ?", projectID, scan.ID).Count(&routeLinks)
	a.DB.Model(&model.AnalysisCondition{}).Where("project_id = ? AND scan_id = ?", projectID, scan.ID).Count(&conditions)
	counts["routeLinks"] = routeLinks
	counts["conditions"] = conditions
	c.JSON(http.StatusOK, counts)
}
