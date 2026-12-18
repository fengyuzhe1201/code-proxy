package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"code-proxy/modules/database"
)

func TestQuickStartKeys(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "dashboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key, err := db.CreateApiKey("fixture")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerDashboardRoutes(mux, db, nil, nil)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	db.LogRequest(database.RequestLog{ApiKeyID: key.ID, Model: "example"})
	w := get("/api/keys?summary=1")
	var summaries []database.KeySummary
	if json.Unmarshal(w.Body.Bytes(), &summaries) != nil || len(summaries) != 1 || summaries[0].Requests != 1 || summaries[0].LastUsed == "" || summaries[0].Key != "" || summaries[0].ID != key.ID || !summaries[0].IsActive {
		t.Fatal("expected a redacted key summary")
	}
	path := "/api/keys/" + key.ID
	w = get(path)
	var result database.ApiKey
	if w.Header().Get("Cache-Control") != "no-store" || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Key != key.Key {
		t.Fatal("could not retrieve the selected key")
	}
	if err := db.ToggleApiKey(key.ID, false); err != nil {
		t.Fatal(err)
	}
	if get(path).Code != http.StatusNotFound {
		t.Fatal("disabled key was returned")
	}
}

func TestEmptyAccountUsage(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "dashboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mux := http.NewServeMux()
	registerAccountRoutes(mux, db, nil, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/accounts/usage?period=7d", nil))
	var usage []map[string]any
	if json.Unmarshal(w.Body.Bytes(), &usage) != nil || usage == nil || len(usage) != 0 {
		t.Fatal("expected empty account array")
	}
}

func TestFirstPasswordKeepsDashboardSession(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "dashboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mux := http.NewServeMux()
	registerDashboardRoutes(mux, db, nil, nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("PUT", "/api/auth/password", strings.NewReader(`{"new_password":"example"}`)))
	var result map[string]string
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || !db.ValidateDashboardSession(result["token"]) {
		t.Fatal("new session unavailable")
	}
}
