package tunnel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

const probePrefix = "Bearer cp-probe-"

// IsAPIRequest limits both sides of a tunnel to the same exact public routes.
func IsAPIRequest(r *http.Request) bool {
	switch r.Method + " " + r.URL.EscapedPath() {
	case "GET /v1/models", "POST /v1/chat/completions":
		return true
	default:
		return false
	}
}

func validPublicURL(base string) bool {
	host, ok := strings.CutPrefix(base, "https://")
	return ok && hostnamePattern.MatchString(host)
}

func noRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

func (m *Manager) sendProbe(req *http.Request, timeout time.Duration) (*http.Response, error) {
	client := http.Client{Timeout: timeout, CheckRedirect: noRedirect}
	if req.URL.Scheme == "https" {
		m.mu.Lock()
		s := m.selector
		m.mu.Unlock()
		if s == nil || s.host != req.URL.Hostname() {
			return nil, errors.New("tunnel changed")
		}
		client.Transport = s.transport
	}
	return client.Do(req)
}

func (m *Manager) bindProbe(req *http.Request, p probe) string {
	auth := probePrefix + rand.Text()
	m.probes.Store(auth, p)
	req.Header.Set("Authorization", auth)
	return auth
}

// A probe is single-use and bound to one exact request. The real key stays
// on this machine and is still checked by the regular public API middleware.
type probe struct {
	method, path, key string
	body              []byte
}

