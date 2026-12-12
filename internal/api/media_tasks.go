package api

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"zero-devops-shell/internal/model"
)

func (a *API) listMediaTasks(c *gin.Context) {
	tasks := []model.MediaTask{}
	if err := a.DB.Omit("text").Order("created_at DESC, id DESC").Limit(100).Find(&tasks).Error; err != nil {
		fail(c, http.StatusInternalServerError, "无法读取提取记录")
		return
	}
	c.JSON(http.StatusOK, tasks)
}

func (a *API) findMediaTask(c *gin.Context) (model.MediaTask, bool) {
	id, ok := uintParam(c, "taskId")
	if !ok {
		return model.MediaTask{}, false
	}
	var task model.MediaTask
	err := a.DB.First(&task, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusNotFound, "提取记录不存在")
		return task, false
	}
	if err != nil {
		fail(c, http.StatusInternalServerError, "无法读取提取记录")
		return task, false
	}
	return task, true
}

func (a *API) getMediaTask(c *gin.Context) {
	if task, ok := a.findMediaTask(c); ok {
		c.JSON(http.StatusOK, task)
	}
}

func (a *API) cancelMediaTask(c *gin.Context) {
	task, ok := a.findMediaTask(c)
	if !ok {
		return
	}
	a.mediaTaskMu.Lock()
	cancel := a.mediaTaskCancels[task.ID]
	if cancel != nil {
		cancel()
	}
	a.mediaTaskMu.Unlock()
	c.JSON(http.StatusAccepted, gin.H{"cancelled": cancel != nil})
}

