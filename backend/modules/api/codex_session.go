package api

import (
	"code-proxy/modules/database"
	"code-proxy/modules/provider"
	"crypto/sha256"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const ctxKeySettings contextKey = "key_settings"

var sessionIDPattern = regexp.MustCompile("^[A-Za-z0-9._-]{1,96}$")

func sessionOptions(w http.ResponseWriter, r *http.Request, kind string) (*provider.SessionOptions, bool) {
	for _, name := range []string{"X-Code-Proxy-Mode", "X-Session-ID", "X-Session-Reset"} {
		if len(r.Header.Values(name)) > 1 {
			writeError(w, "Duplicate Codex session header", http.StatusBadRequest)
			return nil, false
		}
	}
	mode := strings.ToLower(r.Header.Get("X-Code-Proxy-Mode"))
	settings, _ := r.Context().Value(ctxKeySettings).(database.KeySettings)
	if mode == "" && kind == "codex-cli" {
		mode = settings.Mode
	}
	id := r.Header.Get("X-Session-ID")
	if mode == "" || mode == "stateless" {
		return nil, true
	}
	if mode != "session" || kind != "codex-cli" {
		writeError(w, "Session mode requires a Codex CLI model", http.StatusBadRequest)
		return nil, false
	}
	token := extractBearerToken(r)
	if GetApiKeyID(r) == "" || token == "" {
		writeError(w, "Session mode requires a valid API key", http.StatusUnauthorized)
		return nil, false
	}
	reset := r.Header.Get("X-Session-Reset")
	if (r.Header.Values("X-Session-ID") != nil && !sessionIDPattern.MatchString(id)) || (reset != "" && reset != "true" && reset != "false") {
		writeError(w, "Invalid Codex session headers", http.StatusBadRequest)
		return nil, false
	}
	// Environment keys share a log ID. Derive identity only after authentication.
	return &provider.SessionOptions{Idle: time.Duration(settings.IdleMinutes) * time.Minute, Owner: sha256.Sum256([]byte(token)), ID: id, Reset: reset == "true"}, true
}
