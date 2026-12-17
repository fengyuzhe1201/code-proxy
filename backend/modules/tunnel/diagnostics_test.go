package tunnel

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"syscall"
	"testing"
)

func TestDiagnosticTarget(t *testing.T) {
	for mode, host := range map[string]string{Ngrok: "a.ngrok-free.dev", Quick: "a.trycloudflare.com", Named: "api.example.org", Funnel: "device.tail.ts.net"} {
		m := &Manager{state: "online", mode: mode, url: "https://" + host}
		if m.diagnosticHost(mode, m.url) != host || m.diagnosticHost(mode, "https://other.example.org") != "" || m.diagnosticHost("other", m.url) != "" {
			t.Fatal(mode)
		}
		m.state = "stopped"
		if m.diagnosticHost(mode, m.url) != "" {
			t.Fatal("accepted stale URL")
		}
	}
}

func TestDiagnosticRoute(t *testing.T) {
	m := &Manager{mode: Ngrok, state: "online", url: "https://a.ngrok-free.dev"}
	mux := http.NewServeMux()
	f := NewFleet(t.TempDir(), nil)
	f.instances[Ngrok] = m
	f.RegisterRoutes(mux)
	for _, c := range []struct {
		peer, url string
		code      int
	}{
		{"192.0.2.1:1234", m.url, 403}, {"127.0.0.1:1234", "https://localhost", 409}, {"127.0.0.1:1234", m.url, 429},
	} {
		m.diagnostics.Lock()
		r := httptest.NewRequest("POST", "http://localhost/api/tunnel/diagnostics", strings.NewReader(`{"mode":"ngrok","url":"`+c.url+`"}`))
		r.RemoteAddr = c.peer
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		m.diagnostics.Unlock()
		if w.Code != c.code {
			t.Fatal(w.Code, w.Body)
		}
	}
}

func TestDiagnosticDNS(t *testing.T) {
	r := diagnose(context.Background(), "localhost", func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1"), netip.MustParseAddr("::ffff:127.0.0.1"), netip.MustParseAddr("fc00::1"), netip.MustParseAddr("100.64.0.1")}, nil
	}, nil)
	if len(r.Nodes) != 3 {
		t.Fatal(r)
	}
	for _, n := range r.Nodes {
		if n.Status != "skipped" {
			t.Fatal(n)
		}
	}
	r = diagnose(context.Background(), "localhost", func(context.Context, string, string) ([]netip.Addr, error) { return nil, context.DeadlineExceeded }, nil)
	if r.Failure != "dnsTimeout" {
		t.Fatal(r)
	}
}

func TestDiagnosticStages(t *testing.T) {
	for err, want := range map[error]string{context.DeadlineExceeded: "tcpTimeout", &net.OpError{Err: syscall.ETIMEDOUT}: "tcpTimeout", syscall.ENETUNREACH: "noRoute", syscall.ECONNREFUSED: "tcpFailed", nil: "tlsFailed"} {
		n := nodeResult{IP: netip.MustParseAddr("2001:db8::1")}
		n.connect(context.Background(), "a.example.org", func(_ context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || address != "[2001:db8::1]:443" {
				t.Fatal(address)
			}
			if err != nil {
				return nil, err
			}
			a, b := net.Pipe()
			b.Close()
			return a, nil
		})
		if n.Status != want || n.TCP == nil || (n.TLS != nil) != (err == nil) {
			t.Fatal(n)
		}
	}
}
