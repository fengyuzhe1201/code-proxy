package provider

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSessionLease(t *testing.T) {
	var p sessionPool
	k := sessionKey{id: "A", model: "m"}
	a, _ := p.acquire(k, 0)
	if _, err := p.acquire(k, 0); err != ErrSessionBusy {
		t.Fatal("overlapping turns")
	}
	for _, other := range []sessionKey{{id: "B", model: "m"}, {id: "A", model: "n"}, {id: "A", model: "m", owner: [32]byte{1}}} {
		b, err := p.acquire(other, 0)
		if err != nil || b == a {
			t.Fatal("cross-session reuse")
		}
		p.release(other, b, false)
	}
	p.release(k, a, true)
	if b, err := p.acquire(k, 20*time.Millisecond); err != nil || a != b {
		t.Fatal("reuse failed")
	}
	p.release(k, a, true)
	deadline := time.Now().Add(time.Second)
	for {
		p.mu.Lock()
		empty := len(p.entries) == 0
		p.mu.Unlock()
		if empty {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("session not expired")
		}
		time.Sleep(time.Millisecond)
	}
}
func TestSessionHistory(t *testing.T) {
	var s codexSession
	s.prepare([]byte(`{"messages":[{"role":"user","content":"A"}]}`), false)
	s.history = append(s.history, fingerprint("assistant", "B"))
	s.worker = &codexWorker{}
	got := s.prepare([]byte(`{"messages":[{"role":"user","content":"A"},{"role":"assistant","content":"B"},{"role":"user","content":"C"}]}`), false)
	if got != "C" {
		t.Fatal(got)
	}
	if s.prepare([]byte(`{"messages":[{"role":"user","content":"D"}]}`), false) != "D" {
		t.Fatal("incremental input")
	}
}
func TestSessionRepeatTurn(t *testing.T) {
	var sent bytes.Buffer
	w := codexWorker{enc: json.NewEncoder(&sent), dec: json.NewDecoder(strings.NewReader(handshake + answer + completed + handshake[strings.Index(handshake, `{"id":3`):] + answer + completed))}
	for _, msg := range []string{"one", "two"} {
		if err := w.turn("model", msg, func(string) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Count(sent.String(), "thread/start") != 1 || strings.Count(sent.String(), "turn/start") != 2 {
		t.Fatal(sent.String())
	}
}

func TestConfigureSessions(t *testing.T) {
	c := new(Codex)
	p := &c.sessions
	defer c.CloseSessions()
	a := sessionKey{owner: [32]byte{1}}
	b := sessionKey{owner: [32]byte{2}}
	x, _ := p.acquire(a, time.Hour)
	y, _ := p.acquire(b, time.Hour)
	p.release(a, x, true)
	p.release(b, y, true)
	c.ConfigureSessions(a.owner, time.Nanosecond)
	z, _ := p.acquire(a, time.Hour)
	if z == x {
		t.Fatal("shorter timeout ignored")
	}
	c.ConfigureSessions(a.owner, 0)
	p.release(a, z, true)
	w, _ := p.acquire(a, time.Hour)
	if w == z {
		t.Fatal("active reset ignored")
	}
	p.release(a, w, true)
	c.ConfigureSessions(a.owner, 0)
	if len(p.entries) != 1 || p.entries[b] != y {
		t.Fatal("reset affected another key")
	}
}

func TestSessionSystemReplay(t *testing.T) {
	var s codexSession
	input := json.RawMessage(`{"messages":[{"role":"system","content":"rules"},{"role":"user","content":"hello"}]}`)
	if got := s.prepare(input, false); got != "rules\n\nhello" {
		t.Fatal(got)
	}
	s.worker = &codexWorker{}
	s.history = append(s.history, fingerprint("assistant", "hi"))
	replay := json.RawMessage(`{"messages":[{"role":"system","content":"rules"},{"role":"user","content":"hello"},{"role":"assistant","content":"hi"},{"role":"user","content":"next"}]}`)
	if got := s.prepare(replay, false); got != "next" {
		t.Fatal(got)
	}
}
