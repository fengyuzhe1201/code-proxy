package database

import (
	"context"
	"path/filepath"
	"testing"
)

func TestAuthDuringLogWrite(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	k, err := db.CreateApiKey("test")
	if err != nil {
		t.Fatal(err)
	}
	writer, err := db.conn.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if _, err = writer.ExecContext(context.Background(), "BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	defer writer.ExecContext(context.Background(), "ROLLBACK")
	if info, ok := db.GetApiKeyInfo(k.Key); !ok || info.ID != k.ID {
		t.Fatal("valid key rejected while writer holds lock")
	}
	var timeout int
	if err = db.conn.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 5000 {
		t.Fatal(timeout, err)
	}
}
