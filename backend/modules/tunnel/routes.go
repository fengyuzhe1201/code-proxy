package tunnel

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func (m *Manager) keyPath(mode string) string {
	if mode == Ngrok {
		return filepath.Join(m.dir, "ngrok.key")
	}
	return filepath.Join(m.dir, "cloudflare-tunnel.key")
}

func tokenEnv(mode string) string {
	switch mode {
	case Ngrok:
		return "NGROK_AUTHTOKEN"
	case Named:
		return "TUNNEL_TOKEN"
	default:
		return ""
	}
}

func readKey(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff"))
}

func (m *Manager) token(mode string) (string, string) {
	env := tokenEnv(mode)
	if env == "" {
		return "", ""
	}
	if value := strings.TrimSpace(os.Getenv(env)); value != "" {
		return value, "environment"
	}
	if value := readKey(m.keyPath(mode)); value != "" {
		return value, "file"
	}
	if mode == Named && m.store != nil {
		if value := m.store.GetSetting("tunnel_token"); value != "" {
			return value, "legacy"
		}
	}
	return "", ""
}

func (m *Manager) writeToken(mode, value string) error {
	if tokenEnv(mode) == "" {
		return errors.New("Invalid token provider.")
	}
	_, source := m.token(mode)
	if source == "environment" {
		return errors.New("Update the environment variable and restart Code Proxy.")
	}
	if m.mode == mode && (m.cmd != nil || m.retry != nil) {
		return errors.New("Stop this tunnel before changing its token.")
	}
	path := m.keyPath(mode)
	if value == "" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return errors.New("Cannot remove token file.")
		}
	} else {
		if strings.ContainsAny(value, " \r\n\t\x00") || len(value) > 8192 {
			return errors.New("Paste only the token.")
		}
		if err := os.MkdirAll(m.dir, 0700); err != nil {
			return errors.New("Cannot create token directory.")
		}
		tmp, err := os.CreateTemp(m.dir, ".tunnel-*")
		if err != nil {
			return errors.New("Cannot create token file.")
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.WriteString(value)
		closeErr := tmp.Close()
		if err != nil || closeErr != nil || os.Rename(tmp.Name(), path) != nil {
			return errors.New("Cannot save token file.")
		}
	}
	if mode == Named && m.store != nil && m.store.GetSetting("tunnel_token") != "" {
		return m.store.SetSetting("tunnel_token", "")
	}
	return nil
}

