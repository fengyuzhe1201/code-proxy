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
	historyPath       string
	events            []tunnelEvent
	cancel            context.CancelFunc
	checked           *time.Time
	localOK, publicOK bool
	failures          int
	cooldown          time.Time
	outage            time.Time
	reason            string
}

func (m *Manager) loadHistory(dir string) {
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
func (m *Manager) reachable(ctx context.Context, base string) (bool, string) {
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
	res, err := sendProbe(req, 10*time.Second)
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
	}
	m.checked = nil
	m.localOK, m.publicOK = false, false
	m.failures = 0
}

// A replacement URL starts a fresh check loop. Never apply an old result
// after stop, even if the same URL has already been advertised again.
func (m *Manager) monitorLocked() {
	m.cancelMonitorLocked()
	if m.server == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	cmd, url, origin := m.cmd, m.url, "http://"+m.server.Addr
	go func() {
		timer := time.NewTimer(8 * time.Second)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			localOK, reason := m.reachable(ctx, origin)
			publicOK := false
			if localOK {
				publicOK, reason = m.reachable(ctx, url)
			}
			m.mu.Lock()
			if ctx.Err() != nil {
				m.mu.Unlock()
				return
			}
			delay := m.healthLocked(cmd, url, localOK, publicOK, reason)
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
	now := time.Now()
	m.checked = &now
	m.localOK, m.publicOK = localOK, publicOK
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
