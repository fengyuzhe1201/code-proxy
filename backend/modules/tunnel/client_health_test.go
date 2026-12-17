package tunnel

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientCircuitRecovery(t *testing.T) {
	r := newClientRoute("primary.example")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	calls := make(chan chan bool)
	probe := func(ctx context.Context, host string) bool {
		reply := make(chan bool, 1)
		select {
		case calls <- reply:
		case <-ctx.Done():
			return false
		}
		select {
		case result := <-reply:
			return result
		case <-ctx.Done():
			return false
		}
	}
	next := func() chan bool {
		t.Helper()
		select {
		case reply := <-calls:
			return reply
		case <-ctx.Done():
			t.Fatal("expected a probe")
			return nil
		}
	}
	go r.monitor(ctx, probe, 10*time.Millisecond, time.Millisecond)
	next() <- false // Background checks detect an outage without model traffic.
	for _, ok := range []bool{true, false, true, true} {
		reply := next()
		if !r.isOpen() {
			t.Fatal("recovered before two consecutive successes")
		}
		reply <- ok
	}
	inflight := next()
	if r.isOpen() {
		t.Fatal("did not recover")
	}
	r.active.Load().trip("request failed")
	inflight <- true
	reply := next()
	if !r.isOpen() {
		t.Fatal("stale probe cleared circuit")
	}
	reply <- true
}

func TestConcurrentRequestsSkipOpenRoute(t *testing.T) {
	c, err := newClientRoutes([]string{"https://primary.example", "https://backup.example"})
	if err != nil {
		t.Fatal(err)
	}
	defer c.transport.CloseIdleConnections()
	var attempts atomic.Int32
	c.transport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		attempts.Add(1)
		return nil, dialFailure{errors.New("offline")}
	}
	send := func() {
		req, _ := http.NewRequest("POST", "https://localhost/v1/chat/completions", strings.NewReader("prompt"))
		if _, err := c.RoundTrip(req); err == nil {
			t.Error("unexpected success")
		}
	}
	send()
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() { defer wg.Done(); send() }()
	}
	wg.Wait()
	if attempts.Load() != 2 {
		t.Fatal("redialed open route", attempts.Load())
	}
}

func TestClientHealthProbe(t *testing.T) {
	for _, tc := range []struct {
		code, body string
		ok         bool
	}{
		{"401 Unauthorized", `{"error":{"message":"Missing API key"}}`, true},
		{"401 Unauthorized", `{"error":{"message":"Invalid API key"}}`, false},
		{"200 OK", `{}`, false},
		{"503 Unavailable", `{}`, false},
	} {
		t.Run(tc.code, func(t *testing.T) {
			c, _ := newClientRoutes([]string{"https://primary.example"})
			defer c.transport.CloseIdleConnections()
			c.transport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				a, b := net.Pipe()
				go func() {
					defer b.Close()
					req, err := http.ReadRequest(bufio.NewReader(b))
					if err != nil {
						t.Error(err)
						return
					}
					if req.Method != "GET" || req.URL.Path != "/v1/models" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
						t.Error("unexpected health request")
					}
					io.WriteString(b, "HTTP/1.1 "+tc.code+"\r\nConnection: close\r\n\r\n"+tc.body)
				}()
				return a, nil
			}
			if c.probeRoute(t.Context(), "primary.example") != tc.ok {
				t.Fatal("unexpected probe result")
			}
		})
	}
}

func TestClientInterruptedStream(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		if cancelled {
			cancel()
		}
		r := newClientRoute("primary.example")
		reader, writer := io.Pipe()
		b := routeBody{ReadCloser: reader, window: r.active.Load(), ctx: ctx}
		writer.CloseWithError(io.ErrUnexpectedEOF)
		_, err := b.Read(make([]byte, 1))
		b.Close()
		cancel()
		if err != io.ErrUnexpectedEOF || r.isOpen() == cancelled {
			t.Fatal("wrong stream failure classification")
		}
	}
}

func TestClientOldStreamCannotTripRecoveredRoute(t *testing.T) {
	r := newClientRoute("primary.example")
	old := r.active.Load()
	reader, writer := io.Pipe()
	body := routeBody{ReadCloser: reader, window: old, ctx: t.Context()}
	defer body.Close()
	old.trip("offline")
	r.restore()
	writer.CloseWithError(io.ErrUnexpectedEOF)
	if _, err := body.Read(make([]byte, 1)); err != io.ErrUnexpectedEOF || r.isOpen() {
		t.Fatal("late stream failure tripped recovered route", err)
	}
}
