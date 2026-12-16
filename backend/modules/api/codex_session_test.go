package api

import (
	"code-proxy/modules/database"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessionAuth(t *testing.T) {
	r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	w := httptest.NewRecorder()
	if s, ok := sessionOptions(w, r, "codex-cli"); s != nil || !ok {
		t.Fatal("default must be stateless")
	}
	r.Header.Set("X-Code-Proxy-Mode", "session")
	r.Header.Set("Authorization", "Bearer test-a")
	if _, ok := sessionOptions(w, r, "codex-cli"); ok || w.Code != 401 {
		t.Fatal("unauthenticated session")
	}
	r = setApiKeyContext(r, "env", "env-key")
	a, ok := sessionOptions(httptest.NewRecorder(), r, "codex-cli")
	if !ok || a.ID != "" {
		t.Fatal("key-only session")
	}
	r.Header.Set("Authorization", "Bearer test-b")
	b, _ := sessionOptions(httptest.NewRecorder(), r, "codex-cli")
	if a.Owner == b.Owner {
		t.Fatal("env keys must be isolated")
	}
	r.Header.Set("X-Session-ID", "chat-1")
	r.Header.Set("X-Session-Reset", "true")
	c, ok := sessionOptions(httptest.NewRecorder(), r, "codex-cli")
	if !ok || !c.Reset || c.ID != "chat-1" {
		t.Fatal("session options")
	}
	if _, ok := sessionOptions(httptest.NewRecorder(), r, "claude-cli"); ok {
		t.Fatal("unsupported provider")
	}
	r.Header.Add("X-Session-Reset", "false")
	if _, ok := sessionOptions(httptest.NewRecorder(), r, "codex-cli"); ok {
		t.Fatal("ambiguous reset")
	}
	r.Header.Del("X-Session-Reset")
	r.Header.Set("X-Session-ID", "bad id")
	if _, ok := sessionOptions(httptest.NewRecorder(), r, "codex-cli"); ok {
		t.Fatal("invalid ID")
	}
}

func TestKeyModeDefaultsAndOverrides(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "mode.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	key, err := db.CreateApiKey("mode")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	registerDashboardRoutes(mux, db, nil, nil)
	put := func(body string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("PUT", "/api/keys/"+key.ID, strings.NewReader(body)))
		if w.Code != status {
			t.Fatalf("update status %d", w.Code)
		}
	}
	s := &Server{db: db}
	check := func(kind, mode string, want bool) {
		t.Helper()
		r := httptest.NewRequest("POST", "/v1/chat/completions", nil)
		r.Header.Set("Authorization", "Bearer "+key.Key)
		if mode != "" {
			r.Header.Set("X-Code-Proxy-Mode", mode)
		}
		called := false
		s.dbAuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			called = true
			opts, ok := sessionOptions(w, r, kind)
			if !ok || (opts != nil) != want {
				t.Fatalf("unexpected session for %s %s", kind, mode)
			}
			if opts != nil && opts.Idle != 7*time.Minute {
				t.Fatal("wrong idle timeout")
			}
		}), false).ServeHTTP(httptest.NewRecorder(), r)
		if !called {
			t.Fatal("auth rejected active key")
		}
	}
	check("codex-cli", "", false)
	put(`{"mode":"session","idle_minutes":7}`, 200)
	put(`{"mode":"session","idle_minutes":0}`, 400)
	put(`{"mode":"oops","idle_minutes":7}`, 400)
	put(`{"mode":"session","idle_minutes":1441}`, 400)
	check("codex-cli", "", true)
	check("codex-cli", "stateless", false)
	check("claude-cli", "", false)
	put(`{"mode":"stateless","idle_minutes":7}`, 200)
	check("codex-cli", "", false)
	check("codex-cli", "session", true)
	dump, err := db.Export(false)
	if err != nil || len(dump.ApiKeys) != 1 || dump.ApiKeys[0].IdleMinutes != 7 {
		t.Fatal("export lost settings", err)
	}
}
