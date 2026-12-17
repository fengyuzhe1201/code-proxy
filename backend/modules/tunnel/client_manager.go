package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type routeInfo struct {
	Checking   bool      `json:"checking"`
	Recovering bool      `json:"recovering"`
	Reason     string    `json:"reason,omitempty"`
	Checked    time.Time `json:"checked,omitzero"`
	Next       time.Time `json:"next,omitzero"`
	Latency    int64     `json:"ms"`
	Open       bool      `json:"open"`
}

func (c *clientRoutes) ordered() []*clientRoute {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.routes // Immutable slice, replaced on edits.
}

func (r *clientRoute) probeNow() {
	select {
	case r.check <- struct{}{}:
	default:
	}
}

func (c *clientRoutes) checkAll() {
	for _, r := range c.ordered() {
		r.probeNow()
	}
}

func (c *clientRoutes) startMonitor(parent context.Context, r *clientRoute) {
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel
	go r.monitor(ctx, c.probeRoute, routeInterval, routeRetry)
}

// Keep existing circuits, connections and in-flight streams across priority edits.
func (c *clientRoutes) update(ctx context.Context, endpoints []endpoint) {
	old := make(map[string]*clientRoute)
	for _, r := range c.ordered() {
		old[r.host] = r
	}
	next := make([]*clientRoute, 0, len(endpoints))
	for _, item := range endpoints {
		host := clientHost(item.URL)
		r := old[host]
		if r == nil {
			r = newClientRoute(host)
			c.startMonitor(ctx, r)
			r.probeNow()
		}
		next = append(next, r)
		delete(old, host)
	}
	c.mu.Lock()
	c.routes = next
	c.mu.Unlock()
	for _, r := range old {
		r.cancel()
	}
}

type endpoint struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}
type clientConfig struct {
	Version   int        `json:"version"`
	Endpoints []endpoint `json:"endpoints"`
	Auto      bool       `json:"auto_start"`
}

const maxConfigBytes = 16 << 10

var invalidConfig = errors.New("clientInvalid")

func readClientConfig(reader io.Reader) (clientConfig, error) {
	var cfg clientConfig
	dec := json.NewDecoder(reader)
	dec.DisallowUnknownFields()
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF || cfg.Version != 1 || cfg.Endpoints == nil || len(cfg.Endpoints) > 4 || len(cfg.Endpoints) == 0 && cfg.Auto {
		return clientConfig{}, invalidConfig
	}
	seen := map[string]bool{}
	for i, item := range cfg.Endpoints {
		name := strings.TrimSpace(item.Name)
		host := clientHost(item.URL)
		if host == "" || seen[host] || name == "" || len([]rune(name)) > 64 || strings.ContainsAny(name, "\n\r\x00") {
			return clientConfig{}, invalidConfig
		}
		seen[host] = true
		cfg.Endpoints[i] = endpoint{name, "https://" + host + "/v1"}
	}
	return cfg, nil
}

type clientManager struct {
	mu     sync.Mutex
	path   string
	config clientConfig
	issue  string
	ctx    context.Context
	cancel context.CancelFunc
	server *http.Server
	routes *clientRoutes
	addr   string
}

func newClientManager(dir string) *clientManager {
	m := &clientManager{path: filepath.Join(dir, "client.json"), addr: clientAddr, config: clientConfig{Version: 1, Endpoints: []endpoint{}}}
	file, err := os.Open(m.path)
	if err == nil {
		defer file.Close()
		if cfg, e := readClientConfig(http.MaxBytesReader(nil, file, maxConfigBytes)); e == nil {
			m.config = cfg
		} else {
			m.issue = "clientInvalid"
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		m.issue = "clientStorage"
	}
	return m
}

func (m *clientManager) save(cfg clientConfig) error {
	if m.routes != nil && len(cfg.Endpoints) == 0 {
		return errors.New("clientStopFirst")
	}
	f, err := os.CreateTemp(filepath.Dir(m.path), ".client-*")
	if err != nil {
		return errors.New("clientStorage")
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(cfg)
	closeErr := f.Close()
	if err != nil || closeErr != nil || os.Rename(f.Name(), m.path) != nil {
		return errors.New("clientStorage")
	}
	m.config = cfg
	if m.routes != nil {
		m.routes.update(m.ctx, cfg.Endpoints)
	}
	m.issue = ""
	return nil
}

func (m *clientManager) autoStart() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.config.Auto {
		if err := m.start(); err != nil {
			m.issue = err.Error()
		}
	}
}

func (m *clientManager) start() error {
	if m.server != nil {
		return nil
	}
	var origins []string
	for _, ep := range m.config.Endpoints {
		origins = append(origins, ep.URL)
	}
	c, err := newClientRoutes(origins)
	if err != nil {
		return invalidConfig
	}
	listener, err := net.Listen("tcp", m.addr)
	if err != nil {
		return errors.New("clientPortBusy")
	}
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.routes = c
	m.issue = ""
	s := clientServer(c)
	m.server = s
	c.monitorRoutes(m.ctx)
	c.checkAll()
	go func() {
		if err := s.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			m.mu.Lock()
			defer m.mu.Unlock()
			if m.server == s {
				m.stopLocked()
				m.issue = "clientListenerFailed"
			}
		}
	}()
	return nil
}

func (m *clientManager) stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

func (m *clientManager) stopLocked() {
	if m.server == nil {
		return
	}
	m.cancel()
	m.server.Close()
	m.routes.transport.CloseIdleConnections()
	m.server = nil
	m.routes = nil
}

func (m *clientManager) status() map[string]any {
	health := map[string]routeInfo{}
	selected, last := "", ""
	if m.routes != nil {
		for _, r := range m.routes.ordered() {
			r.mu.Lock()
			v := r.info
			v.Open = r.isOpen()
			r.mu.Unlock()
			url := "https://" + r.host + "/v1"
			health[url] = v
			if selected == "" && !v.Open {
				selected = url
			}
			if m.routes.last.Load() == r {
				last = url
			}
		}
	}
	return map[string]any{"config": m.config, "running": m.server != nil, "health": health, "selected": selected, "last": last, "issue": m.issue, "base_url": "http://" + m.addr + "/v1"}
}

func (m *clientManager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	fail := func(code int, msg string) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
	if !local(r) {
		fail(403, "clientLocalOnly")
		return
	}
	action := r.Method + " " + r.URL.Path
	var cfg clientConfig
	if action == "PUT /api/client/config" {
		var err error
		cfg, err = readClientConfig(http.MaxBytesReader(w, r.Body, maxConfigBytes))
		if err != nil {
			fail(400, err.Error())
			return
		}
	}
	result, err := m.apply(action, cfg)
	if err != nil {
		fail(409, err.Error())
		return
	}
	if result == nil {
		fail(404, "clientUnknown")
		return
	}
	json.NewEncoder(w).Encode(result)
}

// Snapshot state under the lock before writing to a potentially slow client.
func (m *clientManager) apply(action string, cfg clientConfig) (map[string]any, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var err error
	switch action {
	case "GET /api/client/status":
	case "PUT /api/client/config":
		err = m.save(cfg)
	case "POST /api/client/start":
		err = m.start()
	case "POST /api/client/stop":
		m.stopLocked()
	case "POST /api/client/check":
		if m.routes != nil {
			m.routes.checkAll()
		}
	default:
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return m.status(), nil
}
