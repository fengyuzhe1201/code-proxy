package database

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestTimingRoundTrip(t *testing.T) {
	open := func() *DB {
		db, err := Open(filepath.Join(t.TempDir(), "test.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db := open()
	db.LogRequest(RequestLog{Provider: "codex-cli", Model: "demo", FirstTextMs: 30, DurationMs: 60, AcquireMs: 1, Worker: "reused"})
	data, err := db.Export(true)
	if err != nil {
		t.Fatal(err)
	}
	next := open()
	if _, err := next.Import(data, "merge"); err != nil {
		t.Fatal(err)
	}
	rows, _, err := next.ListLogs(10, 0)
	if err != nil || len(rows) != 1 || rows[0].Worker != "reused" || rows[0].AcquireMs != 1 || rows[0].FirstTextMs != 30 || rows[0].DurationMs != 60 {
		t.Fatal(rows, err)
	}
}

func TestWorkerSubMillisecond(t *testing.T) {
	data, err := json.Marshal(RequestLog{Worker: "reused"})
	if err != nil || !strings.Contains(string(data), `"acquire_ms":0`) {
		t.Fatal(string(data), err)
	}
}
