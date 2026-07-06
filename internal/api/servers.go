package api

import (
	"fmt"
	"net"
	"net/http"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type serverInput struct {
	Name     string `json:"name"`
	IP       string `json:"ip" binding:"required"`
	Port     int    `json:"port" binding:"required,min=1,max=65535"`
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (a *API) listServers(c *gin.Context) {
	var servers []model.Server
	if err := a.DB.Order("created_at desc").Find(&servers).Error; err != nil {
		fail(c, http.StatusInternalServerError, "could not load servers")
		return
	}
	views := make([]model.ServerView, 0, len(servers))
	for _, server := range servers {
		views = append(views, server.View())
	}
	c.JSON(http.StatusOK, views)
}

func (a *API) createServer(c *gin.Context) {
	var input serverInput
	if err := c.ShouldBindJSON(&input); err != nil || net.ParseIP(input.IP) == nil {
		fail(c, http.StatusBadRequest, "valid IP, port, username and password are required")
		return
	}
	encrypted, err := a.Cipher.Encrypt(input.Password)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not protect password")
		return
	}
	server := model.Server{Name: input.Name, IP: input.IP, Port: input.Port, Username: input.Username, EncryptedPassword: encrypted}
	if err := a.DB.Create(&server).Error; err != nil {
		fail(c, http.StatusConflict, "server endpoint already exists")
		return
	}
	c.JSON(http.StatusCreated, server.View())
}

func (a *API) deleteServer(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	a.SSH.Drop(id)
	result := a.DB.Delete(&model.Server{}, id)
	if result.Error != nil || result.RowsAffected == 0 {
		fail(c, http.StatusNotFound, "server not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func (a *API) connectServer(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	server, ok := a.server(c, id)
	if !ok {
		return
	}
	password, err := a.Cipher.Decrypt(server.EncryptedPassword)
	if err != nil {
		fail(c, http.StatusInternalServerError, "stored credential cannot be decrypted")
		return
	}
	if err := a.SSH.Connect(id, fmt.Sprintf("%s:%d", server.IP, server.Port), server.Username, password); err != nil {
		fail(c, http.StatusBadGateway, err.Error())
		return
	}
	blocks, syncErr := a.scanAndSyncNginx(id)
	if syncErr != nil {
		c.JSON(http.StatusOK, gin.H{"connected": true, "syncError": syncErr.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"connected": true, "syncedServices": len(blocks)})
}

func (a *API) disconnectServer(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	a.SSH.Drop(id)
	c.Status(http.StatusNoContent)
}

func (a *API) server(c *gin.Context, id uint) (model.Server, bool) {
	var server model.Server
	if err := a.DB.First(&server, id).Error; err != nil {
		status := http.StatusInternalServerError
		if err == gorm.ErrRecordNotFound {
			status = http.StatusNotFound
		}
		fail(c, status, "server not found")
		return server, false
	}
	return server, true
}
