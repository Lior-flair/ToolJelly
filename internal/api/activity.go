package api

import (
	"strings"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
)

func (a *API) logActivity(item model.Activity) {
	if a.DB.Create(&item).Error == nil && item.ID%100 == 0 {
		a.DB.Where("id <= ?", int(item.ID)-5000).Delete(&model.Activity{})
	}
}

func (a *API) audit(c *gin.Context) {
	c.Next()
	route := c.FullPath()
	if route == "" || route == "/api/activity" || c.Request.Method == "GET" || strings.HasSuffix(route, "/files") && c.Request.Method == "POST" {
		return
	}
	// Store the router template only. Never store request bodies, headers, or URLs.
	status := c.Writer.Status()
	if c.GetBool("taskFailed") {
		status = 500
	}
	a.logActivity(model.Activity{Action: c.Request.Method + " " + route, Kind: "api", Status: status})
}

func (a *API) activity(c *gin.Context) {
	if c.Request.Method == "POST" {
		var item struct {
			Page   string `json:"page"`
			Action string `json:"action"`
		}
		if c.ShouldBindJSON(&item) != nil || len(item.Page) > 40 || len(item.Action) > 160 || item.Action == "" {
			fail(c, 400, "invalid action")
			return
		}
		a.logActivity(model.Activity{Page: item.Page, Action: item.Action, Kind: "ui"})
		c.Status(204)
		return
	}
	var rows []model.Activity
	if err := a.DB.Order("id DESC").Limit(5000).Find(&rows).Error; err != nil {
		fail(c, 500, err.Error())
		return
	}
	c.JSON(200, rows)
}
