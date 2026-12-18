package database

import (
	"path/filepath"
	"testing"
)

func TestAccountUsageAndLogs(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "usage.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a, err := db.CreateAccount("openai-api", "Team", "oauth")
	if err != nil {
		t.Fatal(err)
	}
	db.LogRequest(RequestLog{AccountID: a.ID, Model: "demo", InputTokens: 3})
	db.LogRequest(RequestLog{Model: "other"})
	logs, total, err := db.ListLogs(10, 0, LogFilter{AccountID: a.ID})
	if err != nil || total != 1 || len(logs) != 1 || logs[0].Model != "demo" {
		t.Fatal(logs, total, err)
	}
	rows := db.GetAccountUsageForPeriod("7d")
	if len(rows) != 1 || rows[0]["requests"] != 1 || rows[0]["last_used_at"] == "" {
		t.Fatalf("missing usage: %v", rows)
	}
}

func TestRestoreRollback(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "restore.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.SetSetting("keep", "yes"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Import(&ExportData{Version: 1}, "replace"); err == nil {
		t.Fatal("accepted incomplete backup")
	}
	if _, err := db.conn.Exec("CREATE TRIGGER fail BEFORE INSERT ON settings BEGIN SELECT RAISE(ABORT, 'write failed'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Import(&ExportData{Version: 1, Settings: map[string]string{"new": "data"}}, "replace"); err == nil {
		t.Fatal("expected write failure")
	}
	if db.GetSetting("keep") != "yes" {
		t.Fatal("existing settings lost")
	}
}
