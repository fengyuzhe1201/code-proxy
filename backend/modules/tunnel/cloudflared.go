package tunnel

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	Ngrok = "ngrok"
	Quick = "cloudflare-quick"
	Named = "cloudflare-named"
)

type Settings interface {
	GetSetting(string) string
	SetSetting(string, string) error
}

type Manager struct {
	monitor
	probes              sync.Map
	mu                  sync.Mutex
	store               Settings
	funnelPublic        bool
	dir, binDir         string
	mode, hostname      string
	state, message, url string
	gateway             http.Handler
	server              *http.Server
	cmd                 *exec.Cmd
	retry               *time.Timer
	retryDelay          time.Duration
	retryAt             time.Time
}

func validMode(mode string) bool {
	return mode == Ngrok || mode == Quick || mode == Named || mode == Funnel
}

func NewManager(dataDir string, store Settings) *Manager {
	home, _ := os.UserHomeDir()
	m := &Manager{store: store, dir: filepath.Join(home, ".config", "api-keys"), binDir: filepath.Join(dataDir, "bin"), mode: Ngrok, state: "stopped"}
	m.loadHistory(dataDir)
	if store != nil {
		if mode := store.GetSetting("tunnel_mode"); validMode(mode) {
			m.mode = mode
		}
		m.hostname = store.GetSetting("tunnel_hostname")
		if store.GetSetting("tunnel_limited") == "true" && (m.mode == Quick || m.mode == Named) {
			m.state = "rate_limited"
			m.message = limitMessage
		}
	}
	return m
}

func (m *Manager) save(k, v string) {
	if m.store != nil {
		if err := m.store.SetSetting(k, v); err != nil {
			log.Printf("[TUNNEL] Cannot persist %s", k)
		}
	}
}

func (m *Manager) AutoStart(gateway http.Handler) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gateway = gateway
	// A legacy Quick Tunnel preference must not publish through another account.
	if m.store != nil && m.store.GetSetting("tunnel_mode") == m.mode && m.store.GetSetting("tunnel_enabled") == "true" && m.state != "rate_limited" {
		_ = m.startLocked()
	}
}

func (m *Manager) stopLocked() {
	m.cancelMonitorLocked()
	m.reason = ""
	if m.retry != nil {
		m.retry.Stop()
		m.retry = nil
	}
	if m.cmd != nil {
		_ = m.cmd.Process.Kill()
		m.cmd = nil
	}
	if m.server != nil {
		_ = m.server.Close()
		m.server = nil
	}
	m.retryAt = time.Time{}
	m.state = "stopped"
	m.url = ""
	m.message = ""
	m.save("tunnel_url", "")
}

func (m *Manager) Shutdown() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cmd != nil || m.retry != nil {
		m.event("stopped", "Shutdown")
	}
	m.stopLocked()
}

func (m *Manager) disableLocked() {
	m.stopLocked()
	m.retryDelay = 0
	m.outage, m.cooldown = time.Time{}, time.Time{}
	m.save("tunnel_enabled", "false")
	m.save("tunnel_limited", "false")
}

func (m *Manager) failLocked(state, msg string) error {
	m.disableLocked()
	m.state = state
	m.message = msg
	if state == "rate_limited" {
		m.save("tunnel_limited", "true")
	}
	m.event(state, msg)
	return errors.New(msg)
}

func (m *Manager) binary(mode string) (string, error) {
	name := "cloudflared"
	if mode == Ngrok {
		name = "ngrok"
	} else if mode == Funnel {
		name = "tailscale"
	}
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}
	if path, err := exec.LookPath(filepath.Join(m.binDir, name)); err == nil {
		return path, nil
	}
	if mode == Funnel {
		if path, err := exec.LookPath("/Applications/Tailscale.app/Contents/MacOS/Tailscale"); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("Install %s and add it to PATH.", name)
}

// Validate the new connector before stopping a working tunnel.
func (m *Manager) prepare(mode string) (bin, token string, err error) {
	bin, err = m.binary(mode)
	if err != nil {
		return "", "", err
	}
	token, _ = m.token(mode)
	if tokenEnv(mode) != "" && token == "" {
		return "", "", errors.New("Configure a token before starting.")
	}
	if mode == Funnel {
		err = checkFunnel(bin)
	}
	return bin, token, err
}

func (m *Manager) startLocked() error {
	bin, token, err := m.prepare(m.mode)
	if errors.Is(err, errFunnelOffline) {
		m.retryLocked(err.Error())
		return err
	}
	if err != nil {
		return m.failLocked("error", err.Error())
	}
	return m.launchLocked(bin, token)
}

