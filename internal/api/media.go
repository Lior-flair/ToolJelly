package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const maxMediaBytes int64 = 500 * 1024 * 1024

var mediaExtensions = map[string]bool{
	".mp3": true, ".mp4": true, ".wav": true, ".m4a": true, ".aac": true,
	".flac": true, ".ogg": true, ".opus": true, ".wma": true, ".mkv": true,
	".mov": true, ".avi": true, ".webm": true, ".mpeg": true, ".mpg": true,
	".m4v": true, ".wmv": true, ".3gp": true, ".aiff": true, ".aif": true,
}

func mediaDependencies() (string, []string) {
	whisper, whisperErr := exec.LookPath("whisper")
	_, ffmpegErr := exec.LookPath("ffmpeg")
	missing := []string{}
	if whisperErr != nil {
		missing = append(missing, "Whisper")
	}
	if ffmpegErr != nil {
		missing = append(missing, "FFmpeg")
	}
	return whisper, missing
}

func (a *API) mediaStatus(c *gin.Context) {
	_, missing, directory := a.mediaRuntime()
	a.mediaEnv.Lock()
	install := a.mediaEnv.state
	a.mediaEnv.Unlock()
	c.JSON(http.StatusOK, gin.H{"ready": len(missing) == 0, "missing": missing, "maxBytes": maxMediaBytes, "directory": directory, "install": install, "canInstall": a.canInstallMedia()})
}

func (a *API) transcribeMedia(c *gin.Context) {
	// Limit CPU/memory consumption to one recognition process at a time.
	if !a.transcriptionMu.TryLock() {
		fail(c, http.StatusConflict, "已有音视频正在转写，请稍后重试")
		return
	}
	background := false
	defer func() {
		if !background {
			a.transcriptionMu.Unlock()
		}
	}()
	whisper, missing, _ := a.mediaRuntime()
	if len(missing) != 0 {
		fail(c, http.StatusServiceUnavailable, "请先安装 "+strings.Join(missing, "、")+"，或在本地环境中添加本机环境")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxMediaBytes+1024*1024)
	if err := c.Request.ParseMultipartForm(8 * 1024 * 1024); err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			fail(c, http.StatusRequestEntityTooLarge, "文件不得超过 500 MB")
		} else {
			fail(c, http.StatusBadRequest, "无法读取上传文件")
		}
		if c.Request.MultipartForm != nil {
			_ = c.Request.MultipartForm.RemoveAll()
		}
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	header, err := c.FormFile("file")
	if err != nil {
		fail(c, http.StatusBadRequest, "请选择音视频文件")
		return
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if !mediaExtensions[ext] {
		fail(c, http.StatusBadRequest, "不支持的音视频格式")
		return
	}
	if header.Size == 0 || header.Size > maxMediaBytes {
		fail(c, http.StatusBadRequest, "文件须非空且不超过 500 MB")
		return
	}
	language := c.PostForm("language")
	if language == "" {
		language = "auto"
	}
	if language != "auto" && language != "zh" && language != "en" && language != "ja" && language != "ko" {
		fail(c, http.StatusBadRequest, "不支持的识别语言")
		return
	}
	model := c.PostForm("model")
	if model == "" {
		model = "base"
	}
	if model != "tiny" && model != "base" && model != "small" && model != "medium" {
		fail(c, http.StatusBadRequest, "不支持的识别模型")
		return
	}
	directory, err := os.MkdirTemp("", "zero-devops-media-")
	if err != nil {
		fail(c, http.StatusInternalServerError, "无法创建转写工作目录")
		return
	}
	defer func() {
		if !background {
			_ = os.RemoveAll(directory)
		}
	}()
	// Never use a client-supplied path or filename as a command argument.
	input := filepath.Join(directory, "media"+ext)
	if err := c.SaveUploadedFile(header, input); err != nil {
		fail(c, http.StatusInternalServerError, "无法保存音视频文件")
		return
	}
	if c.Query("async") == "true" {
		if a.startMediaTask(c, whisper, directory, input, header.Filename, header.Size, language, model) {
			background = true
		}
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Hour)
	defer cancel()
	args := []string{input, "--model", model, "--task", "transcribe", "--output_dir", directory, "--output_format", "txt", "--fp16", "False", "--verbose", "False", "--device", "cpu", "--threads", "4"}
	if language != "auto" {
		args = append(args, "--language", language)
	}
	command := exec.CommandContext(ctx, whisper, args...)
	command.Env = mediaCommandEnv(whisper)
	configureHiddenProcess(command)
	configureProcessCancellation(command)
	command.Stdout = io.Discard
	command.Stderr = io.Discard
	if err := command.Run(); err != nil {
		if ctx.Err() != nil {
			fail(c, http.StatusRequestTimeout, "转写已取消或超过两小时，请缩短音视频后重试")
		} else {
			fail(c, http.StatusUnprocessableEntity, "转写失败：请检查文件是否包含有效音轨、FFmpeg 是否可用，以及首次运行时模型能否下载。详情可在终端运行 whisper 检查。")
		}
		return
	}
	output, err := os.Open(filepath.Join(directory, "media.txt"))
	if err != nil {
		fail(c, http.StatusInternalServerError, "未生成转写结果")
		return
	}
	defer output.Close()
	content, err := io.ReadAll(io.LimitReader(output, 10*1024*1024+1))
	if err != nil || len(content) > 10*1024*1024 {
		fail(c, http.StatusInternalServerError, "转写结果读取失败或过大")
		return
	}
	c.JSON(http.StatusOK, gin.H{"text": strings.TrimSpace(string(content)), "filename": header.Filename})
}
