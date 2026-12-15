package api

import (
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalTool(t *testing.T) {
	r := gin.New()
	r.GET("/", localTool, func(c *gin.Context) { c.Status(204) })
	for _, tc := range []struct {
		remote, host, origin string
		status               int
	}{
		{"127.0.0.1:1234", "127.0.0.1:5678", "http://127.0.0.1:5678", 204},
		{"[::1]:1234", "localhost:5678", "", 204},
		{"192.0.2.1:1234", "localhost:5678", "", 403},
		{"127.0.0.1:1234", "localhost:5678", "http://example.com", 403},
		{"127.0.0.1:1234", "example.com", "", 403},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = tc.remote
		req.Host = tc.host
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("%+v got %d", tc, w.Code)
		}
	}
}

func requestJSON(handler http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	var payload bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&payload).Encode(body)
	}
	request := httptest.NewRequest(method, path, &payload)
	request.Header.Set("Content-Type", "application/json")
	request.RemoteAddr = "127.0.0.1:12345"
	request.Host = "127.0.0.1:8080"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
