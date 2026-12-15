package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestNewRelease(t *testing.T) {
	for tag, want := range map[string]bool{"v1.10.0": true, "v1.9.1": true, "v1.9.0": false, "v1.8.9": false, "v2.0.0-beta": false, "v01.9.2": false} {
		if (release{Tag: tag}).newer("v1.9.0") != want {
			t.Error(tag)
		}
	}
}
func TestVerifiedDownload(t *testing.T) {
	a := asset{Size: 3, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("abc")))}
	for _, s := range []string{"abc", "abcd", "ab", "xyz"} {
		if (verifiedCopy(io.Discard, bytes.NewBufferString(s), a) == nil) != (s == "abc") {
			t.Error(s)
		}
	}
}
func TestRestoreAfterFailedStart(t *testing.T) {
	dir := t.TempDir()
	exe, next := filepath.Join(dir, "test.exe"), filepath.Join(dir, "next.tmp")
	if err := os.WriteFile(exe, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(next, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if ok, err := replaceAndStart(exe, next); ok || err == nil {
		t.Fatal("expected failure")
	}
	if b, err := os.ReadFile(exe); err != nil || string(b) != "old" {
		t.Fatal("rollback failed")
	}
}
