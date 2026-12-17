package tunnel

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	historyLimit     = 200
	failureThreshold = 3
	healthInterval   = 5 * time.Minute
	healthRecheck    = 15 * time.Second
	healthCooldown   = 15 * time.Minute
)

type tunnelEvent struct {
	At     time.Time `json:"at"`
	Mode   string    `json:"mode"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail,omitempty"`
}

type monitor struct {
	selector   *selector
	unverified bool
	samples    []healthSample

	cancel            context.CancelFunc
	checked           *time.Time
	localOK, publicOK bool
	failures          int
	cooldown          time.Time
	outage            time.Time
	reason            string
}

type history struct {
	lock        sync.Mutex
	historyPath string
	events      []tunnelEvent
}

func (m *history) loadHistory(dir string) {
	m.historyPath = filepath.Join(dir, "tunnel-events.json")
	data, err := os.ReadFile(m.historyPath)
	if err == nil && json.Unmarshal(data, &m.events) == nil {
		m.events = m.events[:min(len(m.events), historyLimit)]
	} else {
		m.events = []tunnelEvent{}
	}
}

// Never store connector output, headers, tokens or public URLs.
func (m *Manager) event(kind, detail string) {
	log.Printf("[TUNNEL] %s %s %s", m.mode, kind, detail)
	if m.history == nil {
		return
	}
	m.history.lock.Lock()
	defer m.history.lock.Unlock()
	m.events = append([]tunnelEvent{{time.Now(), m.mode, kind, detail}}, m.events...)
	if len(m.events) > historyLimit {
		m.events = m.events[:historyLimit]
	}
	if m.historyPath == "" {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(m.historyPath), ".tunnel-events-*")
	if err != nil {
		log.Print("[TUNNEL] Cannot create event file")
		return
	}
	defer os.Remove(tmp.Name())
	err = json.NewEncoder(tmp).Encode(m.events)
	if closeErr := tmp.Close(); err != nil || closeErr != nil || os.Rename(tmp.Name(), m.historyPath) != nil {
		log.Print("[TUNNEL] Cannot save events")
	}
}

func (m *Manager) retryLocked(reason string) {
	if m.outage.IsZero() {
		m.outage = time.Now()
	}
	m.stopLocked()
	m.event("disconnected", reason)
	m.state = "retrying"
	m.retryDelay = nextRetryDelay(m.retryDelay)
	m.retryAt = time.Now().Add(m.retryDelay)
	m.event("retrying", m.retryDelay.String())
	var timer *time.Timer
	timer = time.AfterFunc(m.retryDelay, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.retry != timer {
			return
		}
		m.retry = nil
		_ = m.startLocked()
	})
	m.retry = timer
}

// A one-use challenge confirms the request reached this gateway. No model,
// credentials or dashboard routes are needed. Never follow redirects.
func (m *Manager) challenge(ctx context.Context, base string, tr http.RoundTripper) (bool, string) {
	if !strings.HasPrefix(base, "http://127.0.0.1:") && !validPublicURL(base) {
		return false, "Invalid address"
	}
	const path = "/v1/models"
	req, err := http.NewRequestWithContext(ctx, "GET", base+path, nil)
	if err != nil {
		return false, "Invalid address"
	}
	auth := m.bindProbe(req, probe{method: "GET", path: path})
	defer m.probes.Delete(auth)
	req.Header.Set("ngrok-skip-browser-warning", "1")
	req.Header.Set("Cache-Control", "no-cache")
	client := http.Client{Transport: tr, Timeout: 6 * time.Second, CheckRedirect: noRedirect}
	res, err := client.Do(req)
	if err != nil {
		return false, "Connection failed"
	}
	defer res.Body.Close()
	_, unused := m.probes.Load(auth)
	if res.StatusCode != 204 || unused {
		return false, fmt.Sprintf("HTTP %d", res.StatusCode)
	}
	return true, ""
}

func (m *Manager) cancelMonitorLocked() {
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
		m.selector = nil
	}
	m.checked = nil
	m.unverified = false
	m.localOK, m.publicOK = false, false
	m.failures = 0
}

// A replacement URL starts a fresh check loop. Never apply an old result
// after stop, even if the same URL has already been advertised again.
func (m *Manager) monitorLocked() {
	m.cancelMonitorLocked()
	if m.server == nil || !validPublicURL(m.url) {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	s := newSelector(ctx, strings.TrimPrefix(m.url, "https://"), m.verifyPublic)
	m.selector = s
	cmd, url, origin := m.cmd, m.url, "http://"+m.server.Addr
	go func() {
		defer s.transport.CloseIdleConnections()
		timer := time.NewTimer(3 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			localOK, reason := m.challenge(ctx, origin, nil)
			var report *diagnosticReport
			publicOK := false
			if localOK {
				report = s.refresh()
				publicOK, reason = report.result()
			}
			m.mu.Lock()
			if ctx.Err() != nil {
				m.mu.Unlock()
				return
			}
			delay := m.healthLocked(cmd, url, localOK, publicOK, reason)
			if delay == healthInterval && report != nil && report.needsRetry() {
				delay = retryNodes
			}
			m.mu.Unlock()
			if delay == 0 {
				return
			}
			timer.Reset(delay)
		}
	}()
}

func (m *Manager) healthLocked(cmd *exec.Cmd, url string, localOK, publicOK bool, reason string) time.Duration {
	if cmd != m.cmd || m.state != "online" || url != m.url {
		return 0
	}
	first := m.checked == nil
	m.updateHealthLocked(localOK, publicOK, reason)
	now := *m.checked
	if m.unverified {
		m.failures = 0
		return retryNodes
	}
	if localOK && publicOK {
		if !m.outage.IsZero() {
			m.event("recovered", time.Since(m.outage).Round(time.Second).String())
		} else if first {
			m.event("verified", "")
		}
		m.failures = 0
		m.outage = time.Time{}
		m.retryDelay = 0
		return healthInterval
	}
	if m.outage.IsZero() {
		m.outage = time.Now()
	}
	m.failures++
	if m.failures <= failureThreshold {
		kind := "publicFailed"
		if !localOK {
			kind = "localFailed"
		}
		m.event(kind, fmt.Sprintf("%d/%d · %s", m.failures, failureThreshold, reason))
	}
	if m.failures < failureThreshold {
		return healthRecheck
	}
	if now.Before(m.cooldown) {
		return time.Minute
	}
	m.cooldown = now.Add(healthCooldown)
	m.retryLocked("Health check failed")
	return 0
}

// Keep only check outcomes, never tokens, URLs or response bodies.
type healthSample struct {
	At     time.Time `json:"at"`
	Result string    `json:"result"`
}

func (m *Manager) recordHealth(now time.Time, result string) {
	for len(m.samples) > 0 && now.Sub(m.samples[0].At) >= 24*time.Hour {
		m.samples = m.samples[1:]
	}
	m.samples = append(m.samples, healthSample{now, result})
}

func (m *Manager) healthSummary() map[string]int {
	totals := map[string]int{"ok": 0, "failed": 0, "unknown": 0}
	for _, s := range m.samples {
		if time.Since(s.At) < 24*time.Hour {
			totals[s.Result]++
		}
	}
	return totals
}

func (m *Manager) updateHealthLocked(localOK, publicOK bool, reason string) {
	now := time.Now()
	m.checked = &now
	m.localOK, m.publicOK = localOK, publicOK
	m.unverified = localOK && (reason == "DNS unavailable" || reason == "No public route")
	result := "failed"
	if m.unverified {
		result = "unknown"
	} else if publicOK {
		result = "ok"
	}
	m.recordHealth(now, result)
}
