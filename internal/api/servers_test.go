package api

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	appcrypto "zero-devops-shell/internal/crypto"
	"zero-devops-shell/internal/model"
	"zero-devops-shell/internal/sshmanager"
)

func TestNormalizeServerAddress(t *testing.T) {
	tests := map[string]string{
		"192.168.1.10":                     "192.168.1.10",
		"2001:db8::1":                      "2001:db8::1",
		"[2001:db8::1]:22":                 "2001:db8::1",
		"Example.COM.":                     "example.com",
		"https://Server.Example.com/admin": "server.example.com",
		"ssh://server.example.com:2222":    "server.example.com",
	}
	for input, expected := range tests {
		actual, err := normalizeServerAddress(input)
		if err != nil || actual != expected {
			t.Fatalf("normalizeServerAddress(%q) = %q, %v; want %q", input, actual, err, expected)
		}
	}

	for _, input := range []string{"", "https://", "ftp://example.com", "bad_domain.example", "-bad.example.com", "https://user@example.com"} {
		if actual, err := normalizeServerAddress(input); err == nil {
			t.Fatalf("normalizeServerAddress(%q) unexpectedly returned %q", input, actual)
		}
	}
}

func TestServerEdit(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	if err = db.AutoMigrate(&model.Server{}); err != nil {
		t.Fatal(err)
	}
	cipher, err := appcrypto.New(filepath.Join(t.TempDir(), "key"), "")
	if err != nil {
		t.Fatal(err)
	}
	router := New(db, cipher, sshmanager.New()).Router()
	input := gin.H{"name": "demo", "ip": "example.test", "port": 22, "username": "alice", "password": "test-password"}
	if w := requestJSON(router, http.MethodPost, "/api/servers", input); w.Code != 201 {
		t.Fatal(w.Body)
	}
	input["name"] = "changed"
	input["environment"] = "production"
	input["note"] = "metadata"
	input["password"] = ""
	input["username"] = "bob"
	check := func(expected string) {
		t.Helper()
		var servers []model.Server
		if err := db.Find(&servers).Error; err != nil || len(servers) != 1 {
			t.Fatal("expected one record", err)
		}
		server := servers[0]
		value, err := cipher.Decrypt(server.EncryptedPassword)
		if err != nil || server.Username != "bob" || server.Environment != "production" || server.Note != "metadata" || server.Name != "changed" || server.IP != "example.test" || value != expected {
			t.Fatal("unexpected saved record")
		}
	}
	save := func() {
		t.Helper()
		w := requestJSON(router, http.MethodPut, "/api/servers/1", input)
		if w.Code != 200 || strings.Contains(strings.ToLower(w.Body.String()), "password") {
			t.Fatal("unexpected update response", w.Code)
		}
	}
	save()
	check("test-password")
	input["ip"] = "other.test"
	input["id"] = 1
	if w := requestJSON(router, http.MethodPost, "/api/servers/test", input); w.Code != 400 {
		t.Fatal("test connection reused credentials on a different host")
	}
	if w := requestJSON(router, http.MethodPut, "/api/servers/1", input); w.Code != 400 {
		t.Fatal("credential reuse on changed host")
	}
	check("test-password")
	input["ip"] = "example.test"
	if w := requestJSON(router, http.MethodPut, "/api/servers/1?connect=true", input); w.Code != 400 {
		t.Fatal("retry without password")
	}
	input["password"] = "new-password"
	save()
	check("new-password")
	if err := db.Model(&model.Server{}).Where("id = ?", 1).Update("encrypted_password", "invalid").Error; err != nil {
		t.Fatal(err)
	}
	w := requestJSON(router, http.MethodPost, "/api/servers/1/connect", nil)
	if w.Code != 422 || !strings.Contains(w.Body.String(), "credential_unavailable") {
		t.Fatal(w.Code, w.Body)
	}
}
