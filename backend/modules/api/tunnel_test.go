package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTunnelBoundary(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	h := (&Server{mux: mux, envApiKeys: []string{"fixture"}}).TunnelHandler()
	for _, tc := range []struct {
		method, path, key string
		code              int
	}{
		{"GET", "/", "fixture", 404},
		{"GET", "/api/tunnel/status", "fixture", 404},
		{"GET", "/v1/models", "", 401},
		{"GET", "/v1/models", "bad", 401},
		{"GET", "/v1/models", "fixture", 204},
		{"POST", "/v1/chat/completions", "fixture", 204},
		{"GET", "/v1/../api/keys", "fixture", 404},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Header.Set("Authorization", "Bearer "+tc.key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Errorf("%s expected %d got %d", tc.path, tc.code, w.Code)
		}
	}
}
