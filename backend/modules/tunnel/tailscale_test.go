package tunnel

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestFunnelLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("NGROK_AUTHTOKEN", "test-only")
	t.Setenv("TUNNEL_TOKEN", "test-only")
	install := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0700); err != nil {
			t.Fatal(err)
		}
	}
	install("ngrok", `echo '{"msg":"started tunnel","url":"https://test.ngrok-free.dev"}'
exec /bin/sleep 20`)
	const script = `
case "$*" in
 "status --json") echo '{"BackendState":"Running"}';;
 "funnel status --json") echo '{}';;
 "funnel --https=443 http://127.0.0.1:"*)
   [ -z "$TUNNEL_TOKEN$NGROK_AUTHTOKEN" ] || exit 2
   echo "Available on the internet:"
   echo "https://machine.example.ts.net:443/"
   exec /bin/sleep 20;;
 *) exit 3;;
esac`
	install("tailscale", script)
	db := new(memory)
	f := NewFleet(dir, db)
	f.AutoStart(http.NotFoundHandler())
	defer f.Shutdown()
	activate := func(mode string) error {
		m := f.instances[mode]
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.activate("")
	}
	wait := func(mode, state, url string) {
		m := f.instances[mode]
		t.Helper()
		for i := 0; i < 200; i++ {
			m.mu.Lock()
			ok := m.mode == mode && m.state == state && m.url == url
			m.mu.Unlock()
			if ok {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("expected %s %s %s", mode, state, url)
	}
	if err := activate(Ngrok); err != nil {
		t.Fatal(err)
	}
	wait(Ngrok, "online", "https://test.ngrok-free.dev")
	for _, failure := range []string{`echo '{"BackendState":"NeedsLogin"}'`, `case "$1" in status) echo '{"BackendState":"Running"}';; *) echo '{"Foreground":{"id":{"TCP":{"443":{"HTTPS":true}}}}}';; esac`} {
		install("tailscale", failure)
		if err := activate(Funnel); err == nil {
			t.Fatal("expected preflight failure")
		}
		wait(Ngrok, "online", "https://test.ngrok-free.dev")
	}
	install("tailscale", script)
	if err := activate(Funnel); err != nil {
		t.Fatal(err)
	}
	wait(Funnel, "online", "https://machine.example.ts.net")
	wait(Ngrok, "online", "https://test.ngrok-free.dev")
	m := f.instances[Funnel]
	ng := f.instances[Ngrok]
	m.mu.Lock()
	if !m.flag("enabled") || !ng.flag("enabled") || m.writeToken(Funnel, "invalid") == nil {
		t.Error("mode or credential handling")
	}
	_ = m.cmd.Process.Kill()
	m.mu.Unlock()
	wait(Funnel, "retrying", "")
	if err := activate(Ngrok); err != nil {
		t.Fatal(err)
	}
	wait(Ngrok, "online", "https://test.ngrok-free.dev")
	ng.mu.Lock()
	ng.disableLocked()
	ng.mu.Unlock()
	wait(Funnel, "retrying", "")
	wait(Ngrok, "stopped", "")
}

func TestFunnelPermission(t *testing.T) {
	m := NewFleet(t.TempDir(), nil).instances[Ngrok]
	m.mode = Funnel
	m.state = "connecting"
	m.lineLocked("https://private.example.ts.net/")
	if m.url != "" {
		t.Fatal("private address accepted")
	}
	m.lineLocked("Funnel is not enabled on your tailnet.")
	if m.state != "error" || m.retry != nil || !strings.Contains(m.message, "HTTPS") {
		t.Fatal(m.message)
	}
}
