package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStatelessPool(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	// Only the first thread gets an initialize response. A new process would
	// return the first answer again. A reused thread would fail the method check.
	script := `#!/bin/sh
expect() {
 read -r line || exit 1
 case "$line" in *"$1"*) ;; *) exit 2;; esac
}
expect initialize
echo '{"id":1,"result":{}}'
expect initialized
for value in first second; do
 expect thread/start
 echo '{"id":2,"result":{"thread":{"id":"'"$value"'","ephemeral":true},"sandbox":{"type":"readOnly"}}}'
 expect turn/start
 echo '{"id":3,"result":{"turn":{"id":"tr"}}}'
 echo '{"method":"item/completed","params":{"threadId":"'"$value"'","turnId":"tr","item":{"type":"agentMessage","text":"'"$value"'"}}}'
 echo '{"method":"turn/completed","params":{"threadId":"'"$value"'","turn":{"id":"tr","status":"completed"}}}'
 expect thread/unsubscribe
 if [ "$value" = first ]; then
  echo '{"id":4,"result":{"status":"unsubscribed"}}'
 else
  echo '{"id":4,"error":{"message":"cleanup failed"}}'
 fi
done
`
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := NewCodex(dir)
	defer c.CloseSessions()
	for i, want := range []string{"first", "second", "first"} {
		events, err := c.Execute(ctx, &Request{Stream: i == 1, Model: "gpt-test", RawBody: []byte(`{"messages":[{"role":"user","content":"ping"}]}`)})
		if err != nil {
			t.Fatal(err)
		}
		if e := <-events; e.Text != want || (<-events).Type != "done" {
			t.Fatalf("turn %d: %+v", i, e)
		}
	}
}

func TestRejectRepeatedThreadBeforePrompt(t *testing.T) {
	var sent bytes.Buffer
	w := codexWorker{used: map[string]struct{}{"th": {}}, enc: json.NewEncoder(&sent), dec: json.NewDecoder(strings.NewReader(handshake[strings.Index(handshake, `{"id":2`):]))}
	if err := w.turn("model", "private", func(string) error { return nil }); err == nil || strings.Contains(sent.String(), "private") {
		t.Fatal("reused thread")
	}
}

func TestWorkerPoolWaitCancellation(t *testing.T) {
	p := newWorkerPool()
	defer p.close()
	start := func() (*codexWorker, error) { return &codexWorker{}, nil }
	for i := 0; i < workerLimit; i++ {
		if _, err := p.take(context.Background(), start); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.take(ctx, start); err != context.Canceled {
		t.Fatal("waiting request ignored cancellation")
	}
}

func TestWorkerPoolShutdownAndStartFailure(t *testing.T) {
	p := newWorkerPool()
	start := func() (*codexWorker, error) { return nil, os.ErrNotExist }
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for i := 0; i <= workerLimit; i++ {
		if _, err := p.take(ctx, start); err != os.ErrNotExist {
			t.Fatal("startup failure leaked capacity", err)
		}
	}
	p.close()
	p.close()
	if _, err := p.take(ctx, start); err != errCodexClosed {
		t.Fatal("accepted request after shutdown", err)
	}
}

func TestWorkerRejectsOutOfOrderResponse(t *testing.T) {
	var sent bytes.Buffer
	w := codexWorker{enc: json.NewEncoder(&sent), dec: json.NewDecoder(strings.NewReader(handshake[strings.Index(handshake, `{"id":2`):]))}
	if err := w.turn("test", "private", func(string) error { return nil }); err == nil || strings.Contains(sent.String(), "private") {
		t.Fatal("unexpected reply accepted")
	}
}
