package tunnel

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type memory map[string]string

func (d memory) GetSetting(k string) string   { return d[k] }
func (d memory) SetSetting(k, v string) error { d[k] = v; return nil }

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
	db := memory{}
	m := NewManager(dir, db)
	m.dir = dir
	m.AutoStart(http.NotFoundHandler())
	defer m.Shutdown()
	mux := http.NewServeMux()
	m.RegisterRoutes(mux)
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
	wait := func(state string) {
		t.Helper()
		for i := 0; i < 200; i++ {
			if strings.Contains(do("GET", "status", ""), `"state":"`+state+`"`) {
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
	wait("online")
	do("POST", "enable", `{"mode":"cloudflare-quick"}`)
	wait("rate_limited")
	m.mu.Lock()
	if m.retry != nil || m.cmd != nil || m.url != "" || db["tunnel_enabled"] != "false" {
		t.Error("retry after 1015")
	}
	m.mu.Unlock()
	restored := NewManager(dir, db)
	if restored.state != "rate_limited" {
		t.Fatal("limit lost after restart")
	}
	do("POST", "enable", `{"mode":"ngrok"}`)
	wait("online")
	do("POST", "disable", "")
	wait("stopped")
	do("DELETE", "token", `{"mode":"ngrok"}`)
	if _, err := os.Stat(m.keyPath(Ngrok)); !os.IsNotExist(err) {
		t.Fatal("token not removed")
	}
}

func TestConnectorOutput(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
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