func (a *API) startMediaTask(c *gin.Context, whisper, directory, input, filename string, size int64, language, recognitionModel string) bool {
	task := model.MediaTask{Filename: filename, Size: size, Language: language, Model: recognitionModel, Status: "preparing"}
	if err := a.DB.Create(&task).Error; err != nil {
		fail(c, http.StatusInternalServerError, "无法创建提取记录")
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	a.mediaTaskMu.Lock()
	if a.mediaTaskCancels == nil {
		a.mediaTaskCancels = make(map[uint]func())
	}
	a.mediaTaskCancels[task.ID] = cancel
	a.mediaTaskMu.Unlock()
	go func() {
		defer a.transcriptionMu.Unlock()
		defer os.RemoveAll(directory)
		defer cancel()
		defer func() { a.mediaTaskMu.Lock(); delete(a.mediaTaskCancels, task.ID); a.mediaTaskMu.Unlock() }()
		a.runMediaTask(ctx, task, whisper, directory, input)
	}()
	c.JSON(http.StatusAccepted, task)
	return true
}

var whisperSegment = regexp.MustCompile(`^\[([0-9:.]+)\s*-->\s*([0-9:.]+)\]\s*(.*)$`)

func timestampSeconds(value string) (float64, bool) {
	parts := strings.Split(value, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	seconds := 0.0
	for _, part := range parts {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		seconds = seconds*60 + n
	}
	return seconds, true
}

func parseWhisperSegment(line string) (float64, string, bool) {
	match := whisperSegment.FindStringSubmatch(strings.TrimSpace(line))
	if len(match) != 4 {
		return 0, "", false
	}
	end, ok := timestampSeconds(match[2])
	return end, strings.TrimSpace(match[3]), ok
}

var ffmpegDuration = regexp.MustCompile(`Duration:\s*(\d+:\d+:\d+(?:\.\d+)?)`)

func mediaDuration(ctx context.Context, input, whisper string) float64 {
	probeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	// The isolated Windows environment ships FFmpeg without ffprobe.
	ffmpeg := filepath.Join(filepath.Dir(whisper), "ffmpeg.exe")
	if filepath.IsAbs(whisper) && regularFile(ffmpeg) {
		cmd := exec.CommandContext(probeCtx, ffmpeg, "-nostdin", "-hide_banner", "-i", input)
		configureHiddenProcess(cmd)
		configureProcessCancellation(cmd)
		// Probing without an output file exits non-zero after printing metadata.
		output, _ := cmd.CombinedOutput()
		if match := ffmpegDuration.FindSubmatch(output); len(match) == 2 {
			if seconds, ok := timestampSeconds(string(match[1])); ok {
				return seconds
			}
		}
	}
	cmd := exec.CommandContext(probeCtx, "ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", input)
	configureHiddenProcess(cmd)
	configureProcessCancellation(cmd)
	output, err := cmd.Output()
	if err != nil {
		return 0
	}
	duration, err := strconv.ParseFloat(strings.TrimSpace(string(output)), 64)
	if err != nil || duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return 0
	}
	return duration
}

func (a *API) runMediaTask(ctx context.Context, task model.MediaTask, whisper, directory, input string) {
	update := func(values map[string]any) error {
		return a.DB.Model(&model.MediaTask{}).Where("id = ?", task.ID).Updates(values).Error
	}
	failTask := func(message string) {
		status := "error"
		if errors.Is(ctx.Err(), context.Canceled) {
			status = "cancelled"
			message = "已停止提取，识别出的文字已保留。"
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			message = "提取超过两小时，请换用较短的文件重试。"
		}
		_ = update(map[string]any{"status": status, "error": message})
	}
	task.Duration = mediaDuration(ctx, input, whisper)
	if err := update(map[string]any{"duration": task.Duration}); err != nil {
		failTask("无法保存提取进度")
		return
	}
	args := []string{input, "--model", task.Model, "--task", "transcribe", "--output_dir", directory, "--output_format", "txt", "--fp16", "False", "--verbose", "True", "--device", "cpu", "--threads", "4"}
	if task.Language != "auto" {
		args = append(args, "--language", task.Language)
	}
	cmd := exec.CommandContext(ctx, whisper, args...)
	cmd.Env = mediaCommandEnv(whisper)
	configureHiddenProcess(cmd)
	configureProcessCancellation(cmd)
	cmd.Stderr = io.Discard
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		failTask("无法启动提取，请重新尝试。")
		return
	}
	if err := cmd.Start(); err != nil {
		failTask("无法启动语音识别，请检查转写环境后重试。")
		return
	}
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	var scanError error
	for scanner.Scan() {
		end, text, ok := parseWhisperSegment(scanner.Text())
		if !ok {
			continue
		}
		if text != "" {
			if task.Text != "" {
				task.Text += "\n"
			}
			task.Text += text
		}
		if len(task.Text) > 10*1024*1024 {
			scanError = errors.New("result too large")
			break
		}
		task.RecognizedSeconds = math.Max(task.RecognizedSeconds, end)
		if task.Duration > 0 {
			task.Progress = int(math.Min(99, task.RecognizedSeconds/task.Duration*100))
		}
		scanError = update(map[string]any{"text": task.Text, "recognized_seconds": task.RecognizedSeconds, "progress": task.Progress, "status": "recognizing"})
		if scanError != nil {
			break
		}
	}
	if scanError == nil {
		scanError = scanner.Err()
	}
	if scanError != nil {
		_ = cmd.Cancel()
	}
	waitError := cmd.Wait()
	if scanError != nil || waitError != nil || ctx.Err() != nil {
		failTask("提取未完成，请检查文件或选择更短的文件重试。")
		return
	}
	output, err := os.Open(filepath.Join(directory, "media.txt"))
	if err != nil {
		failTask("未能识别文件，请确认文件可以播放且包含讲话声音。")
		return
	}
	defer output.Close()
	content, err := io.ReadAll(io.LimitReader(output, 10*1024*1024+1))
	if err != nil || len(content) > 10*1024*1024 {
		failTask("提取结果过大或读取失败。")
		return
	}
	if err := update(map[string]any{"status": "done", "progress": 100, "text": strings.TrimSpace(string(content)), "recognized_seconds": math.Max(task.RecognizedSeconds, task.Duration), "error": ""}); err != nil {
		failTask("无法保存提取结果，请重试。")
	}
}
