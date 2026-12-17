package tunnel

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type memory struct{ sync.Map }

func (d *memory) GetSetting(k string) string   { v, _ := d.Load(k); s, _ := v.(string); return s }
func (d *memory) SetSetting(k, v string) error { d.Store(k, v); return nil }

func TestTunnelLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("NGROK_AUTHTOKEN", "")
	t.Setenv("TUNNEL_TOKEN", "")
	for name, body := range map[string]string{
		"ngrok": `[ "$NGROK_AUTHTOKEN" = test-only ] || exit 1
echo '{"msg":"started tunnel","url":"https://demo.ngrok-free.dev"}'
exec /bin/sleep 15`,
		"cloudflared": `echo "ERR Error unmarshaling QuickTunnel response: error code: 1015" >&2
exit 1`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	db := new(memory)
	f := NewFleet(dir, db)
	m := f.instances[Ngrok]
	m.dir = dir
	f.AutoStart(http.NotFoundHandler())
	defer f.Shutdown()
	mux := http.NewServeMux()
	f.RegisterRoutes(mux)
	do := func(method, path, body string) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost/api/tunnel/"+path, strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:9000"
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != 200 || strings.Contains(w.Body.String(), "test-only") {
			t.Fatalf("bad response %d", w.Code)
		}
		return w.Body.String()
	}
	wait := func(mode, state string) {
		t.Helper()
		for i := 0; i < 200; i++ {
			var data struct {
				Instances map[string]struct{ State string }
			}
			if err := json.Unmarshal([]byte(do("GET", "status", "")), &data); err != nil {
				t.Fatal(err)
			}
			if data.Instances[mode].State == state {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal(do("GET", "status", ""))
	}
	if m.mode != Ngrok {
		t.Fatal("default")
	}
	do("PUT", "token", `{"mode":"ngrok","token":"test-only"}`)
	do("POST", "enable", `{"mode":"ngrok"}`)
	wait(Ngrok, "online")
	do("POST", "enable", `{"mode":"cloudflare-quick"}`)
	wait(Quick, "rate_limited")
	wait(Ngrok, "online")
	mQuick := f.instances[Quick]
	mQuick.mu.Lock()
	if mQuick.retry != nil || mQuick.cmd != nil || mQuick.url != "" || mQuick.flag("enabled") {
		t.Error("retry after 1015")
	}
	mQuick.mu.Unlock()
	restored := NewFleet(dir, db).instances[Quick]
	if restored.state != "rate_limited" {
		t.Fatal("limit lost after restart")
	}
	do("POST", "enable", `{"mode":"ngrok"}`)
	wait(Ngrok, "online")
	do("POST", "disable", `{"mode":"ngrok"}`)
	wait(Ngrok, "stopped")
	do("DELETE", "token", `{"mode":"ngrok"}`)
	if _, err := os.Stat(m.keyPath(Ngrok)); !os.IsNotExist(err) {
		t.Fatal("token not removed")
	}
}

func TestConnectorOutput(t *testing.T) {
	m := NewFleet(t.TempDir(), nil).instances[Ngrok]
	m.mode = Named
	m.hostname = "api.example.com"
	m.lineLocked("Registered tunnel connection")
	if m.url != "https://api.example.com" {
		t.Fatal(m.url)
	}
	m.mode = Quick
	m.lineLocked("INF https://unit-test.trycloudflare.com |")
	if m.url != "https://unit-test.trycloudflare.com" {
		t.Fatal(m.url)
	}
	m.retry = time.AfterFunc(time.Hour, func() {})
	m.lineLocked("ERR error code: 1015")
	if m.retry != nil || m.state != "rate_limited" {
		t.Fatal("retry not cancelled")
	}
}

func TestLegacyResume(t *testing.T) {
	db := new(memory)
	db.Store("tunnel_enabled", "true")
	db.Store("tunnel_mode", Funnel)
	f := NewFleet(t.TempDir(), db)
	for mode, m := range f.instances {
		if m.flag("enabled") != (mode == Funnel) {
			t.Fatal("unexpected startup", mode)
		}
	}
	f.instances[Funnel].disableLocked()
	if NewFleet(t.TempDir(), db).instances[Funnel].flag("enabled") {
		t.Fatal("legacy preference resurrected stopped tunnel")
	}
}

// Exercise all four processes at once without publishing any real endpoints.
func TestParallelConnectors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("NGROK_AUTHTOKEN", "fixture")
	t.Setenv("TUNNEL_TOKEN", "fixture")
	for _, name := range []string{"ngrok", "cloudflared", "tailscale"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(`#!/bin/sh
case "$*" in
 "status --json") echo '{"BackendState":"Running"}'; exit 0;;
 "funnel status --json") echo '{}'; exit 0;;
esac
exec /bin/sleep 60
`), 0700); err != nil {
			t.Fatal(err)
		}
	}
	listener, err := net.Listen("tcp", NamedOrigin)
	if err != nil {
		t.Skip("named origin already in use")
	}
	listener.Close()
	db := new(memory)
	db.Store("tunnel_hostname", "test.example.org")
	for _, mode := range modes {
		db.Store("tunnel_"+mode+"_enabled", "true")
	}
	f := NewFleet(dir, db)
	f.AutoStart(http.NotFoundHandler())
	defer f.Shutdown()
	seen := map[string]bool{}
	for _, mode := range modes {
		m := f.instances[mode]
		m.mu.Lock()
		if m.cmd == nil || m.server == nil || seen[m.server.Addr] {
			m.mu.Unlock()
			t.Fatalf("missing or shared listener for %s", mode)
		}
		seen[m.server.Addr] = true
		m.mu.Unlock()
	}
	if !seen[NamedOrigin] {
		t.Fatal("missing named origin")
	}
	quick := f.instances[Quick]
	quick.mu.Lock()
	quick.lineLocked("ERR error code: 1015")
	quick.mu.Unlock()
	for _, mode := range modes {
		m := f.instances[mode]
		m.mu.Lock()
		running := m.cmd != nil
		m.mu.Unlock()
		if running != (mode != Quick) {
			t.Fatal("limit leaked", mode)
		}
	}
	mux := http.NewServeMux()
	f.RegisterRoutes(mux)
	req := httptest.NewRequest("POST", "http://localhost/api/tunnel/disable", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatal("missing target accepted")
	}
	f.Shutdown()
	restored := NewFleet(dir, db)
	for _, mode := range modes {
		if restored.instances[mode].flag("enabled") != (mode != Quick) {
			t.Fatal(mode, "lost preference")
		}
	}
}
