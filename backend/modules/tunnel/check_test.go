package tunnel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbeBinding(t *testing.T) {
	m := new(Manager)
	h := m.probeGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local-test" {
			t.Fatal("missing local auth")
		}
		w.WriteHeader(204)
	}))
	for _, bad := range []bool{false, true} {
		const auth = probePrefix + "test"
		m.probes.Store(auth, probe{method: "POST", path: "/v1/chat/completions", body: []byte("original"), key: "local-test"})
		for i := 0; i < 2; i++ {
			body, want := "original", 401
			if i == 0 && bad {
				body = "modified"
			}
			if i == 0 && !bad {
				want = 204
			}
			req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(body))
			req.Header.Set("Authorization", auth)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != want {
				t.Fatalf("got %d want %d", w.Code, want)
			}
		}
	}
}
func TestCheckStream(t *testing.T) {
	chunk := func(s string) string { return "data: {\"choices\":[{\"delta\":{\"content\":\"" + s + "\"}}]}\n\n" }
	stream := chunk("PO") + chunk("NG")
	for _, body := range []string{stream, stream + "data: [DONE]\n", "data: [DONE]\n"} {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.WriteString(body)
		_, err := readCheck("sse", w.Result())
		if (err == nil) != (body == stream+"data: [DONE]\n") {
			t.Fatalf("unexpected result %v", err)
		}
	}
}
func TestCheckGuards(t *testing.T) {
	m := &Manager{mode: Quick, state: "online", url: "https://example.trycloudflare.com", dir: t.TempDir()}
	for _, q := range []checkRequest{{Quick, m.url, "sse", "test"}, {Quick, "https://example.org", "models", ""}, {Ngrok, m.url, "models", ""}} {
		if _, err := m.check(context.Background(), q); err == nil || strings.Contains(err.Error(), "code-proxy.key") {
			t.Fatal("invalid check was accepted")
		}
	}
}

func TestCheckModels(t *testing.T) {
	for _, tc := range []struct {
		body  string
		valid bool
	}{
		{`{"data":[{"id":"model"}]}`, true},
		{`{"data":[]}`, true},
		{`{"error":"not a model list"}`, false},
		{`{"data":null}`, false},
	} {
		w := httptest.NewRecorder()
		w.WriteString(tc.body)
		_, err := readCheck("models", w.Result())
		if (err == nil) != tc.valid {
			t.Errorf("unexpected result for %s: %v", tc.body, err)
		}
	}
}