func (m *Manager) probeGateway(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if strings.HasPrefix(auth, probePrefix) {
			value, ok := m.probes.LoadAndDelete(auth)
			if !ok {
				http.Error(w, "Expired probe", 401)
				return
			}
			p := value.(probe)
			body, err := io.ReadAll(io.LimitReader(r.Body, int64(len(p.body)+1)))
			if err != nil || r.Method != p.method || r.URL.RequestURI() != p.path || !bytes.Equal(body, p.body) {
				http.Error(w, "Invalid probe", 401)
				return
			}
			if p.key == "" {
				w.Header().Set("Cache-Control", "no-store")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.Header.Set("Authorization", "Bearer "+p.key)
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

type checkRequest struct {
	Mode, URL, Kind, Model, KeyID string
	clientAddress                 string // Set by the fleet only, never decoded from JSON.
}
type checkResult struct {
	FirstTextMS int64    `json:"first_text_ms,omitempty"`
	Message     string   `json:"message"`
	Models      []string `json:"models,omitempty"`
}

func (m *Manager) check(ctx context.Context, q checkRequest) (checkResult, error) {
	var result checkResult
	m.mu.Lock()
	base, mode := m.url, m.mode
	viaClient := q.Mode == "client"
	ready := m.state == "online" && (q.Mode == m.mode || viaClient) && q.URL == base
	m.mu.Unlock()
	localTest := q.Mode == "local"
	if localTest {
		// Derive the loopback destination from the accepting socket, never a submitted URL.
		addr, ok := ctx.Value(http.LocalAddrContextKey).(*net.TCPAddr)
		if !ok || !addr.IP.IsLoopback() || q.URL != "" || q.KeyID == "" {
			return result, errors.New("Test locally from the loopback dashboard with an active key.")
		}
		base = "http://" + addr.String()
	} else if !ready || !validPublicURL(base) {
		return result, errors.New("Reconnect the selected tunnel before testing.")
	}
	if viaClient {
		// Only send a bound, single-use probe through the managed loopback client.
		if q.KeyID == "" {
			return result, errors.New("Choose an active API key.")
		}
		if q.clientAddress == "" {
			return result, errors.New("Client unavailable.")
		}
		base = "http://" + q.clientAddress
	}
	p := probe{method: "GET", path: "/v1/models"}
	stream := q.Kind == "sse"
	switch q.Kind {
	case "models":
	case "chat", "sse":
		if stream && (q.Mode == Quick || viaClient && mode == Quick) {
			return result, errors.New("Quick Tunnels do not support SSE.")
		}
		if strings.TrimSpace(q.Model) == "" || len(q.Model) > 256 {
			return result, errors.New("Select a model first.")
		}
		p.method, p.path = "POST", "/v1/chat/completions"
		p.body, _ = json.Marshal(map[string]any{"model": q.Model, "stream": stream, "messages": []map[string]string{{"role": "user", "content": "Reply only with PONG"}}})
	default:
		return result, errors.New("Unknown test.")
	}
	if q.KeyID != "" {
		store, ok := m.store.(interface{ ActiveKey(string) (string, error) })
		if !ok {
			return result, errors.New("API key storage unavailable.")
		}
		key, err := store.ActiveKey(q.KeyID)
		if err != nil || key == "" {
			return result, errors.New("Choose an active API key.")
		}
		p.key = key
	} else {
		p.key = readKey(filepath.Join(m.dir, "code-proxy.key"))
	}
	if p.key == "" || strings.ContainsAny(p.key, " \r\n\t") {
		return result, errors.New("Save a Code Proxy API key in ~/.config/api-keys/code-proxy.key first.")
	}
	req, err := http.NewRequestWithContext(ctx, p.method, base+p.path, bytes.NewReader(p.body))
	if err != nil {
		return result, errors.New("Invalid tunnel address.")
	}
	var auth string
	if localTest {
		req.Header.Set("Authorization", "Bearer "+p.key)
	} else {
		auth = m.bindProbe(req, p)
		defer m.probes.Delete(auth)
	}
	if q.Mode == Ngrok {
		req.Header.Set("ngrok-skip-browser-warning", "1")
	}
	if p.method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	started := time.Now()
	resp, err := m.sendProbe(req, 90*time.Second)
	if err != nil {
		return result, errors.New("Request failed. Check the API address and connection.")
	}
	defer resp.Body.Close()
	if _, unused := m.probes.Load(auth); !localTest && unused {
		return result, fmt.Errorf("HTTP %d · Request did not reach this gateway. Check the route and access rules.", resp.StatusCode)
	}
	if resp.StatusCode == 401 {
		return result, errors.New("API key rejected. Check the active key in API Keys.")
	}
	if resp.StatusCode != 200 {
		return result, fmt.Errorf("HTTP %d · Check the provider and model.", resp.StatusCode)
	}
	result, err = readCheck(q.Kind, resp, started)
	if err == nil && q.Kind == "models" {
		if localTest {
			result.Message = fmt.Sprintf("Local API reached · %d models", len(result.Models))
		} else {
			result.Message = fmt.Sprintf("HTTPS and API key verified · %d models", len(result.Models))
		}
	}
	return result, err
}

func readCheck(kind string, resp *http.Response, started time.Time) (checkResult, error) {
	var result checkResult
	body := io.LimitReader(resp.Body, 4<<20)
	if kind == "models" {
		var list struct{ Data []struct{ ID string } }
		if json.NewDecoder(body).Decode(&list) != nil || list.Data == nil {
			return result, errors.New("Invalid model list.")
		}
		for _, item := range list.Data {
			if item.ID != "" {
				result.Models = append(result.Models, item.ID)
			}
		}
		return result, nil
	}
	type reply struct {
		Choices []struct{ Message, Delta struct{ Content string } }
	}
	if kind == "chat" {
		var msg reply
		if json.NewDecoder(body).Decode(&msg) != nil || len(msg.Choices) == 0 || strings.TrimSpace(msg.Choices[0].Message.Content) != "PONG" {
			return result, errors.New("Chat did not return PONG.")
		}
		result.Message = "Chat returned PONG"
		return result, nil
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		return result, errors.New("Expected an SSE response.")
	}
	scanner := bufio.NewScanner(body)
	var answer strings.Builder
	for scanner.Scan() {
		line, ok := strings.CutPrefix(scanner.Text(), "data:")
		if !ok {
			continue
		}
		if strings.TrimSpace(line) == "[DONE]" {
			if strings.TrimSpace(answer.String()) == "PONG" {
				result.Message = "SSE returned PONG and [DONE]"
				return result, nil
			}
			break
		}
		var msg reply
		if json.Unmarshal([]byte(line), &msg) != nil {
			break
		}
		if len(msg.Choices) > 0 {
			if answer.Len() == 0 && msg.Choices[0].Delta.Content != "" {
				result.FirstTextMS = max(1, time.Since(started).Milliseconds())
			}
			answer.WriteString(msg.Choices[0].Delta.Content)
		}
	}
	return result, errors.New("Incomplete SSE response. Expected PONG followed by [DONE].")
}
