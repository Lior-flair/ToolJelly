package api

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceScannerFindsAPIsRoutesPagesAndComments(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node.js is not available")
	}
	task := t.TempDir()
	source := filepath.Join(t.TempDir(), "本地 source")
	if err := os.MkdirAll(filepath.Join(source, "src", "views"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "src", "router"), 0700); err != nil {
		t.Fatal(err)
	}
	page := `<script setup lang="ts">
import { listUsers } from '../api/users'
// import OldPanel from './OldPanel.vue'
fetch('/api/profile')
// axios.delete('/api/users/old')
hasRole('admin')
isFeatureEnabled('new-users')
</script>
<template><button v-permission="'user:create'">新增</button></template>`
	if err := os.WriteFile(filepath.Join(source, "src", "views", "Users.vue"), []byte(page), 0600); err != nil {
		t.Fatal(err)
	}
	router := `export default [{ path: '/users', component: () => import('../views/Users.vue') }]`
	if err := os.WriteFile(filepath.Join(source, "src", "router", "index.ts"), []byte(router), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "package.json"), []byte(`{"scripts":{"postinstall":"exit 99"}}`), 0600); err != nil {
		t.Fatal(err)
	}

	result, err := executeSourceScanner(context.Background(), task, source)
	if err != nil {
		t.Fatal(err)
	}
	cleanupUploadDirectory(task)
	content, readErr := os.ReadFile(filepath.Join(source, "src", "views", "Users.vue"))
	if readErr != nil || string(content) != page {
		t.Fatal("local source changed after cleanup", readErr)
	}
	entries, readErr := os.ReadDir(source)
	if readErr != nil || len(entries) != 2 {
		t.Fatal("unexpected files in local source", entries, readErr)
	}
	if len(result.Units) != 2 || len(result.Usages) != 2 || len(result.Routes) != 1 || len(result.Permissions) != 3 || len(result.Dependencies) != 2 {
		t.Fatalf("unexpected scanner result: units=%d usages=%d routes=%d permissions=%d dependencies=%d warnings=%v", len(result.Units), len(result.Usages), len(result.Routes), len(result.Permissions), len(result.Dependencies), result.Warnings)
	}
	var sawActive, sawCommented bool
	for _, usage := range result.Usages {
		sawActive = sawActive || usage.Path == "/api/profile" && usage.Status == "active"
		sawCommented = sawCommented || usage.Path == "/api/users/old" && usage.Status == "commented"
	}
	if !sawActive || !sawCommented {
		t.Fatalf("active/commented usage classification failed: %#v", result.Usages)
	}
	var commentedDependency bool
	for _, dependency := range result.Dependencies {
		commentedDependency = commentedDependency || dependency.Status == "commented" && strings.Contains(dependency.To, "OldPanel")
	}
	if !commentedDependency {
		t.Fatalf("commented component dependency was not retained: %#v", result.Dependencies)
	}
}