var hostnamePattern = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z]{2,63}$`)

func (m *Manager) activate(host string) error {
	mode := m.mode
	if mode == Named && (!hostnamePattern.MatchString(host) || len(host) > 253) {
		return errors.New("Enter the public hostname without https:// or a path.")
	}
	if m.cmd != nil && (mode != Named || host == m.hostname) {
		return nil
	}
	bin, token, err := m.prepare(mode)
	if err != nil {
		return err
	}
	if m.cmd != nil || m.retry != nil {
		m.event("stopped", "")
	}
	m.disableLocked()

	if mode == Named {
		m.hostname = host
		m.save("tunnel_hostname", host)
	}
	return m.launchLocked(bin, token)
}

func (m *Manager) status() map[string]any {
	return map[string]any{
		"health_24h": m.healthSummary(), "unverified": m.unverified,
		"diagnostics": m.selector.snapshot(), "checked_at": m.checked, "local_ok": m.localOK, "public_ok": m.publicOK, "failures": m.failures,
		"mode": m.mode, "state": m.state, "running": m.cmd != nil, "url": m.url, "message": m.message,
		"hostname": m.hostname, "origin": "http://" + NamedOrigin, "retry_at": m.retryAt,
	}
}

func local(r *http.Request) bool {
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	host := r.URL.Hostname()
	if host == "" {
		host = (&url.URL{Host: r.Host}).Hostname()
	}
	if !net.ParseIP(peer).IsLoopback() || !(host == "localhost" || net.ParseIP(host).IsLoopback()) {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host != r.Host {
			return false
		}
	}
	return r.Header.Get("Sec-Fetch-Site") != "cross-site"
}

func (f *Fleet) RegisterRoutes(mux *http.ServeMux) {
	mux.Handle("/api/client/", f.client)
	mux.HandleFunc("/api/tunnel/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		fail := func(status int, msg string) {
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(map[string]string{"error": msg})
		}
		if !local(r) {
			fail(403, "Manage tunnels from localhost.")
			return
		}
		var req struct {
			checkRequest
			Hostname, Token string
		}
		if r.Method != "GET" && r.ContentLength != 0 {
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req) != nil {
				fail(400, "Invalid request.")
				return
			}
		}
		action := r.Method + " " + r.URL.Path
		switch action {
		case "GET /api/tunnel/history":
			m := f.instances[r.URL.Query().Get("mode")]
			if m == nil {
				fail(400, "Select a tunnel mode.")
				return
			}
			m.mu.Lock()
			samples := make([]healthSample, 0, len(m.samples))
			for _, item := range m.samples {
				if time.Since(item.At) < 24*time.Hour {
					samples = append(samples, item)
				}
			}
			m.mu.Unlock()
			json.NewEncoder(w).Encode(samples)
			return
		case "GET /api/tunnel/logs":
			f.history.lock.Lock()
			events := append([]tunnelEvent{}, f.history.events...)
			f.history.lock.Unlock()
			json.NewEncoder(w).Encode(events)
			return
		case "GET /api/tunnel/status":
			json.NewEncoder(w).Encode(f.status())
			return
		}
		m := f.instances[req.Mode]
		if action == "POST /api/tunnel/test" && req.Mode == "local" {
			m = f.instances[Ngrok]
		}
		if action == "POST /api/tunnel/test" && req.Mode == "client" {
			f.client.mu.Lock()
			status := f.client.status()
			req.clientAddress = f.client.addr
			f.client.mu.Unlock()
			if status["running"] == true && req.URL != "" && status["selected"] == req.URL+"/v1" {
				for _, candidate := range f.instances {
					candidate.mu.Lock()
					match := candidate.url == req.URL && candidate.state == "online"
					candidate.mu.Unlock()
					if match {
						m = candidate
						break
					}
				}
			}
		}
		if m == nil {
			fail(400, "Select a tunnel mode.")
			return
		}
		if action == "POST /api/tunnel/diagnostics" {
			host := m.diagnosticHost(req.Mode, req.URL)
			if host == "" {
				fail(409, "Reconnect the selected tunnel before testing.")
				return
			}
			if !m.diagnostics.TryLock() {
				fail(429, "Diagnostics already running.")
				return
			}
			defer m.diagnostics.Unlock()
			m.mu.Lock()
			s := m.selector
			m.mu.Unlock()
			if s == nil || s.host != host {
				fail(409, "Tunnel changed.")
				return
			}
			report := s.refresh()
			m.mu.Lock()
			if report == nil || m.selector != s || m.server == nil {
				m.mu.Unlock()
				fail(409, "Tunnel changed.")
				return
			}
			origin := "http://" + m.server.Addr
			m.mu.Unlock()
			publicOK, reason := report.result()
			localOK := publicOK
			if !publicOK {
				localOK, _ = m.challenge(s.ctx, origin, nil)
			}
			m.mu.Lock()
			if m.selector != s || s.snapshot() != report {
				m.mu.Unlock()
				fail(409, "Tunnel changed.")
				return
			}
			if publicOK {
				m.healthLocked(m.cmd, m.url, true, true, "")
			} else {
				// Manual failures never advance the automatic restart counter.
				m.updateHealthLocked(localOK, false, reason)
			}
			m.mu.Unlock()
			json.NewEncoder(w).Encode(report)
			return
		}
		if action == "POST /api/tunnel/test" {
			result, err := m.check(r.Context(), req.checkRequest)
			if err != nil {
				fail(400, err.Error())
				return
			}
			json.NewEncoder(w).Encode(result)
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		var err error
		switch action {
		case "POST /api/tunnel/enable":
			err = m.activate(strings.TrimSpace(req.Hostname))
		case "POST /api/tunnel/disable":
			if m.cmd != nil || m.retry != nil {
				m.event("stopped", "")
			}
			m.disableLocked()
		case "PUT /api/tunnel/token":
			value := strings.TrimSpace(req.Token)
			if value == "" {
				fail(400, "Token required.")
				return
			}
			err = m.writeToken(req.Mode, value)
		case "DELETE /api/tunnel/token":
			err = m.writeToken(req.Mode, "")
		default:
			fail(404, "Unknown tunnel action.")
			return
		}
		if err != nil {
			fail(400, err.Error())
			return
		}
		json.NewEncoder(w).Encode(m.status())
	})
}
