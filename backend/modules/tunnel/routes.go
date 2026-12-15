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
)

func (m *Manager) keyPath(mode string) string {
	if mode == Ngrok {
		return filepath.Join(m.dir, "ngrok.key")
	}
	return filepath.Join(m.dir, "cloudflare-tunnel.key")
}

func (m *Manager) token(mode string) (string, string) {
	if mode == Quick {
		return "", ""
	}
	env := "NGROK_AUTHTOKEN"
	if mode == Named {
		env = "TUNNEL_TOKEN"
	}
	if value := strings.TrimSpace(os.Getenv(env)); value != "" {
		return value, "environment"
	}
	if data, err := os.ReadFile(m.keyPath(mode)); err == nil {
		if value := strings.TrimSpace(strings.TrimPrefix(string(data), "\ufeff")); value != "" {
			return value, "file"
		}
	}
	if mode == Named && m.store != nil {
		if value := m.store.GetSetting("tunnel_token"); value != "" {
			return value, "legacy"
		}
	}
	return "", ""
}

func (m *Manager) writeToken(mode, value string) error {
	if mode != Ngrok && mode != Named {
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

func (m *Manager) activate(mode, host string) error {
	if mode == "" {
		mode = m.mode
	}
	if !validMode(mode) {
		return errors.New("Unknown tunnel mode.")
	}
	if mode == Named && (!hostnamePattern.MatchString(host) || len(host) > 253) {
		return errors.New("Enter the public hostname without https:// or a path.")
	}
	if _, err := m.binary(mode); err != nil {
		return err
	}
	if token, _ := m.token(mode); mode != Quick && token == "" {
		return errors.New("Configure a token first.")
	}
	if m.cmd != nil && m.mode == mode && (mode != Named || host == m.hostname) {
		return nil
	}
	m.disableLocked()
	m.mode = mode
	m.save("tunnel_mode", mode)
	if mode == Named {
		m.hostname = host
		m.save("tunnel_hostname", host)
	}
	return m.startLocked()
}

func (m *Manager) status() map[string]any {
	_, ng := m.token(Ngrok)
	_, cf := m.token(Named)
	_, ngErr := m.binary(Ngrok)
	_, cfErr := m.binary(Quick)
	return map[string]any{
		"mode": m.mode, "state": m.state, "running": m.cmd != nil, "url": m.url, "message": m.message,
		"hostname": m.hostname, "origin": "http://" + NamedOrigin, "retry_at": m.retryAt,
		"tokens":    map[string]string{Ngrok: ng, Named: cf},
		"installed": map[string]bool{Ngrok: ngErr == nil, Quick: cfErr == nil, Named: cfErr == nil},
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

func (m *Manager) RegisterRoutes(mux *http.ServeMux) {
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
		var req struct{ Mode, Hostname, Token string }
		if r.Method != "GET" && r.ContentLength != 0 {
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req) != nil {
				fail(400, "Invalid request.")
				return
			}
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		var err error
		switch r.Method + " " + r.URL.Path {
		case "GET /api/tunnel/status":
		case "POST /api/tunnel/enable":
			err = m.activate(req.Mode, strings.TrimSpace(req.Hostname))
		case "POST /api/tunnel/disable":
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
