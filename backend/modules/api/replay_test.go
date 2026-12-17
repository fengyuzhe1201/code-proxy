package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"code-proxy/modules/tunnel"
)

// The primary loses its connection after dispatch. The secondary must see
// the first chunk while the original handler is still running.
func TestReplayTunnel(t *testing.T) {
	var calls atomic.Int32
	started, finish := make(chan struct{}), make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		if n == 1 {
			close(started)
			select {
			case <-finish:
			case <-r.Context().Done():
				t.Error("generation cancelled")
			case <-time.After(3 * time.Second):
				t.Error("timed out")
			}
		}
		io.WriteString(w, "data: [DONE]\n\n")
	})
	h := (&Server{mux: mux, envApiKeys: []string{"one", "two"}}).TunnelHandler()
	probe := httptest.NewRecorder()
	h.ServeHTTP(probe, httptest.NewRequest("GET", "/v1/models", nil))
	instance := probe.Header().Get(tunnel.InstanceHeader)
	id := rand.Text()
	req := func(token, body, inst string) *http.Request {
		r := httptest.NewRequest("POST", tunnel.ReplayPath, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set(tunnel.InstanceHeader, inst)
		r.Header.Set("X-Request-ID", id)
		return r
	}
	primary := req("one", "body", instance)
	ctx, cancel := context.WithCancel(primary.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); h.ServeHTTP(httptest.NewRecorder(), primary.WithContext(ctx)) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("not started")
	}
	cancel()
	follower := &notifyingWriter{httptest.NewRecorder(), make(chan struct{}, 1)}
	followed := make(chan struct{})
	go func() { defer close(followed); h.ServeHTTP(follower, req("one", "body", instance)) }()
	select {
	case <-follower.wrote:
	case <-time.After(time.Second):
		t.Error("buffered SSE")
	}
	close(finish)
	<-done
	<-followed
	if follower.Body.String() != "data: first\n\ndata: [DONE]\n\n" || follower.Header().Get("X-Code-Proxy-Replayed") != "true" {
		t.Fatal(follower.Body)
	}
	for _, tc := range []struct {
		token, body, inst string
		code              int
	}{
		{"bad", "body", instance, 401}, {"one", "changed", instance, 409}, {"one", "body", "old", 409}, {"one", "body", instance, 200}, {"two", "body", instance, 200},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req(tc.token, tc.body, tc.inst))
		if w.Code != tc.code {
			t.Fatal(w.Code, tc.code)
		}
	}
	if calls.Load() != 2 {
		t.Fatal("expected one call per key", calls.Load())
	}
}

type notifyingWriter struct {
	*httptest.ResponseRecorder
	wrote chan struct{}
}

func (w *notifyingWriter) Flush() {
	w.ResponseRecorder.Flush()
	select {
	case w.wrote <- struct{}{}:
	default:
	}
}

func TestReplayOverflowRetainsID(t *testing.T) {
	cache := newReplayCache()
	calls := 0
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Write(make([]byte, (2<<20)+1))
	})
	id := rand.Text()
	for _, want := range []int{200, 409} {
		req := httptest.NewRequest("POST", tunnel.ReplayPath, strings.NewReader("body"))
		req.Header.Set(tunnel.InstanceHeader, cache.instance)
		req.Header.Set("X-Request-ID", id)
		w := httptest.NewRecorder()
		cache.serve(w, req, handler)
		if w.Code != want {
			t.Fatal(w.Code)
		}
	}
	if calls != 1 {
		t.Fatal("overflow dispatched a second generation")
	}
}

func TestSSECursor(t *testing.T) {
	const stream = "data: 你好\n\ndata: [DONE]\n\n"
	mux := http.NewServeMux()
	calls := 0
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, stream)
	})
	h := (&Server{mux: mux, envApiKeys: []string{"one", "two"}}).TunnelHandler()
	probe := httptest.NewRecorder()
	h.ServeHTTP(probe, httptest.NewRequest("GET", "/v1/models", nil))
	instance, id := probe.Header().Get(tunnel.InstanceHeader), rand.Text()
	send := func(path, key, rid, peer, cursor string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, nil)
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set(tunnel.InstanceHeader, peer)
		r.Header.Set("X-Request-ID", rid)
		r.Header.Set(tunnel.ResumeHeader, cursor)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := send(tunnel.ReplayPath, "one", id, instance, ""); w.Code != 200 || w.Header().Get(tunnel.ResumeHeader) != "bytes" {
		t.Fatal(w.Code)
	}
	for i := 0; i <= len(stream); i++ {
		cursor := fmt.Sprintf("%d:%x", i, sha256.Sum256([]byte(stream[:i])))
		w := send(tunnel.ResumePath, "one", id, instance, cursor)
		if w.Code != 200 || w.Header().Get(tunnel.ResumeHeader) != cursor || w.Body.String() != stream[i:] {
			t.Fatal("bad suffix", i)
		}
	}
	valid := fmt.Sprintf("0:%x", sha256.Sum256(nil))
	for _, tc := range []struct {
		key, rid, peer, cursor string
		code                   int
	}{
		{"one", id, instance, "", 400}, {"bad", id, instance, valid, 401}, {"two", id, instance, valid, 409}, {"one", rand.Text(), instance, valid, 409}, {"one", id, rand.Text(), valid, 409}, {"one", id, instance, "1" + valid, 409}, {"one", id, instance, "999" + valid, 409},
	} {
		if w := send(tunnel.ResumePath, tc.key, tc.rid, tc.peer, tc.cursor); w.Code != tc.code {
			t.Fatal(w.Code, tc.code)
		}
	}
	if calls != 1 {
		t.Fatal("cursor triggered generation", calls)
	}
}
