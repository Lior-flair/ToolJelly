package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"zero-devops-shell/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestAdminSetupLoginAndSessionVerification(t *testing.T) {
	gin.SetMode(gin.TestMode)
	database, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"))
	if err != nil {
		t.Fatal(err)
	}
	if err := database.AutoMigrate(&model.AdminCredential{}); err != nil {
		t.Fatal(err)
	}
	app := &API{DB: database, sessions: make(map[string]time.Time)}
	router := gin.New()
	router.GET("/status", app.adminStatus)
	router.POST("/setup", app.setupAdmin)
	router.POST("/login", app.loginAdmin)
	router.GET("/verify", app.verifyAdmin)

	if response := requestJSON(router, http.MethodGet, "/status", "", nil); response.Code != http.StatusOK || !bytes.Contains(response.Body.Bytes(), []byte(`"configured":false`)) {
		t.Fatalf("unexpected initial status: %d %s", response.Code, response.Body.String())
	}
	setup := requestJSON(router, http.MethodPost, "/setup", "", gin.H{"password": "strong-password"})
	if setup.Code != http.StatusCreated {
		t.Fatalf("setup failed: %d %s", setup.Code, setup.Body.String())
	}
	var setupBody map[string]string
	_ = json.Unmarshal(setup.Body.Bytes(), &setupBody)
	if response := requestJSON(router, http.MethodGet, "/verify", setupBody["token"], nil); response.Code != http.StatusOK {
		t.Fatalf("setup token was not valid: %d %s", response.Code, response.Body.String())
	}
	if response := requestJSON(router, http.MethodPost, "/login", "", gin.H{"password": "wrong-password"}); response.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password returned %d", response.Code)
	}
	if response := requestJSON(router, http.MethodPost, "/setup", "", gin.H{"password": "another-password"}); response.Code != http.StatusConflict {
		t.Fatalf("second setup returned %d", response.Code)
	}
}

func requestJSON(handler http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	var payload bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&payload).Encode(body)
	}
	request := httptest.NewRequest(method, path, &payload)
	request.Header.Set("Content-Type", "application/json")
	if token != "" {
		request.Header.Set("X-Admin-Token", token)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
