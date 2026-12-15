package main

import (
	"database/sql"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"syscall"

	_ "github.com/mattn/go-sqlite3"
)

const (
	migrationFailed = 10
	occupied        = 11
	missingKey      = 12
	busy            = 13
	overridden      = 14
)
const databaseName = "zero-devops.db"

// A live SQLite connection prevents an exclusive Windows file handle.
func exclusive(path string) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

func copyLocked(src *os.File, dest string) error {
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, src)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// Recover any WAL on the private copy, never on the original.
func checkSnapshot(path string) bool {
	u := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(path), RawQuery: "mode=rw"}
	db, err := sql.Open("sqlite3", u.String())
	if err != nil {
		return false
	}
	defer db.Close()
	var result string
	if err = db.QueryRow("PRAGMA quick_check").Scan(&result); err != nil || result != "ok" {
		return false
	}
	return db.QueryRow("PRAGMA journal_mode=DELETE").Scan(&result) == nil && result == "delete"
}

func migrate(from, to string) int {
	if !filepath.IsAbs(from) || !filepath.IsAbs(to) {
		return migrationFailed
	}
	dst, err := os.Stat(to)
	if err != nil || !dst.IsDir() {
		return migrationFailed
	}
	if override := os.Getenv("ZDS_DATA_DIR"); override != "" {
		info, err := os.Stat(override)
		if err != nil || !os.SameFile(info, dst) {
			return overridden
		}
		return 0
	}
	old, err := os.Stat(from)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil || !old.IsDir() {
		return migrationFailed
	}
	if os.SameFile(old, dst) {
		return 0
	}
	db, err := exclusive(filepath.Join(from, databaseName))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		return busy
	}
	defer db.Close()
	for _, name := range []string{databaseName, "master.key", databaseName + "-wal", databaseName + "-shm", databaseName + "-journal"} {
		if _, err := os.Lstat(filepath.Join(to, name)); !os.IsNotExist(err) {
			return occupied
		}
	}
	stage, err := os.MkdirTemp(to, ".zds-migrate-")
	if err != nil {
		return migrationFailed
	}
	defer os.RemoveAll(stage)
	temp := filepath.Join(stage, databaseName)
	if copyLocked(db, temp) != nil {
		return migrationFailed
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		f, err := exclusive(filepath.Join(from, databaseName+suffix))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return busy
		}
		defer f.Close()
		if copyLocked(f, temp+suffix) != nil {
			return migrationFailed
		}
	}
	if !checkSnapshot(temp) {
		return migrationFailed
	}
	key, err := exclusive(filepath.Join(from, "master.key"))
	if err == nil {
		defer key.Close()
		stat, err := key.Stat()
		if err != nil || stat.Size() != 32 {
			return missingKey
		}
		if copyLocked(key, filepath.Join(stage, "master.key")) != nil {
			return migrationFailed
		}
	} else if !os.IsNotExist(err) || os.Getenv("ZDS_MASTER_KEY") == "" {
		return missingKey
	}

	// MoveFile refuses to replace existing files, including concurrent creations.
	publish := func(name string) error {
		a, err := syscall.UTF16PtrFromString(filepath.Join(stage, name))
		if err != nil {
			return err
		}
		b, err := syscall.UTF16PtrFromString(filepath.Join(to, name))
		if err != nil {
			return err
		}
		return syscall.MoveFile(a, b)
	}
	if key != nil && publish("master.key") != nil {
		return migrationFailed
	}
	if publish(databaseName) != nil {
		if key != nil {
			os.Remove(filepath.Join(to, "master.key"))
		}
		return migrationFailed
	}
	return 0
}
