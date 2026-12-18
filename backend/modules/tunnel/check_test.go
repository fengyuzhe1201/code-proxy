package tunnel

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
		result, err := readCheck("sse", w.Result(), time.Now().Add(-time.Second))
		if err == nil && result.FirstTextMS < 1000 {
			t.Fatal("missing first text timing")
		}
		if (err == nil) != (body == stream+"data: [DONE]\n") {
			t.Fatalf("unexpected result %v", err)
		}
	}
}
func TestCheckGuards(t *testing.T) {
	m := &Manager{mode: Quick, state: "online", url: "https://example.trycloudflare.com", dir: t.TempDir()}
	for _, q := range []checkRequest{
		{Mode: Quick, URL: m.url, Kind: "sse", Model: "test"},
		{Mode: Quick, URL: "https://example.org", Kind: "models"},
		{Mode: "client", URL: m.url, Kind: "models"},
		{Mode: "client", URL: "https://other.example", KeyID: "chosen", Kind: "models"},
		{Mode: Ngrok, URL: m.url, Kind: "models"},
		{Mode: "local", URL: m.url, Kind: "models", KeyID: "test"},
	} {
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
		_, err := readCheck("models", w.Result(), time.Now())
		if (err == nil) != tc.valid {
			t.Errorf("unexpected result for %s: %v", tc.body, err)
		}
	}
}

type testKeyStore struct{ *memory }

func (testKeyStore) ActiveKey(id string) (string, error) {
	if id == "chosen" {
		return "test-only", nil
	}
	return "", nil
}
func TestLocalCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer test-only" {
			t.Error("unexpected probe")
		}
		w.Write([]byte(`{"data":[{"id":"example"}]}`))
	}))
	defer srv.Close()
	m := &Manager{store: testKeyStore{new(memory)}}
	ctx := context.WithValue(context.Background(), http.LocalAddrContextKey, srv.Listener.Addr())
	q := checkRequest{Mode: "local", Kind: "models", KeyID: "chosen"}
	result, err := m.check(ctx, q)
	if err != nil || len(result.Models) != 1 {
		t.Fatalf("local check: %v %v", result, err)
	}
	q.URL = srv.URL
	if _, err = m.check(ctx, q); err == nil {
		t.Error("accepted caller URL")
	}
	q.URL = ""
	ctx = context.WithValue(ctx, http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP("192.0.2.1")})
	if _, err = m.check(ctx, q); err == nil {
		t.Error("accepted non-loopback")
	}
}

func TestManagedClientCheck(t *testing.T) {
	m := &Manager{store: testKeyStore{new(memory)}, mode: Ngrok, state: "online", url: "https://demo.ngrok-free.dev"}
	gateway := m.probeGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-only" {
			t.Error("missing resolved key")
		}
		w.Write([]byte(`{"data":[{"id":"example"}]}`))
	}))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), probePrefix) {
			t.Error("expected one-use probe")
		}
		gateway.ServeHTTP(w, r)
	}))
	defer srv.Close()
	q := checkRequest{Mode: "client", URL: m.url, Kind: "models", KeyID: "chosen", clientAddress: srv.Listener.Addr().String()}
	if result, err := m.check(context.Background(), q); err != nil || len(result.Models) != 1 {
		t.Fatalf("client check: %v %v", result, err)
	}
	q.URL = "https://other.example"
	if _, err := m.check(context.Background(), q); err == nil {
		t.Error("accepted unrelated client route")
	}
}
