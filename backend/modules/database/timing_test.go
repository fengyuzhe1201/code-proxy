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
	rows, _, err := next.ListLogs(10, 0, LogFilter{})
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

func TestUsageAndLogFilters(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.LogRequest(RequestLog{Model: "old", DurationMs: 12000})
	if _, err = db.conn.Exec("UPDATE request_logs SET created_at=datetime('now','-4 days')"); err != nil {
		t.Fatal(err)
	}
	db.LogRequest(RequestLog{Model: "Ab%_1", InputTokens: 3, OutputTokens: 2, ApiKeyID: "a", DurationMs: 10000, EstimatedCost: 2})
	db.LogRequest(RequestLog{Model: "AbX_1", InputTokens: 4, OutputTokens: 3, ApiKeyID: "b", DurationMs: 9999, EstimatedCost: 1})
	for _, f := range []LogFilter{{Period: "24h", Slow: true}, {Query: "ab%_"}, {KeyID: "a"}} {
		rows, n, err := db.ListLogs(1, 0, f)
		if err != nil || n != 1 || len(rows) != 1 || rows[0].Model != "Ab%_1" {
			t.Fatal(f, rows, n, err)
		}
	}
	stats := db.GetStatsForPeriod("24h")
	if stats["total_input_tokens"] != int64(7) || stats["total_output_tokens"] != int64(5) {
		t.Fatal(stats)
	}
	if len(stats["recent_requests"].([]map[string]any)) != 2 || stats["estimated_cost"] != 3.0 {
		t.Fatal(stats)
	}
}

func TestRequestPages(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "pages.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i := 0; i < 53; i++ {
		db.LogRequest(RequestLog{Model: "demo"})
	}
	if _, err := db.conn.Exec("UPDATE request_logs SET created_at=datetime('now','-2 days') WHERE id<=19"); err != nil {
		t.Fatal(err)
	}
	summary := db.UsageSummary("24h")
	if summary["total_requests"] != 34 || summary["recent_requests"] != nil {
		t.Fatal("unexpected summary")
	}
	for _, limit := range []int{10, 20, 50} {
		for offset := 0; offset < 34; offset += limit {
			rows, total, err := db.ListLogs(limit, offset, LogFilter{Period: "24h"})
			if err != nil || total != 34 || len(rows) != min(limit, 34-offset) {
				t.Fatal(limit, offset, total, err)
			}
			for i, l := range rows {
				if l.ID != int64(53-offset-i) {
					t.Fatal("unexpected order", limit, offset, i, l.ID)
				}
			}
		}
	}
}
