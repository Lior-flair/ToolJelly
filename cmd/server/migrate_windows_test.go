package main

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestMigration(t *testing.T) {
	t.Setenv("ZDS_DATA_DIR", "")
	t.Setenv("ZDS_MASTER_KEY", "")
	from, to := t.TempDir(), filepath.Join(t.TempDir(), "数据库 A")
	if err := os.Mkdir(to, 0700); err != nil {
		t.Fatal(err)
	}
	if migrate(from, to) != 0 {
		t.Fatal("fresh install")
	}
	source := filepath.Join(from, databaseName)
	db, err := sql.Open("sqlite3", source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("CREATE TABLE items(s TEXT); INSERT INTO items VALUES ('测试')"); err != nil {
		t.Fatal(err)
	}
	if n := migrate(from, to); n != busy {
		t.Fatalf("open database: %d", n)
	}
	db.Close()
	if n := migrate(from, to); n != missingKey {
		t.Fatalf("missing key: %d", n)
	}
	key := bytes.Repeat([]byte{7}, 32)
	if err = os.WriteFile(filepath.Join(from, "master.key"), key, 0600); err != nil {
		t.Fatal(err)
	}
	if n := migrate(from, to); n != 0 {
		t.Fatalf("migration: %d", n)
	}
	if n := migrate(from, to); n != occupied {
		t.Fatalf("overwrite: %d", n)
	}
	for _, dir := range []string{from, to} {
		if data, err := os.ReadFile(filepath.Join(dir, "master.key")); err != nil || !bytes.Equal(data, key) {
			t.Fatal("key mismatch")
		}
		conn, err := sql.Open("sqlite3", filepath.Join(dir, databaseName))
		if err != nil {
			t.Fatal(err)
		}
		var s string
		err = conn.QueryRow("SELECT s FROM items").Scan(&s)
		conn.Close()
		if err != nil || s != "测试" {
			t.Fatal("data mismatch", err)
		}
	}
	if migrate(from, from) != 0 {
		t.Fatal("same directory")
	}
}

func TestMigrationRecoversWAL(t *testing.T) {
	t.Setenv("ZDS_DATA_DIR", "")
	src, dst := t.TempDir(), t.TempDir()
	live := filepath.Join(t.TempDir(), databaseName)
	db, err := sql.Open("sqlite3", live)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("PRAGMA journal_mode=WAL; CREATE TABLE items(n INTEGER); INSERT INTO items VALUES(42)"); err != nil {
		t.Fatal(err)
	}
	// Snapshot an idle writer without closing its last connection and checkpointing.
	for _, suffix := range []string{"", "-wal"} {
		b, err := os.ReadFile(live + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(src, databaseName+suffix), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.WriteFile(filepath.Join(src, "master.key"), bytes.Repeat([]byte{1}, 32), 0600); err != nil {
		t.Fatal(err)
	}
	if n := migrate(src, dst); n != 0 {
		t.Fatalf("migrate WAL: %d", n)
	}
	result, err := sql.Open("sqlite3", filepath.Join(dst, databaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer result.Close()
	var n int
	if err = result.QueryRow("SELECT n FROM items").Scan(&n); err != nil || n != 42 {
		t.Fatal(n, err)
	}
}
