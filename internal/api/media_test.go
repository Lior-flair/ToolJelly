package api

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gin-gonic/gin"
)

func fakeMediaDependencies(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"whisper", "ffmpeg"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("unused"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

func TestMediaMissingDependencies(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, missing := mediaDependencies()
	if len(missing) != 2 {
		t.Fatalf("missing = %v", missing)
	}
	a := &API{}
	r := gin.New()
	r.POST("/transcribe", a.transcribeMedia)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/transcribe", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d: %s", w.Code, w.Body)
	}
}

func TestMediaRejectsBusy(t *testing.T) {
	a := &API{}
	a.transcriptionMu.Lock()
	defer a.transcriptionMu.Unlock()
	r := gin.New()
	r.POST("/transcribe", a.transcribeMedia)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/transcribe", nil))
	if w.Code != http.StatusConflict {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestMediaInvalidUploads(t *testing.T) {
	fakeMediaDependencies(t)
	a := &API{}
	r := gin.New()
	r.POST("/transcribe", a.transcribeMedia)
	for _, tc := range []struct{ name, filename, content, language, model string }{
		{"unsupported", "file.exe", "audio", "auto", "base"},
		{"empty", "file.mp3", "", "auto", "base"},
		{"language", "file.MP4", "audio", "--help", "base"},
		{"model", "file.mp3", "audio", "zh", "../../model"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			part, err := writer.CreateFormFile("file", tc.filename)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = part.Write([]byte(tc.content))
			_ = writer.WriteField("language", tc.language)
			_ = writer.WriteField("model", tc.model)
			_ = writer.Close()
			req := httptest.NewRequest(http.MethodPost, "/transcribe", &body)
			req.Header.Set("Content-Type", writer.FormDataContentType())
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d: %s", w.Code, w.Body)
			}
		})
	}
}
