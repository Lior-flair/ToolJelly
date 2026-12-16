package api

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/gin-gonic/gin"
	"zero-devops-shell/internal/model"
)

func (a *API) buildTool(c *gin.Context) {
	id, ok := uintParam(c, "projectId")
	if !ok {
		return
	}
	var input struct{ Engine, Environment, Entry string }
	var project model.AnalysisProject
	if c.ShouldBindJSON(&input) != nil || !validEnvironment(input.Environment) || (input.Engine != "go" && input.Engine != "node") || a.DB.First(&project, id).Error != nil || project.Kind != "tool" {
		fail(c, 400, "invalid project")
		return
	}
	profile, configured := project.Profiles[input.Environment]
	if !configured {
		profile = model.BuildProfile{Manager: "npm", Script: "build", Install: "auto", Output: "dist"}
	}
	task, err := os.MkdirTemp("", "tooljelly-build-")
	if err != nil {
		fail(c, 500, err.Error())
		return
	}
	defer cleanupUploadDirectory(task)
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Minute)
	defer cancel()
	src := filepath.Join(task, "source")
	sub := project.Frontend
	if input.Engine == "go" {
		sub = ""
		profile.Output = "bin"
	}
	root, ok := projectDir(project.Root, sub)
	if !ok || filepath.Clean(profile.Output) == "." {
		fail(c, 400, "invalid build profile")
		return
	}
	if err := snapshotProject(ctx, root, src, true, profile); err != nil {
		fail(c, 400, err.Error())
		return
	}
	report := func(taskEvent) {}
	if input.Engine == "go" {
		entry, ok := projectDir(src, input.Entry)
		if !ok {
			fail(c, 400, "invalid build output path")
			return
		}
		name := "tool"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		output := filepath.Join(task, name)
		_, err = runCommandStreaming(ctx, entry, os.Environ(), report, "go build", "go", "build", "-o", output, ".")
		if err != nil {
			fail(c, 400, "Go build failed: "+err.Error())
			return
		}
		c.FileAttachment(output, name)
		return
	}
	if err := buildRegistered(ctx, task, src, profile, report); err != nil {
		fail(c, 400, err.Error())
		return
	}
	output, ok := projectDir(src, profile.Output)
	if !ok {
		fail(c, 400, "invalid build output path")
		return
	}
	dest := filepath.Join(task, "artifacts")
	if err := snapshotProject(ctx, output, dest, false, profile); err != nil {
		fail(c, 400, err.Error())
		return
	}
	archive := filepath.Join(task, "tool.zip")
	if err := archiveTool(dest, archive); err != nil {
		fail(c, 500, err.Error())
		return
	}
	c.FileAttachment(archive, "tool.zip")
}

func archiveTool(root, archive string) error {
	files, err := collectLocalArtifacts(root)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return os.ErrNotExist
	}
	f, err := os.Create(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	writer := zip.NewWriter(f)
	for _, file := range files {
		target, err := writer.Create(file.RelativePath)
		if err != nil {
			return err
		}
		input, err := os.Open(file.LocalPath)
		if err != nil {
			return err
		}
		_, err = io.Copy(target, input)
		input.Close()
		if err != nil {
			return err
		}
	}
	return writer.Close()
}