func (m *Manager) launchLocked(bin, token string) error {
	addr := "127.0.0.1:0"
	if m.mode == Named {
		addr = NamedOrigin
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return m.failLocked("error", "Cannot bind the local API listener. Check the port.")
	}
	origin := "http://" + listener.Addr().String()
	m.server = &http.Server{Addr: listener.Addr().String(), Handler: m.probeGateway(m.gateway), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	go m.server.Serve(listener)
	var cmd *exec.Cmd
	switch m.mode {
	case Ngrok:
		cmd = exec.Command(bin, "http", origin, "--inspect=false", "--log=stdout", "--log-format=json")
	case Funnel:
		// Foreground sessions are removed by tailscaled on disconnect. Never
		// use --bg, reset, or off: those can modify another service's routes.
		m.funnelPublic = false
		cmd = exec.Command(bin, "funnel", "--https=443", origin)
	case Quick:
		cmd = exec.Command(bin, "tunnel", "--url", origin)
	case Named:
		cmd = exec.Command(bin, "tunnel", "run")
	}
	// Only pass the selected credential to the connector.
	cmd.Env = []string{}
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		switch k {
		case "PATH", "HOME", "LANG", "TMPDIR", "USER", "SYSTEMROOT", "SystemRoot", "TEMP", "APPDATA", "LOCALAPPDATA", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "SSL_CERT_FILE":
			cmd.Env = append(cmd.Env, v)
		}
	}
	if m.mode == Funnel {
		cmd.Env = append(cmd.Env, "TAILSCALE_BE_CLI=1")
	}
	if env := tokenEnv(m.mode); env != "" {
		cmd.Env = append(cmd.Env, env+"="+token)
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return m.failLocked("error", "Cannot read connector output.")
	}
	cmd.Stderr = cmd.Stdout
	if err = cmd.Start(); err != nil {
		return m.failLocked("error", "Cannot start connector. Check executable permissions.")
	}
	m.cmd = cmd
	m.event("starting", fmt.Sprintf("PID %d", cmd.Process.Pid))
	m.state = "connecting"
	m.message = ""
	m.url = ""
	m.retryAt = time.Time{}
	m.save("tunnel_enabled", "true")
	timer := time.AfterFunc(90*time.Second, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.cmd == cmd && m.state == "connecting" {
			m.reason = "Startup timeout"
			_ = cmd.Process.Kill()
		}
	})
	go func() {
		scanner := bufio.NewScanner(pipe)
		scanner.Buffer(nil, 1024*1024)
		for scanner.Scan() {
			m.mu.Lock()
			if m.cmd == cmd {
				m.lineLocked(scanner.Text())
			}
			m.mu.Unlock()
		}
		if scanner.Err() != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		timer.Stop()
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.cmd != cmd {
			return
		}
		m.cmd = nil
		reason := m.reason
		if scanner.Err() != nil {
			reason = "Connector log read failed"
		}
		if reason == "" {
			reason = "Connector exited"
		}
		if cmd.ProcessState != nil {
			reason += " · " + cmd.ProcessState.String()
		}
		m.retryLocked(reason)
	}()
	return nil
}

func nextRetryDelay(previous time.Duration) time.Duration {
	if previous == 0 {
		return 5 * time.Second
	}
	return min(2*previous, 5*time.Minute)
}

const limitMessage = "Cloudflare rate limit (1015). Automatic retries stopped. Wait before retrying or switch to ngrok."
const NamedOrigin = "127.0.0.1:3457"

var limitCode = regexp.MustCompile(`\b1015\b`)
var quickURL = regexp.MustCompile(`https://[a-zA-Z0-9-]+\.trycloudflare\.com\b`)
var ngrokError = regexp.MustCompile(`ERR_NGROK_[0-9]+`)

func (m *Manager) lineLocked(line string) {
	var url string
	if m.mode == Funnel {
		url = m.funnelLineLocked(line)
	} else if m.mode == Ngrok {
		if code := ngrokError.FindString(line); code != "" {
			switch code {
			case "ERR_NGROK_103", "ERR_NGROK_105", "ERR_NGROK_107", "ERR_NGROK_108", "ERR_NGROK_121", "ERR_NGROK_4018", "ERR_NGROK_3208":
				m.failLocked("error", code+". Check your ngrok account and endpoint.")
			default:
				if m.reason != code {
					m.event("warning", code)
				}
				m.reason = code
			}
			return
		}
		var event struct{ Msg, URL string }
		if json.Unmarshal([]byte(line), &event) != nil || event.Msg != "started tunnel" || !validPublicURL(event.URL) {
			return
		}
		url = event.URL
	} else {
		if limitCode.MatchString(line) && (strings.Contains(strings.ToLower(line), "error") || strings.Contains(line, "ERR")) {
			m.failLocked("rate_limited", limitMessage)
			return
		}
		if m.mode == Named && (strings.Contains(strings.ToLower(line), "provided tunnel token is not valid") || strings.Contains(line, "Unauthorized: Invalid tunnel secret")) {
			m.failLocked("error", "Check the Cloudflare tunnel token.")
			return
		}
		if m.mode == Quick {
			url = quickURL.FindString(line)
		} else if strings.Contains(line, "Registered tunnel connection") {
			url = "https://" + m.hostname
		}
	}
	if url != "" && url != m.url {
		m.url = url
		m.state = "online"
		m.reason = ""
		m.event("online", "")
		m.monitorLocked()
		m.save("tunnel_url", url)
	}
}
