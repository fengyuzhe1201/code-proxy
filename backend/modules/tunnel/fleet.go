package tunnel

import (
	"maps"
	"net/http"
	"os"
	"path/filepath"
)

var modes = [...]string{Ngrok, Quick, Named, Funnel}

// The registry is immutable after construction. Each instance owns its own
// listener, process, probes, retry timer, selector and lifecycle lock.
type Fleet struct {
	client    *clientManager
	instances map[string]*Manager
	history   *history
}

func NewFleet(dataDir string, store Settings) *Fleet {
	f := &Fleet{instances: make(map[string]*Manager), history: &history{}}
	f.client = newClientManager(dataDir)
	f.history.loadHistory(dataDir)
	home, _ := os.UserHomeDir()
	for _, mode := range modes {
		m := &Manager{mode: mode, state: "stopped", store: store, dir: filepath.Join(home, ".config", "api-keys"), binDir: filepath.Join(dataDir, "bin"), history: f.history}
		if mode == Named && store != nil {
			m.hostname = store.GetSetting("tunnel_hostname")
		}
		if (mode == Quick || mode == Named) && m.flag("limited") {
			m.state = "rate_limited"
			m.message = limitMessage
		}
		f.instances[mode] = m
	}
	return f
}

// Only the explicitly selected legacy connector inherits global settings.
// A per-mode false must override a previous true, including after restart.
func (m *Manager) flag(name string) bool {
	if m.store == nil {
		return false
	}
	value := m.store.GetSetting("tunnel_" + m.mode + "_" + name)
	if value == "" && m.store.GetSetting("tunnel_mode") == m.mode {
		value = m.store.GetSetting("tunnel_" + name)
	}
	return value == "true"
}

func (f *Fleet) AutoStart(gateway http.Handler) {
	f.client.autoStart()
	for _, mode := range modes {
		f.instances[mode].AutoStart(gateway)
	}
}
func (f *Fleet) Shutdown() {
	f.client.stop()
	for _, mode := range modes {
		f.instances[mode].Shutdown()
	}
}

func (f *Fleet) status() map[string]any {
	instances := make(map[string]map[string]any, len(modes))
	primary := Ngrok
	for _, mode := range modes {
		m := f.instances[mode]
		m.mu.Lock()
		instances[mode] = m.status()
		m.mu.Unlock()
		if instances[primary]["state"] != "online" && instances[mode]["state"] == "online" {
			primary = mode
		}
	}
	// Preserve the single-endpoint summary for existing read-only clients.
	result := maps.Clone(instances[primary])
	result["instances"] = instances
	tokens := map[string]string{}
	installed := map[string]bool{}
	for _, mode := range modes {
		m := f.instances[mode]
		_, err := m.binary(mode)
		installed[mode] = err == nil
		if tokenEnv(mode) != "" {
			_, tokens[mode] = m.token(mode)
		}
	}
	result["tokens"] = tokens
	result["installed"] = installed
	result["hostname"] = instances[Named]["hostname"]
	return result
}
