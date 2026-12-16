package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

func (c *Codex) stream(ctx context.Context, model, prompt string) (<-chan Event, error) {
	return streamTurn(ctx, func(ctx context.Context, emit func(string) error) error {
		worker, err := c.startWorker()
		if err != nil {
			return err
		}
		defer worker.close()
		return worker.run(ctx, model, prompt, emit)
	})
}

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

func (w *codexWorker) turn(model, prompt string, emit func(string) error) error {
	enc, dec := w.enc, w.dec
	thread := w.thread
	send := func(id int, method string, params any) error {
		msg := map[string]any{"method": method, "params": params}
		if id != 0 {
			msg["id"] = id
		}
		return enc.Encode(msg)
	}
	startTurn := func() error {
		input := []map[string]string{{"type": "text", "text": prompt}}
		return send(3, "turn/start", map[string]any{"threadId": thread, "input": input})
	}
	if thread != "" {
		if err := startTurn(); err != nil {
			return err
		}
	} else if err := send(1, "initialize", map[string]any{"clientInfo": map[string]string{"name": "code_proxy", "version": "1.0.0"}}); err != nil {
		return err
	}
	var turn, item string
	var sent, answered bool
	for {
		var m codexMessage
		if err := dec.Decode(&m); err != nil {
			return errors.New("Codex app-server disconnected or sent invalid JSON")
		}
		if m.Method != "" && len(m.ID) > 0 {
			// Do not grant tool, credential or approval requests issued by the server.
			if err := enc.Encode(map[string]any{"id": m.ID, "error": map[string]any{"code": -32601, "message": "Unsupported request"}}); err != nil {
				return err
			}
			continue
		}
		if len(m.Error) > 0 && string(m.Error) != "null" {
			return errors.New("Codex app-server rejected request")
		}
		switch string(m.ID) {
		case "1":
			if err := send(0, "initialized", struct{}{}); err != nil {
				return err
			}
			opts := map[string]any{"ephemeral": true, "sandbox": "read-only", "approvalPolicy": "never"}
			if model != "" {
				opts["model"] = model
			}
			if err := send(2, "thread/start", opts); err != nil {
				return err
			}
			continue
		case "2":
			thread = m.Result.Thread.ID
			if thread == "" || !m.Result.Thread.Ephemeral || m.Result.Sandbox.Type != "readOnly" {
				return errors.New("Codex did not confirm a temporary read-only thread")
			}
			w.thread = thread
			if err := startTurn(); err != nil {
				return err
			}
			continue
		case "3":
			turn = m.Result.Turn.ID
			if turn == "" {
				return errors.New("Codex returned no turn ID")
			}
			continue
		}
		p := m.Params
		if thread == "" || p.ThreadID != thread || turn == "" {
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
