package api

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const adminSessionLifetime = 12 * time.Hour

type adminPasswordInput struct {
	Password string `json:"password" binding:"required"`
}

func (a *API) adminStatus(c *gin.Context) {
	var count int64
	if err := a.DB.Model(&model.AdminCredential{}).Count(&count).Error; err != nil {
		fail(c, http.StatusInternalServerError, "could not read administrator status")
		return
	}
	c.JSON(http.StatusOK, gin.H{"configured": count > 0})
}

func (a *API) setupAdmin(c *gin.Context) {
	var input adminPasswordInput
	if err := c.ShouldBindJSON(&input); err != nil || len(input.Password) < 8 || len(input.Password) > 256 {
		fail(c, http.StatusBadRequest, "administrator password must contain 8 to 256 characters")
		return
	}
	a.adminMu.Lock()
	defer a.adminMu.Unlock()
	var count int64
	if err := a.DB.Model(&model.AdminCredential{}).Count(&count).Error; err != nil {
		fail(c, http.StatusInternalServerError, "could not initialize administrator")
		return
	}
	if count > 0 {
		fail(c, http.StatusConflict, "administrator password is already configured")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not protect administrator password")
		return
	}
	if err := a.DB.Create(&model.AdminCredential{ID: 1, PasswordHash: string(hash)}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "could not save administrator password")
		return
	}
	token, err := a.issueAdminSessionLocked()
	if err != nil {
		fail(c, http.StatusInternalServerError, "administrator created but login session could not be started")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"token": token})
}

func (a *API) loginAdmin(c *gin.Context) {
	var input adminPasswordInput
	if err := c.ShouldBindJSON(&input); err != nil || strings.TrimSpace(input.Password) == "" {
		fail(c, http.StatusBadRequest, "administrator password is required")
		return
	}
	var credential model.AdminCredential
	if err := a.DB.First(&credential, 1).Error; err != nil ||
		bcrypt.CompareHashAndPassword([]byte(credential.PasswordHash), []byte(input.Password)) != nil {
		fail(c, http.StatusUnauthorized, "invalid administrator password")
		return
	}
	a.adminMu.Lock()
	token, err := a.issueAdminSessionLocked()
	a.adminMu.Unlock()
	if err != nil {
		fail(c, http.StatusInternalServerError, "could not start administrator session")
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token})
}

func (a *API) verifyAdmin(c *gin.Context) {
	if !a.validAdminSession(c.GetHeader("X-Admin-Token")) {
		fail(c, http.StatusUnauthorized, "valid administrator token required")
		return
	}
	c.JSON(http.StatusOK, gin.H{"valid": true})
}

func (a *API) logoutAdmin(c *gin.Context) {
	token := c.GetHeader("X-Admin-Token")
	a.adminMu.Lock()
	delete(a.sessions, token)
	a.adminMu.Unlock()
	c.Status(http.StatusNoContent)
}

func (a *API) issueAdminSessionLocked() (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	token := hex.EncodeToString(random)
	now := time.Now()
	for existing, expiry := range a.sessions {
		if now.After(expiry) {
			delete(a.sessions, existing)
		}
	}
	a.sessions[token] = now.Add(adminSessionLifetime)
	return token, nil
}

func (a *API) validAdminSession(token string) bool {
	if token == "" {
		return false
	}
	a.adminMu.Lock()
	defer a.adminMu.Unlock()
	expiry, exists := a.sessions[token]
	if !exists || time.Now().After(expiry) {
		delete(a.sessions, token)
		return false
	}
	return true
}
