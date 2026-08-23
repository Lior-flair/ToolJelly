package api

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"
)

func npmCachePath() string {
	return persistentNPMCache(os.TempDir())
}

func (a *API) npmCacheStatus(c *gin.Context) {
	info, _, err := inspectNPMCache(npmCachePath())
	if err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, info)
}

func (a *API) clearNPMCache(c *gin.Context) {
	path := npmCachePath()
	if err := clearNPMCache(path); err != nil {
		fail(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"cleared": true, "path": path})
}
