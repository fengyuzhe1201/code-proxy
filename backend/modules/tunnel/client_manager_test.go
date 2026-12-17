package tunnel

import (
	"context"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClientOversizedSettings(t *testing.T) {
	dir := t.TempDir()
	data := `{"version":1,"endpoints":[]}` + strings.Repeat(" ", maxConfigBytes) + "{}"
	if err := os.WriteFile(filepath.Join(dir, "client.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if newClientManager(dir).issue != "clientInvalid" {
		t.Fatal("accepted truncated configuration")
	}
}

func TestClientManagerSettings(t *testing.T) {
	dir := t.TempDir()
	m := newClientManager(dir)
	m.addr = "127.0.0.1:0"
	call := func(method, path, body string, code int) {
		t.Helper()
		req := httptest.NewRequest(method, "http://localhost/api/client/"+path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:12345"
		w := httptest.NewRecorder()
		m.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	for _, body := range []string{
		`{"version":2,"endpoints":[]}`,
		`{"version":1,"endpoints":[],"auto_start":true}`,
		`{"version":1,"endpoints":[{"name":"x","url":"https://a.example","key":"secret"}]}`,
		`{"version":1,"endpoints":[{"name":"x","url":"https://a.example/?key=x"}]}`,
		`{"version":1,"endpoints":[{"name":"x","url":"https://a.example"},{"name":"b","url":"https://A.example/v1"}]}`,
	} {
		call("PUT", "config", body, 400)
	}
	req := httptest.NewRequest("POST", "http://localhost/api/client/stop", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("Origin", "https://external.example")
	w := httptest.NewRecorder()
	m.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	call("PUT", "config", `{"version":1,"endpoints":[{"name":"A","url":"https://one.invalid"}],"auto_start":true}`, 200)
	f, err := os.Stat(filepath.Join(dir, "client.json"))
	if err != nil || f.Mode().Perm()&0077 != 0 {
		t.Fatal("config permissions", err)
	}
	m = newClientManager(dir)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m.addr = l.Addr().String()
	m.autoStart()
	if m.issue != "clientPortBusy" || m.server != nil {
		t.Fatal("port conflict")
	}
	l.Close()
	m.autoStart()
	defer m.stop()
	if m.server == nil || m.config.Endpoints[0].URL != "https://one.invalid/v1" {
		t.Fatal("startup")
	}
	call("GET", "status", "", 200)
	call("POST", "check", "", 200)
	call("PUT", "config", `{"version":1,"endpoints":[]}`, 409)
	call("POST", "stop", "", 200)
	call("PUT", "config", `{"version":1,"endpoints":[]}`, 200)
}

func TestClientLiveOrder(t *testing.T) {
	c, err := newClientRoutes([]string{"https://a.example", "https://b.example"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	before := c.ordered()
	before[0].active.Load().trip("test")
	c.update(ctx, []endpoint{{"B", "https://b.example/v1"}, {"A", "https://a.example/v1"}})
	after := c.ordered()
	if after[0] != before[1] || after[1] != before[0] || !after[1].isOpen() {
		t.Fatal("circuit lost during reorder")
	}
	r := after[1]
	go r.monitor(ctx, func(context.Context, string) bool { return true }, time.Minute, time.Minute)
	for _, recovering := range []bool{true, false} {
		r.probeNow()
		until := time.Now().Add(time.Second)
		for {
			r.mu.Lock()
			ok := !r.info.Checked.IsZero() && r.info.Recovering == recovering && r.isOpen() == recovering
			r.mu.Unlock()
			if ok {
				break
			}
			if time.Now().After(until) {
				t.Fatal("recovery status", recovering)
			}
			time.Sleep(time.Millisecond)
		}
	}
}
