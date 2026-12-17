package tunnel

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestPublicDNS(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "::1", "10.1.2.3", "100.109.87.53", "fd7a:115c:a1e0::1", "::ffff:192.168.1.1", "169.254.169.254", "64:ff9b::7f00:1", "fe80::1"} {
		if publicIP(netip.MustParseAddr(ip)) {
			t.Fatal("non-public", ip)
		}
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/dns":
			io.WriteString(w, `{"Status":0,"Answer":[{"type":5,"data":"edge.example."},{"type":1,"data":"1.1.1.1"},{"type":28,"data":"2606:4700:4700::1111"}]}`)
		case "/redirect":
			http.Redirect(w, r, "/dns", 302)
		default:
			io.WriteString(w, `{"Status":3}`)
		}
	}))
	defer s.Close()
	for _, kind := range []string{"A", "AAAA"} {
		ips, err := queryDNS(t.Context(), s.URL+"/dns", "sample.example", kind)
		if err != nil || len(ips) != 1 || ips[0].Is4() != (kind == "A") {
			t.Fatal(ips, err)
		}
	}
	for _, path := range []string{"/redirect", "/error"} {
		if _, err := queryDNS(t.Context(), s.URL+path, "sample.example", "A"); err == nil {
			t.Fatal(path)
		}
	}
}

func TestPublicRoundTrip(t *testing.T) {
	m := new(Manager)
	for _, valid := range []bool{true, false} {
		var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
		if valid {
			handler = m.probeGateway(handler)
		}
		srv := httptest.NewServer(handler)
		conn, err := net.Dial("tcp", srv.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		ok := m.verifyPublic(context.Background(), "test.example", conn)
		conn.Close()
		srv.Close()
		if ok != valid {
			t.Fatal("must both consume the nonce and return 204", valid)
		}
	}
}

func TestPartialAndUnknown(t *testing.T) {
	ms := int64(120)
	r := diagnosticReport{Nodes: []nodeResult{{Status: "httpFailed"}, {Status: "ok", HTTP: &ms}}}
	if ok, _ := r.result(); !ok {
		t.Fatal("healthy public node ignored")
	}
	r.Nodes[1].HTTP = nil
	if ok, _ := r.result(); ok {
		t.Fatal("TLS alone accepted")
	}
	m := &Manager{state: "online", url: "https://example.org"}
	m.recordHealth(time.Now().Add(-25*time.Hour), "failed")
	for range 4 {
		if m.healthLocked(nil, m.url, true, false, "DNS unavailable") != retryNodes || !m.unverified || m.retry != nil || m.failures != 0 {
			t.Fatal("resolver failure restarted healthy agent")
		}
	}
	if m.healthSummary()["unknown"] != 4 || len(m.samples) != 4 {
		t.Fatal(m.samples)
	}
}
