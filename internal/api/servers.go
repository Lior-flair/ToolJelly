package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"zero-devops-shell/internal/model"
	"zero-devops-shell/internal/nginx"
	"zero-devops-shell/internal/sshmanager"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type serverInput struct {
	NginxMode      string `json:"nginxMode"`
	NginxContainer string `json:"nginxContainer"`
	Environment    string `json:"environment"`
	Note           string `json:"note"`
	Name           string `json:"name"`
	IP             string `json:"ip" binding:"required"`
	Port           int    `json:"port" binding:"required,min=1,max=65535"`
	Username       string `json:"username" binding:"required"`
	Password       string `json:"password"`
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
	var active uint
	if a.SSH != nil {
		active = a.SSH.ActiveID()
	}
	views := make([]model.ServerView, 0, len(servers))
	for _, server := range servers {
		view := server.View()
		view.Connected = server.ID == active
		views = append(views, view)
	}
	c.JSON(http.StatusOK, views)
}

func (a *API) createServer(c *gin.Context) {
	var input serverInput
	if err := c.ShouldBindJSON(&input); err != nil || !validRuntime(input.NginxMode, input.NginxContainer) || input.Password == "" || strings.TrimSpace(input.Username) == "" {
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
	server := model.Server{NginxMode: input.NginxMode, NginxContainer: input.NginxContainer, Environment: input.Environment, Note: input.Note, Name: strings.TrimSpace(input.Name), IP: address, Port: input.Port, Username: strings.TrimSpace(input.Username), EncryptedPassword: encrypted}
	if err := a.DB.Create(&server).Error; err != nil {
		fail(c, http.StatusConflict, "server endpoint already exists")
		return
	}
	c.JSON(http.StatusCreated, server.View())
}

func (a *API) updateServer(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	server, ok := a.server(c, id)
	if !ok {
		return
	}
	var input serverInput
	if err := c.ShouldBindJSON(&input); err != nil || !validRuntime(input.NginxMode, input.NginxContainer) || strings.TrimSpace(input.Username) == "" {
		fail(c, http.StatusBadRequest, "请填写有效的地址、端口和登录账号")
		return
	}
	address, err := normalizeServerAddress(input.IP)
	if err != nil {
		fail(c, http.StatusBadRequest, "服务器地址无效")
		return
	}
	retry := c.Query("connect") == "true"
	endpointChanged := address != server.IP || input.Port != server.Port
	if retry && endpointChanged {
		fail(c, http.StatusConflict, "服务器地址已变更，请重新选择服务器")
		return
	}
	if (endpointChanged || retry) && input.Password == "" {
		fail(c, http.StatusBadRequest, "请重新输入登录密码")
		return
	}
	username := strings.TrimSpace(input.Username)
	changed := server.NginxMode != input.NginxMode || server.NginxContainer != input.NginxContainer || endpointChanged || username != server.Username || input.Password != ""
	if input.Password != "" {
		server.EncryptedPassword, err = a.Cipher.Encrypt(input.Password)
		if err != nil {
			fail(c, http.StatusInternalServerError, "密码加密失败")
			return
		}
	}
	server.NginxMode, server.NginxContainer = input.NginxMode, input.NginxContainer
	server.Environment, server.Note = input.Environment, input.Note
	server.Name, server.IP, server.Port, server.Username = strings.TrimSpace(input.Name), address, input.Port, username
	if retry && !a.loginServer(c, server, input.Password) {
		return
	}
	saveErr := a.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&server).Select("NginxMode", "NginxContainer", "Environment", "Note", "Name", "IP", "Port", "Username", "EncryptedPassword").Updates(&server)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if endpointChanged && tx.Migrator().HasTable(&model.SiteBinding{}) {
			return tx.Where("server_id = ?", id).Delete(&model.SiteBinding{}).Error
		}
		return nil
	})
	if saveErr != nil {
		if retry {
			a.SSH.Drop(id)
		}
		fail(c, http.StatusConflict, "保存失败，请检查服务器是否存在或地址与端口是否重复")
		return
	}
	if retry {
		a.connectedServer(c, server)
		return
	}
	if changed {
		a.SSH.Drop(id)
	}
	c.JSON(http.StatusOK, gin.H{"server": server.View(), "disconnected": changed})
}

func (a *API) deleteServer(c *gin.Context) {
	id, ok := idParam(c)
	if !ok {
		return
	}
	a.SSH.Drop(id)
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Delete(&model.Server{}, id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		if tx.Migrator().HasTable(&model.SiteBinding{}) {
			return tx.Where("server_id = ?", id).Delete(&model.SiteBinding{}).Error
		}
		return nil
	})
	if err != nil {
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
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": "credential_unavailable", "error": "原密码无法读取，请重新输入账号和密码"})
		return
	}
	if a.loginServer(c, server, password) {
		a.connectedServer(c, server)
	}
}

func (a *API) loginServer(c *gin.Context, server model.Server, password string) bool {
	endpoint := net.JoinHostPort(server.IP, strconv.Itoa(server.Port))
	if err := a.SSH.Connect(server.ID, endpoint, server.Username, password); err != nil {
		if strings.Contains(err.Error(), "unable to authenticate") {
			c.JSON(http.StatusUnauthorized, gin.H{"code": "ssh_auth_failed", "error": "登录验证失败，请检查账号、密码及服务器是否允许密码登录。"})
		} else {
			fail(c, http.StatusBadGateway, err.Error())
		}
		return false
	}
	return true
}

func (a *API) connectedServer(c *gin.Context, server model.Server) {
	now := time.Now()
	server.LastConnected = &now
	a.DB.Model(&server).UpdateColumn("last_connected", now)
	a.invalidateCheck(server.ID)
	a.nginxSessions.Store(server.ID, a.resolveNginx(server))
	var blocks []nginx.ServerBlock
	var syncErr error
	if server.NginxMode != "none" {
		blocks, syncErr = a.scanAndSyncNginx(server.ID)
	}
	response := gin.H{"server": server.View(), "connected": true, "syncedServices": len(blocks)}
	if syncErr != nil {
		response["syncError"] = syncErr.Error()
	}
	c.JSON(http.StatusOK, response)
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

func (a *API) testServer(c *gin.Context) {
	var input struct {
		serverInput
		ID uint `json:"id"`
	}
	if c.ShouldBindJSON(&input) != nil {
		fail(c, 400, "invalid server")
		return
	}
	host, err := normalizeServerAddress(input.IP)
	if err != nil {
		fail(c, 400, "服务器地址无效")
		return
	}
	password := input.Password
	if password == "" {
		var saved model.Server
		if input.ID == 0 || a.DB.First(&saved, input.ID).Error != nil || saved.IP != host || saved.Port != input.Port || saved.Username != strings.TrimSpace(input.Username) {
			fail(c, 400, "请重新输入登录密码")
			return
		}
		password, err = a.Cipher.Decrypt(saved.EncryptedPassword)
		if err != nil {
			fail(c, 400, "请重新输入登录密码")
			return
		}
	}
	probe := sshmanager.New()
	defer probe.Close()
	if err := probe.Connect(1, net.JoinHostPort(host, strconv.Itoa(input.Port)), strings.TrimSpace(input.Username), password); err != nil {
		fail(c, 502, err.Error())
		return
	}
	c.Status(204)
}
