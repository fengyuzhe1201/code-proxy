package provider

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

const sessionIdle = 30 * time.Minute
const maxSessions = 8

var ErrSessionBusy = errors.New("Codex session already in use")
var ErrSessionLimit = errors.New("Codex session limit reached")

type SessionOptions struct {
	Idle  time.Duration
	Owner [32]byte
	ID    string
	Reset bool
}

type sessionKey struct {
	owner     [32]byte
	id, model string
}

type sessionPool struct {
	mu      sync.Mutex
	entries map[sessionKey]*codexSession
	closed  bool
}

// A leased session has one owner. Only the pool accesses its idle timer.
type codexSession struct {
	idle    time.Duration
	last    time.Time
	discard bool
	worker  *codexWorker
	timer   *time.Timer
	history [][32]byte
	system  [32]byte
}

func (s *codexSession) close() {
	if s.worker != nil {
		s.worker.close()
		s.worker = nil
	}
	s.history = nil
	s.system = [32]byte{}
}

func (p *sessionPool) acquire(k sessionKey, idle time.Duration) (*codexSession, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, errCodexClosed
	}
	if p.entries == nil {
		p.entries = make(map[sessionKey]*codexSession)
	}
	if s := p.entries[k]; s != nil {
		if s.timer == nil || !s.timer.Stop() {
			return nil, ErrSessionBusy
		}
		s.timer = nil
		s.idle = idle
		return s, nil
	}
	if len(p.entries) >= maxSessions {
		return nil, ErrSessionLimit
	}
	s := &codexSession{idle: idle}
	p.entries[k] = s
	return s, nil
}

func (p *sessionPool) release(k sessionKey, s *codexSession, keep bool) {
	p.mu.Lock()
	keep = keep && !p.closed && !s.discard
	if keep {
		s.last = time.Now()
		ttl := s.idle
		if ttl == 0 {
			ttl = sessionIdle
		}
		s.timer = time.AfterFunc(ttl, func() { p.release(k, s, false) })
	} else {
		delete(p.entries, k)
	}
	p.mu.Unlock()
	if !keep {
		s.close()
	}
}

// Update idle timers from the last completed turn. Zero invalidates all
// threads for this key, including active turns once they finish.
func (c *Codex) ConfigureSessions(owner [32]byte, idle time.Duration) {
	p := &c.sessions
	p.mu.Lock()
	var expired []*codexSession
	for k, s := range p.entries {
		if k.owner != owner {
			continue
		}
		s.idle = idle
		if idle == 0 {
			s.discard = true
		}
		if s.timer == nil || !s.timer.Stop() {
			continue
		}
		if left := idle - time.Since(s.last); left > 0 {
			s.timer.Reset(left)
		} else {
			delete(p.entries, k)
			expired = append(expired, s)
		}
	}
	p.mu.Unlock()
	for _, s := range expired {
		s.close()
	}
}

func fingerprint(role, text string) [32]byte {
	return sha256.Sum256([]byte(role + "\x00" + strings.TrimSpace(text)))
}

// Accept either a new message or a replay of the complete conversation.
// Only send the unseen suffix. Rebuild a forked history in a fresh thread.
func (s *codexSession) prepare(raw json.RawMessage, reset bool) string {
	var req chatRequest
	if err := json.Unmarshal(raw, &req); err != nil || len(req.Messages) == 0 {
		if reset {
			s.close()
		}
		system, user := ExtractPrompt(raw)
		return strings.TrimSpace(system + "\n\n" + user)
	}
	// Partition in place. Format only the unseen messages on a replay.
	msgs := req.Messages[:0]
	var instructions []message
	for _, m := range req.Messages {
		if m.Role == "system" {
			instructions = append(instructions, m)
		} else {
			msgs = append(msgs, m)
		}
	}
	system, _ := buildPrompt(instructions)
	sys := fingerprint("system", system)
	fresh := reset || s.worker == nil || (system != "" && sys != s.system)
	start := 0
	if !fresh && len(msgs) > 1 {
		for start < len(s.history) && start < len(msgs) {
			m := msgs[start]
			if s.history[start] != fingerprint(m.Role, extractContent(m.Content)) {
				break
			}
			start++
		}
		fresh = start != len(s.history) || start == len(msgs)
	}
	if fresh {
		s.close()
		start = 0
		s.system = sys
	}
	for _, m := range msgs[start:] {
		s.history = append(s.history, fingerprint(m.Role, extractContent(m.Content)))
	}
	_, suffix := buildPrompt(msgs[start:])
	if fresh || len(msgs) == 0 {
		return strings.TrimSpace(system + "\n\n" + suffix)
	}
	return suffix
}

func (c *Codex) sessionTurn(ctx context.Context, req *Request, model string) (<-chan Event, error) {
	opts := req.Session
	k := sessionKey{opts.Owner, opts.ID, model}
	start := time.Now()
	s, err := c.sessions.acquire(k, opts.Idle)
	if err != nil {
		return nil, err
	}
	return streamTurn(ctx, func(ctx context.Context, emit func(string) error) (err error) {
		defer func() { c.sessions.release(k, s, err == nil && ctx.Err() == nil) }()
		input := s.prepare(req.RawBody, opts.Reset)
		if input == "" {
			return errors.New("empty session input")
		}
		req.WorkerReused = s.worker != nil
		if s.worker == nil {
			s.worker, err = c.startWorker()
			if err != nil {
				return err
			}
		}
		req.AcquireMS = time.Since(start).Milliseconds()
		var reply strings.Builder
		err = s.worker.run(ctx, model, input, func(part string) error {
			reply.WriteString(part)
			return emit(part)
		})
		if err == nil {
			s.history = append(s.history, fingerprint("assistant", reply.String()))
		}
		return err
	})
}

// CloseSessions releases idle processes. Active turns clean up on release.
func (c *Codex) CloseSessions() {
	if c.workers != nil {
		c.workers.close()
	}
	p := &c.sessions
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	for k, s := range p.entries {
		if s.timer != nil && s.timer.Stop() {
			delete(p.entries, k)
			s.close()
		}
	}
}
