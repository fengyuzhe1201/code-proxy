package tunnel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestHealthChallenge(t *testing.T) {
	m := NewFleet(t.TempDir(), nil).instances[Ngrok]
	local := httptest.NewServer(m.probeGateway(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("health check reached the API") })))
	defer local.Close()
	if ok, _ := m.challenge(context.Background(), local.URL, nil); !ok {
		t.Fatal("gateway not verified")
	}
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer other.Close()
	if ok, _ := m.challenge(context.Background(), other.URL, nil); ok {
		t.Fatal("accepted unrelated endpoint")
	}
}

func TestMonitorLifecycle(t *testing.T) {
	for _, mode := range []string{Ngrok, Named, Quick, Funnel} {
		t.Run(mode, func(t *testing.T) {
			d := t.TempDir()
			m := NewFleet(d, nil).instances[Ngrok]
			m.mode = mode
			defer m.Shutdown()
			m.state = "online"
			m.url = "https://example.org"
			if m.healthLocked(&exec.Cmd{}, m.url, false, false, "stale") != 0 || m.failures != 0 {
				t.Fatal("stale check applied")
			}
			for i := 0; i < 2; i++ {
				if m.healthLocked(nil, m.url, true, false, "timeout") != 15*time.Second {
					t.Fatal("early reconnect")
				}
			}
			if m.healthLocked(nil, m.url, true, true, "") != 5*time.Minute || m.failures != 0 || m.events[0].Kind != "recovered" {
				t.Fatal("did not recover")
			}
			for i := 0; i < 3; i++ {
				m.healthLocked(nil, m.url, false, false, "timeout")
			}
			if m.state != "retrying" || m.retryDelay != 5*time.Second || m.retry == nil {
				t.Fatal("missing retry")
			}
			m.stopLocked()
			m.state = "online"
			for i := 0; i < 3; i++ {
				m.healthLocked(nil, m.url, true, false, "timeout")
			}
			if m.retry != nil {
				t.Fatal("restart loop during cooldown")
			}
			if len(NewFleet(d, nil).instances[Ngrok].events) != len(m.events) {
				t.Fatal("events not persisted")
			}
		})
	}
}

func TestConnectorClassifications(t *testing.T) {
	m := NewFleet(t.TempDir(), new(memory)).instances[Ngrok]
	m.state = "connecting"
	m.lineLocked("ERR_NGROK_3200 secret-value")
	if m.state != "connecting" || m.reason != "ERR_NGROK_3200" {
		t.Fatal("transient failure disabled agent")
	}
	m.lineLocked("ERR_NGROK_105 secret-value")
	if m.state != "error" || m.retry != nil {
		t.Fatal("invalid token retried")
	}
	for _, e := range m.events {
		if strings.Contains(e.Detail, "secret-value") {
			t.Fatal("sensitive output persisted")
		}
	}
	m.mode = Named
	m.lineLocked("Provided Tunnel token is not valid")
	if m.state != "error" || !strings.Contains(m.message, "Cloudflare") {
		t.Fatal("invalid named token")
	}
}

func TestMonitorURLReplacement(t *testing.T) {
	m := NewFleet(t.TempDir(), nil).instances[Ngrok]
	m.server = &http.Server{Addr: "127.0.0.1:1"}
	defer m.Shutdown()
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.state = "online"
	m.url = "https://old.example.com"
	m.failures = 2
	m.lineLocked(`{"msg":"started tunnel","url":"https://new.example.com"}`)
	if ctx.Err() == nil || m.cancel == nil || m.url != "https://new.example.com" || m.failures != 0 {
		t.Fatal("monitor did not follow new URL")
	}
	if m.healthLocked(nil, "https://old.example.com", false, false, "late") != 0 || m.checked != nil {
		t.Fatal("accepted stale result")
	}
}

func TestHistoryBoundAndLocalAccess(t *testing.T) {
	f := NewFleet(t.TempDir(), nil)
	m := f.instances[Ngrok]
	m.events = make([]tunnelEvent, historyLimit)
	m.event("verified", "")
	mux := http.NewServeMux()
	f.RegisterRoutes(mux)
	for _, tc := range []struct {
		addr   string
		status int
	}{{"192.0.2.1:9000", 403}, {"127.0.0.1:9000", 200}} {
		r := httptest.NewRequest("GET", "http://localhost/api/tunnel/logs", nil)
		r.RemoteAddr = tc.addr
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatal(w.Code)
		}
		if tc.status == 200 && (strings.Count(w.Body.String(), `"kind"`) != historyLimit || !strings.Contains(w.Body.String(), "verified")) {
			t.Fatal("history not bounded")
		}
	}
}
