package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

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

var hostnameLabelRE = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

func normalizeServerAddress(value string) (string, error) {
	address := strings.TrimSpace(value)
	if address == "" {
		return "", errors.New("server address is required")
	}

	if strings.Contains(address, "://") {
		parsed, err := url.Parse(address)
		if err != nil || parsed.Hostname() == "" || parsed.User != nil {
			return "", errors.New("invalid server URL")
		}
		switch strings.ToLower(parsed.Scheme) {
		case "http", "https", "ssh":
			address = parsed.Hostname()
		default:
			return "", errors.New("only http, https and ssh URLs are supported")
		}
	} else if host, _, err := net.SplitHostPort(address); err == nil {
		address = host
	}

	address = strings.TrimSuffix(strings.Trim(address, "[]"), ".")
	if ip := net.ParseIP(address); ip != nil {
		return ip.String(), nil
	}

	address = strings.ToLower(address)
	if len(address) > 253 {
		return "", errors.New("server domain is too long")
	}
	labels := strings.Split(address, ".")
	for _, label := range labels {
		if !hostnameLabelRE.MatchString(label) {
			return "", errors.New("invalid server domain")
		}
	}
	return address, nil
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
	if err := c.ShouldBindJSON(&input); err != nil {
		fail(c, http.StatusBadRequest, "valid server address, port, username and password are required")
		return
	}
	address, err := normalizeServerAddress(input.IP)
	if err != nil {
		fail(c, http.StatusBadRequest, "enter a valid IP address, domain name or URL")
		return
	}
	encrypted, err := a.Cipher.Encrypt(input.Password)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not protect password")
		return
	}
	server := model.Server{Name: strings.TrimSpace(input.Name), IP: address, Port: input.Port, Username: strings.TrimSpace(input.Username), EncryptedPassword: encrypted}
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
	endpoint := net.JoinHostPort(server.IP, strconv.Itoa(server.Port))
	if err := a.SSH.Connect(id, endpoint, server.Username, password); err != nil {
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
