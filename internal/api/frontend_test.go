package api

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zero-devops-shell/internal/frontend"
)

func TestLegacyQrcodeURLLoadsVueWorkspace(t *testing.T) {
	dist, err := fs.Sub(frontend.Files, "dist")
	if err != nil {
		t.Fatal(err)
	}
	app := New(nil, nil, nil)
	app.Static = http.FS(dist)
	router := app.Router()
	page := httptest.NewRecorder()
	router.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/tools/qrcode/index.html", nil))
	if page.Code != http.StatusOK || page.Header().Get("Location") != "" {
		t.Fatalf("QR page: status=%d redirect=%q", page.Code, page.Header().Get("Location"))
	}
	if !strings.Contains(page.Body.String(), `id="app"`) || strings.Contains(page.Body.String(), "jquery") {
		t.Fatal("expected Vue workspace at the legacy QR address")
	}
	home := httptest.NewRecorder()
	router.ServeHTTP(home, httptest.NewRequest(http.MethodGet, "/", nil))
	if home.Code != http.StatusOK || !strings.Contains(home.Body.String(), `id="app"`) {
		t.Fatal("homepage no longer loads")
	}
}
