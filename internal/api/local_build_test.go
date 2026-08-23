package api

import (
	"archive/zip"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPrepareLocalArtifactsExtractsPrebuiltZIP(t *testing.T) {
	task := t.TempDir()
	archivePath := filepath.Join(task, "site.zip")
	createTestZIP(t, archivePath, map[string]string{
		"site/index.html":    "<title>Example</title>",
		"site/assets/app.js": "console.log('ok')",
	})
	info, err := os.Stat(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	session := &uploadSession{Directory: task, Files: []stagedArtifact{{
		RelativePath: "site.zip", LocalPath: archivePath, Size: info.Size(),
	}}}
	var events []taskEvent
	artifacts, err := prepareLocalArtifacts(context.Background(), session, "auto", func(event taskEvent) { events = append(events, event) })
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 2 {
		t.Fatalf("got %d artifacts, want 2", len(artifacts))
	}
	for _, artifact := range artifacts {
		if artifact.RelativePath == "site.zip" {
			t.Fatal("source ZIP must not be returned as a remote artifact")
		}
	}
	var sawProgress bool
	for _, event := range events {
		if event.Type == "progress" && event.Stage == "unzip" && event.Current == event.Total && event.Total == 2 && event.LoadedBytes == event.TotalBytes {
			sawProgress = true
		}
	}
	if !sawProgress {
		t.Fatalf("expected final unzip progress event, got %#v", events)
	}
}

func TestPrepareLocalArtifactsCanPublishPrebuiltOutput(t *testing.T) {
	task := t.TempDir()
	archivePath := filepath.Join(task, "site.zip")
	createTestZIP(t, archivePath, map[string]string{
		"site/package.json":    `{"scripts":{"build":"must-not-run"}}`,
		"site/dist/index.html": "<title>Prebuilt</title>",
	})
	info, _ := os.Stat(archivePath)
	session := &uploadSession{Directory: task, Files: []stagedArtifact{{RelativePath: "site.zip", LocalPath: archivePath, Size: info.Size()}}}
	artifacts, err := prepareLocalArtifacts(context.Background(), session, "prebuilt", func(taskEvent) {})
	if err != nil {
		t.Fatal(err)
	}
	if len(artifacts) != 1 || artifacts[0].RelativePath != "index.html" {
		t.Fatalf("unexpected prebuilt artifacts: %#v", artifacts)
	}
}

func TestRunCommandStreamingCancellationStopsCommand(t *testing.T) {
	if os.Getenv("ZDS_CANCEL_HELPER") == "1" {
		select {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := runCommandStreaming(ctx, t.TempDir(), append(os.Environ(), "ZDS_CANCEL_HELPER=1"), func(taskEvent) {}, "cancel helper", os.Args[0], "-test.run=TestRunCommandStreamingCancellationStopsCommand")
	if err == nil {
		t.Fatal("expected cancelled command to fail")
	}
}

func TestClearNPMCacheRecreatesEmptyDirectory(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "npm-cache")
	if err := os.MkdirAll(filepath.Join(cache, "content"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "content", "item"), []byte("cached"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := clearNPMCache(cache); err != nil {
		t.Fatal(err)
	}
	info, files, err := inspectNPMCache(cache)
	if err != nil || info.SizeBytes != 0 || len(files) != 0 {
		t.Fatalf("cache was not cleared: info=%+v files=%d err=%v", info, len(files), err)
	}
}

func TestRunCommandStreamingReportsOutput(t *testing.T) {
	if os.Getenv("ZDS_COMMAND_HELPER") == "1" {
		fmt.Println("hello from stdout")
		_, _ = fmt.Fprintln(os.Stderr, "hello from stderr")
		return
	}
	var events []taskEvent
	output, err := runCommandStreaming(
		context.Background(), t.TempDir(), append(os.Environ(), "ZDS_COMMAND_HELPER=1"),
		func(event taskEvent) { events = append(events, event) },
		"test helper", os.Args[0], "-test.run=TestRunCommandStreamingReportsOutput",
	)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output, "hello from stdout") || !strings.Contains(output, "hello from stderr") {
		t.Fatalf("expected combined streamed output, got %q", output)
	}
	var started, stdout, stderr, exited bool
	for _, event := range events {
		switch {
		case event.Type == "command_start":
			started = true
		case event.Type == "command_output" && event.Stream == "stdout":
			stdout = true
		case event.Type == "command_output" && event.Stream == "stderr":
			stderr = true
		case event.Type == "command_exit" && event.ExitCode != nil && *event.ExitCode == 0:
			exited = true
		}
	}
	if !started || !stdout || !stderr || !exited {
		t.Fatalf("missing streamed command events: %#v", events)
	}
}

func TestRunCommandStreamingReportsHeartbeatAndFailure(t *testing.T) {
	if os.Getenv("ZDS_SLOW_FAILURE_HELPER") == "1" {
		time.Sleep(120 * time.Millisecond)
		os.Exit(23)
	}
	previous := commandHeartbeatInterval
	commandHeartbeatInterval = 20 * time.Millisecond
	defer func() { commandHeartbeatInterval = previous }()
	var events []taskEvent
	_, err := runCommandStreaming(context.Background(), t.TempDir(), append(os.Environ(), "ZDS_SLOW_FAILURE_HELPER=1"), func(event taskEvent) {
		events = append(events, event)
	}, "slow failing helper", os.Args[0], "-test.run=TestRunCommandStreamingReportsHeartbeatAndFailure")
	if err == nil {
		t.Fatal("expected helper failure")
	}
	var heartbeat, failedExit bool
	for _, event := range events {
		heartbeat = heartbeat || event.Type == "heartbeat"
		failedExit = failedExit || event.Type == "command_exit" && event.ExitCode != nil && *event.ExitCode != 0
	}
	if !heartbeat || !failedExit {
		t.Fatalf("expected heartbeat and failed exit events: %#v", events)
	}
}

func TestExtractZIPRejectsTraversal(t *testing.T) {
	task := t.TempDir()
	archivePath := filepath.Join(task, "unsafe.zip")
	createTestZIP(t, archivePath, map[string]string{"../outside.txt": "unsafe"})
	if err := extractZIPSecurely(archivePath, filepath.Join(task, "output")); err == nil {
		t.Fatal("expected traversal ZIP to be rejected")
	}
}

func TestExtractZIPReportsLargeFileBytes(t *testing.T) {
	task := t.TempDir()
	archivePath := filepath.Join(task, "large.zip")
	content := strings.Repeat("large-artifact-block", 512*1024)
	createTestZIP(t, archivePath, map[string]string{"dist/large.js": content})
	var loaded, total int64
	if err := extractZIPSecurelyWithProgress(archivePath, filepath.Join(task, "output"), func(_, _ int64, currentBytes, totalBytes int64, _ string) {
		loaded, total = currentBytes, totalBytes
	}); err != nil {
		t.Fatal(err)
	}
	if loaded != int64(len(content)) || total != int64(len(content)) {
		t.Fatalf("large ZIP byte progress mismatch: %d/%d", loaded, total)
	}
}

func TestExtractZIPHandlesManySmallFiles(t *testing.T) {
	task := t.TempDir()
	archivePath := filepath.Join(task, "many.zip")
	files := make(map[string]string, 2500)
	for index := 0; index < 2500; index++ {
		files[fmt.Sprintf("dist/chunks/%04d.js", index)] = "x"
	}
	createTestZIP(t, archivePath, files)
	var current, total int64
	if err := extractZIPSecurelyWithProgress(archivePath, filepath.Join(task, "output"), func(done, count, _, _ int64, _ string) {
		current, total = done, count
	}); err != nil {
		t.Fatal(err)
	}
	if current != 2500 || total != 2500 {
		t.Fatalf("small-file ZIP progress mismatch: %d/%d", current, total)
	}
}

func TestNPMLockValidation(t *testing.T) {
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "package-lock.json"), []byte(`{"lockfileVersion":3}`), 0600); err != nil {
		t.Fatal(err)
	}
	if !hasUsableNPMLock(project) {
		t.Fatal("valid package-lock.json was rejected")
	}
	if err := os.WriteFile(filepath.Join(project, "package-lock.json"), []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if hasUsableNPMLock(project) {
		t.Fatal("package-lock.json without lockfileVersion was accepted")
	}
}

func TestNPMLockUsageErrorDetection(t *testing.T) {
	output := "npm error code EUSAGE\nThe `npm ci` command can only install with an existing package-lock.json"
	if !isNPMLockUsageError(output) {
		t.Fatal("expected npm lock usage failure to enable fallback")
	}
	if isNPMLockUsageError("npm error code E401") {
		t.Fatal("authentication errors must not enable npm install fallback")
	}
}

func createTestZIP(t *testing.T, destination string, files map[string]string) {
	t.Helper()
	output, err := os.Create(destination)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(output)
	for name, content := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
}
