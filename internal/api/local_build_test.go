package api

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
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
	artifacts, err := prepareLocalArtifacts(session, func(string, string, string) {})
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
}

func TestExtractZIPRejectsTraversal(t *testing.T) {
	task := t.TempDir()
	archivePath := filepath.Join(task, "unsafe.zip")
	createTestZIP(t, archivePath, map[string]string{"../outside.txt": "unsafe"})
	if err := extractZIPSecurely(archivePath, filepath.Join(task, "output")); err == nil {
		t.Fatal("expected traversal ZIP to be rejected")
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
