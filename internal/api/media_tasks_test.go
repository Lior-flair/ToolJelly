package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"zero-devops-shell/internal/db"
	"zero-devops-shell/internal/model"
)

func TestWhisperSegmentParsing(t *testing.T) {
	for _, tc := range []struct {
		line, text string
		seconds    float64
	}{
		{"[00:01.200 --> 00:03.500] 你好，欢迎使用。", "你好，欢迎使用。", 3.5},
		{"[01:02:03.000 --> 01:02:05.250] English text", "English text", 3725.25},
	} {
		seconds, text, ok := parseWhisperSegment(tc.line)
		if !ok || seconds != tc.seconds || text != tc.text {
			t.Fatalf("parse(%q) = %v %q %v", tc.line, seconds, text, ok)
		}
	}
	for _, line := range []string{"Detecting language", "[invalid --> 00:05.000] ignored", "[00:00.000 --> 05] invalid"} {
		if _, _, ok := parseWhisperSegment(line); ok {
			t.Fatalf("accepted %q", line)
		}
	}
}

func TestMediaTaskHistoryAndCancellation(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "tasks.db")
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := database.DB()
	defer sqlDB.Close()
	task := model.MediaTask{Filename: "会议.mp3", Status: "recognizing", Progress: 42, Duration: 100, RecognizedSeconds: 42, Text: "已经识别出的部分文字"}
	if err := database.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	cancelled := false
	a := &API{DB: database, mediaTaskCancels: map[uint]func(){task.ID: func() { cancelled = true }}}
	r := gin.New()
	r.GET("/tasks", a.listMediaTasks)
	r.GET("/tasks/:taskId", a.getMediaTask)
	r.POST("/tasks/:taskId/cancel", a.cancelMediaTask)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/tasks", nil))
	var list []model.MediaTask
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || len(list) != 1 || list[0].Text != "" || list[0].Progress != 42 {
		t.Fatalf("unexpected history: %s", w.Body)
	}
	response := requestJSON(r, http.MethodGet, "/tasks/1", "", nil)
	var detail model.MediaTask
	_ = json.Unmarshal(response.Body.Bytes(), &detail)
	if detail.Text != task.Text || detail.RecognizedSeconds != 42 {
		t.Fatalf("partial text was lost: %s", response.Body)
	}
	if response := requestJSON(r, http.MethodPost, "/tasks/1/cancel", "", nil); response.Code != http.StatusAccepted || !cancelled {
		t.Fatal("active task was not cancelled")
	}
	if response := requestJSON(r, http.MethodGet, "/tasks/9999", "", nil); response.Code != http.StatusNotFound {
		t.Fatalf("missing task status = %d", response.Code)
	}

	// A restart must keep partial text but must not leave a permanently running record.
	reopened, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	reopenedSQL, _ := reopened.DB()
	defer reopenedSQL.Close()
	var saved model.MediaTask
	if err := reopened.First(&saved, task.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Status != "error" || saved.Text != task.Text || saved.Progress != 42 {
		t.Fatalf("invalid recovery: %+v", saved)
	}
}
