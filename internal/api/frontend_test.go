package api

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"zero-devops-shell/internal/frontend"
)

func TestEmbeddedQrcodePageDoesNotRedirectToHome(t *testing.T) {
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
	if !strings.Contains(page.Body.String(), `id="container"`) || strings.Contains(page.Body.String(), `id="app"`) {
		t.Fatal("expected the QR tool, not the Vue homepage")
	}
	if !strings.Contains(page.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("unexpected content type: %s", page.Header().Get("Content-Type"))
	}
	for _, name := range []string{"jquery.min.js", "jquery-qrcode-0.18.0.min.js", "scripts.js", "styles.css", "dummy.png"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/tools/qrcode/"+name, nil))
		if response.Code != http.StatusOK || strings.Contains(response.Header().Get("Content-Type"), "text/html") {
			t.Errorf("QR asset %s: status=%d type=%s", name, response.Code, response.Header().Get("Content-Type"))
		}
	}
	home := httptest.NewRecorder()
	router.ServeHTTP(home, httptest.NewRequest(http.MethodGet, "/", nil))
	if home.Code != http.StatusOK || !strings.Contains(home.Body.String(), `id="app"`) {
		t.Fatal("homepage no longer loads")
	}
}
