package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"time"
)

// Wait for the first text before allowing the handler to commit HTTP 200.
func streamTurn(parent context.Context, run func(context.Context, func(string) error) error) (<-chan Event, error) {
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	ready := make(chan error, 1)
	events := make(chan Event, 16)
	go func() {
		defer cancel()
		defer close(events)
		started := false
		emit := func(text string) error {
			if !started {
				started = true
				ready <- nil
			}
			select {
			case events <- Event{Type: "text", Text: text}:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		err := run(ctx, emit)
		if !started {
			ready <- err
			return
		}
		last := Event{Type: "done"}
		if err != nil {
			last = Event{Type: "error", Text: "Codex stream interrupted"}
		}
		select {
		case events <- last:
		case <-parent.Done():
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			return nil, err
		}
		return events, nil
	case <-parent.Done():
		return nil, parent.Err()
	}
}

type codexWorker struct {
	cmd    *exec.Cmd
	enc    *json.Encoder
	dec    *json.Decoder
	thread string
	used   map[string]struct{}
}

func (c *Codex) startWorker() (*codexWorker, error) {
	cmd := exec.Command("codex", "app-server", "--listen", "stdio://")
	cmd.Dir = c.workDir
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, fmt.Errorf("start Codex app-server: %w", err)
	}
	return &codexWorker{cmd: cmd, enc: json.NewEncoder(in), dec: json.NewDecoder(out)}, nil
}

func (w *codexWorker) close() {
	_ = w.cmd.Process.Kill()
	_ = w.cmd.Wait()
}

func (w *codexWorker) run(ctx context.Context, model, prompt string, emit func(string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = w.cmd.Process.Kill() })
	defer stop()
	return w.turn(model, prompt, emit)
}

type codexMessage struct {
	ID     json.RawMessage
	Method string
	Error  json.RawMessage
	Result struct {
		Status string
		Thread struct {
			ID        string
			Ephemeral bool
		}
		Sandbox struct{ Type string }
		Turn    struct{ ID string }
	}
	Params struct {
		ThreadID, TurnID, ItemID, Delta string
		Item                            struct{ ID, Type, Phase, Text string }
		Turn                            struct{ ID, Status string }
	}
}

// Only one request may be outstanding on a worker. Refuse server-initiated
// requests and never treat a stale response as permission to send a prompt.
func (w *codexWorker) receive() (codexMessage, error) {
	for {
		var m codexMessage
		if err := w.dec.Decode(&m); err != nil {
			return m, errors.New("Codex app-server disconnected or sent invalid JSON")
		}
		if m.Method != "" && len(m.ID) > 0 {
			if err := w.enc.Encode(map[string]any{"id": m.ID, "error": map[string]any{"code": -32601, "message": "Unsupported request"}}); err != nil {
				return m, err
			}
			continue
		}
		if len(m.Error) > 0 && string(m.Error) != "null" {
			return m, errors.New("Codex app-server rejected request")
		}
		return m, nil
	}
}

func (w *codexWorker) call(id int, method string, params any) (codexMessage, error) {
	if err := w.enc.Encode(map[string]any{"id": id, "method": method, "params": params}); err != nil {
		return codexMessage{}, err
	}
	for {
		m, err := w.receive()
		if err != nil {
			return m, err
		}
		if len(m.ID) == 0 {
			continue
		}
		if string(m.ID) != strconv.Itoa(id) {
			return m, errors.New("unexpected Codex response ID")
		}
		return m, nil
	}
}

func (w *codexWorker) initialize() error {
	if w.used != nil {
		return nil
	}
	info := map[string]string{"name": "code_proxy", "version": "1.0.0"}
	if _, err := w.call(1, "initialize", map[string]any{"clientInfo": info}); err != nil {
		return err
	}
	if err := w.enc.Encode(map[string]any{"method": "initialized", "params": struct{}{}}); err != nil {
		return err
	}
	w.used = make(map[string]struct{})
	return nil
}

func (w *codexWorker) startThread(model string) error {
	if err := w.initialize(); err != nil {
		return err
	}
	opts := map[string]any{"ephemeral": true, "sandbox": "read-only", "approvalPolicy": "never"}
	if model != "" {
		opts["model"] = model
	}
	m, err := w.call(2, "thread/start", opts)
	if err != nil {
		return err
	}
	thread := m.Result.Thread
	if thread.ID == "" || !thread.Ephemeral || m.Result.Sandbox.Type != "readOnly" {
		return errors.New("Codex did not confirm a temporary read-only thread")
	}
	if _, ok := w.used[thread.ID]; ok {
		return errors.New("Codex reused a previous thread ID")
	}
	w.used[thread.ID] = struct{}{}
	w.thread = thread.ID
	return nil
}

func (w *codexWorker) turn(model, prompt string, emit func(string) error) error {
	if w.thread == "" {
		if err := w.startThread(model); err != nil {
			return err
		}
	}
	input := []map[string]string{{"type": "text", "text": prompt}}
	result, err := w.call(3, "turn/start", map[string]any{"threadId": w.thread, "input": input})
	if err != nil {
		return err
	}
	turn := result.Result.Turn.ID
	if turn == "" {
		return errors.New("Codex returned no turn ID")
	}
	var item string
	var sent, answered bool
	for {
		m, err := w.receive()
		if err != nil {
			return err
		}
		p := m.Params
		if p.ThreadID != w.thread {
			continue
		}
		if m.Method == "turn/completed" && p.Turn.ID == turn {
			if p.Turn.Status != "completed" || !answered {
				return errors.New("Codex turn failed or returned no final answer")
			}
			return nil
		}
		if p.TurnID != turn {
			continue
		}
		switch m.Method {
		case "item/started":
			if p.Item.Type == "agentMessage" && p.Item.Phase == "final_answer" {
				item = p.Item.ID
				sent = false
			}
		case "item/agentMessage/delta":
			if item != "" && p.ItemID == item && p.Delta != "" {
				if err := emit(p.Delta); err != nil {
					return err
				}
				sent = true
			}
		case "item/completed":
			if p.Item.Type != "agentMessage" || p.Item.Phase == "commentary" {
				continue
			}
			// Older servers can omit the phase or return only a completed message.
			if !(sent && item == p.Item.ID) && p.Item.Text != "" {
				if err := emit(p.Item.Text); err != nil {
					return err
				}
			}
			answered = answered || p.Item.Text != "" || (sent && item == p.Item.ID)
			item = ""
			sent = false
		}
	}
}
