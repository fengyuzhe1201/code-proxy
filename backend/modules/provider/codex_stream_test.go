package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const handshake = `
{"id":1,"result":{}}
{"id":2,"result":{"thread":{"id":"th","ephemeral":true},"sandbox":{"type":"readOnly"}}}
{"id":3,"result":{"turn":{"id":"tr"}}}
`
const answer = `
{"method":"item/started","params":{"threadId":"th","turnId":"tr","item":{"type":"agentMessage","phase":"final_answer","id":"a"}}}
{"method":"item/agentMessage/delta","params":{"threadId":"th","turnId":"tr","itemId":"a","delta":"你"}}
{"method":"item/agentMessage/delta","params":{"threadId":"th","turnId":"other","itemId":"a","delta":"wrong"}}
{"method":"item/agentMessage/delta","params":{"threadId":"th","turnId":"tr","itemId":"a","delta":"好"}}
`
const completed = `
{"method":"item/completed","params":{"threadId":"th","turnId":"tr","item":{"type":"agentMessage","id":"a","phase":"final_answer","text":"你好"}}}
{"method":"turn/completed","params":{"threadId":"th","turn":{"id":"tr","status":"completed"}}}
`

func TestCodexProtocol(t *testing.T) {
	const progress = `
{"method":"item/started","params":{"threadId":"th","turnId":"tr","item":{"id":"p","type":"agentMessage","phase":"commentary"}}}
{"method":"item/agentMessage/delta","params":{"threadId":"th","turnId":"tr","itemId":"p","delta":"progress"}}
{"method":"item/completed","params":{"threadId":"th","turnId":"tr","item":{"id":"p","type":"agentMessage","phase":"commentary","text":"progress"}}}
`
	for _, tc := range []struct {
		name, input string
		want        []string
		fail        bool
	}{
		{"deltas", handshake + progress + answer + completed, []string{"你", "好"}, false},
		{"snapshot", handshake + completed, []string{"你好"}, false},
		{"disconnected", handshake + answer, []string{"你", "好"}, true},
		{"failed", handshake + strings.Replace(completed, `"status":"completed"`, `"status":"failed"`, 1), []string{"你好"}, true},
		{"persistent", strings.Replace(handshake, "true", "false", 1) + completed, nil, true},
		{"writable", strings.Replace(handshake, "readOnly", "workspaceWrite", 1) + completed, nil, true},
		{"rpc error", `{"id":1,"error":{"message":"private"}}`, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent bytes.Buffer
			var got []string
			worker := codexWorker{dec: json.NewDecoder(strings.NewReader(tc.input)), enc: json.NewEncoder(&sent)}
			err := worker.turn("gpt-6.3-astra", "ping", func(s string) error { got = append(got, s); return nil })
			if (err != nil) != tc.fail || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("%q %v", got, err)
			}
			if tc.want == nil && strings.Contains(sent.String(), "ping") {
				t.Fatal("prompt sent before verifying sandbox")
			}
			if tc.fail {
				return
			}
			decoder := json.NewDecoder(&sent)
			for _, method := range []string{"initialize", "initialized", "thread/start", "turn/start"} {
				var msg struct {
					Method string
					Params map[string]any
				}
				if decoder.Decode(&msg) != nil || msg.Method != method {
					t.Fatal(method)
				}
				if method == "thread/start" && (msg.Params["model"] != "gpt-6.3-astra" || msg.Params["sandbox"] != "read-only" || msg.Params["ephemeral"] != true || msg.Params["approvalPolicy"] != "never") {
					t.Fatal(msg.Params)
				}
			}
		})
	}
}
func TestCodexIncrementalAndCancel(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\n[ \"$*\" = 'app-server --listen stdio://' ] || exit 2\n" + "printf '%s' '" + handshake + answer + "'\nwhile read -r msg; do :; done\n"
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	events, err := NewCodex(dir).stream(ctx, "gpt-6.3-astra", "ping", &Request{})
	if err != nil {
		t.Fatal(err)
	}
	if (<-events).Text != "你" || (<-events).Text != "好" {
		t.Fatal("expected live deltas before turn completion")
	}
	cancel()
	timeout := time.After(3 * time.Second)
	for {
		select {
		case _, ok := <-events:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal("did not stop on cancel")
		}
	}
}
