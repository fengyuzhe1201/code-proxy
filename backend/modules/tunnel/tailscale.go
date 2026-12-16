package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const Funnel = "tailscale-funnel"

// Check the local daemon before replacing a working connector. Do not
// configure login, enable tailnet features or reset existing Serve rules.
var errFunnelOffline = errors.New("Tailscale is offline. Waiting for the local daemon.")

func checkFunnel(bin string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	probe := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH"), "TAILSCALE_BE_CLI=1"}
		return cmd.Output()
	}
	status, err := probe("status", "--json")
	var node struct{ BackendState string }
	if json.Unmarshal(status, &node) != nil || node.BackendState == "Starting" || node.BackendState == "NoState" {
		return errFunnelOffline
	}
	if node.BackendState != "Running" || err != nil {
		return errors.New("Connect Tailscale on this device and sign in before starting Funnel.")
	}
	data, err := probe("funnel", "status", "--json")
	var cfg serveConfig
	if err != nil || json.Unmarshal(data, &cfg) != nil {
		return errors.New("Cannot read Funnel status. Check Tailscale CLI permissions and version.")
	}
	if cfg.usesHTTPS() {
		return errors.New("Tailscale Serve or Funnel already uses port 443. Existing routes were left unchanged.")
	}
	return nil
}

type serveConfig struct {
	TCP        map[string]json.RawMessage
	Web        map[string]json.RawMessage
	Foreground map[string]serveConfig
}

func (c serveConfig) usesHTTPS() bool {
	if _, ok := c.TCP["443"]; ok {
		return true
	}
	for host := range c.Web {
		if strings.HasSuffix(host, ":443") {
			return true
		}
	}
	for _, child := range c.Foreground {
		if child.usesHTTPS() {
			return true
		}
	}
	return false
}

var funnelURL = regexp.MustCompile(`^https://[a-zA-Z0-9.-]+\.ts\.net(:443)?/?$`)

// Only accept the public listener announcement, never an admin/login URL.
func (m *Manager) funnelLineLocked(line string) string {
	line = strings.TrimSpace(line)
	if line == "Available on the internet:" {
		m.funnelPublic = true
		return ""
	}
	if m.funnelPublic && funnelURL.MatchString(line) {
		return strings.TrimSuffix(strings.TrimSuffix(line, "/"), ":443")
	}
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(lower, "not enabled"), strings.Contains(lower, "enable funnel"), strings.Contains(lower, "funnel is not allowed"), strings.Contains(lower, "does not allow funnel"), strings.Contains(lower, "login.tailscale.com/f/funnel"):
		m.failLocked("error", "Enable Funnel, MagicDNS and HTTPS for this device in Tailscale, then start again.")
	case strings.Contains(lower, "already serving"), strings.Contains(lower, "already exists"), strings.Contains(lower, "already configured"), strings.Contains(lower, "already in use"):
		m.failLocked("error", "Tailscale port 443 is in use. Check tailscale funnel status.")
	case strings.Contains(lower, "permission denied"), strings.Contains(lower, "access denied"), strings.Contains(lower, "not logged in"), strings.Contains(lower, "needslogin"), strings.Contains(lower, "logged out"):
		m.failLocked("error", "Check Tailscale login and permission to manage Funnel on this device.")
	case strings.Contains(lower, "available within your tailnet"), strings.Contains(lower, "available on your tailnet"), strings.Contains(lower, "flag provided but not defined"):
		m.failLocked("error", "Public Funnel unavailable. Check your Tailscale version and tailnet policy.")
	}
	return ""
}
