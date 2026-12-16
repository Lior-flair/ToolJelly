package api

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (a *API) readMenuPage(c *gin.Context) {
	var input struct {
		Site string `json:"site"`
	}
	if c.ShouldBindJSON(&input) != nil || runtime.GOOS != "windows" {
		fail(c, 400, "invalid menu source")
		return
	}
	site, err := url.Parse(input.Site)
	if err != nil || site.Hostname() == "" || site.User != nil || strings.ContainsAny(input.Site, "?\\") || len(input.Site) > 2048 || (site.Scheme != "https" && site.Scheme != "http") || strings.EqualFold(site.Host, c.Request.Host) {
		fail(c, 400, "invalid menu source")
		return
	}
	executable, err := os.Executable()
	if err != nil {
		fail(c, 500, "menu window unavailable")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, executable, "--menu-window", site.String(), site.Scheme+"://"+site.Host, c.GetHeader("Accept-Language"))
	configureProcessCancellation(cmd)
	raw, err := cmd.Output()
	if err != nil {
		fail(c, 500, "menu window unavailable")
		return
	}
	if len(raw) == 0 {
		c.Status(204)
		return
	}
	var rows []struct {
		Title string `json:"title"`
		Path  string `json:"path"`
	}
	if json.Unmarshal(raw, &rows) != nil || len(rows) > 10000 {
		fail(c, 400, "invalid menu list")
		return
	}
	c.JSON(200, rows)
}
