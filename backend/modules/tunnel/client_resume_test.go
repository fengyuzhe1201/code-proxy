package tunnel

import (
	"bufio"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreamResume(t *testing.T) {
	const prefix = "data: 你"
	const stream = prefix + "好\n\ndata: [DONE]\n\n"
	for _, tc := range []struct {
		name string
		cut  int
		bad  bool
	}{
		{"split unicode", len(prefix) - 1, false}, {"split done", len(stream) - 2, false}, {"wrong acknowledgement", 3, true}, {"no interruption", len(stream), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newClientRoutes([]string{"https://one.example", "https://two.example"})
			defer c.transport.CloseIdleConnections()
			peer, id := strings.Repeat("a", 26), strings.Repeat("b", 26)
			for _, r := range c.routes {
				r.instance.Store(peer)
			}
			req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
			req.Header.Set("Authorization", "Bearer fixture")
			resp := &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(stream[:tc.cut]))}
			resp.Header.Set("Content-Type", "text/event-stream")
			resp.Header.Set(ResumeHeader, "bytes")
			resp.Header.Set("X-Request-ID", id)
			c.transport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				a, b := net.Pipe()
				go func() {
					defer b.Close()
					r, err := http.ReadRequest(bufio.NewReader(b))
					if err != nil {
						t.Error(err)
						return
					}
					want := fmt.Sprintf("%d:%x", tc.cut, sha256.Sum256([]byte(stream[:tc.cut])))
					if addr != "two.example:443" || r.Method != "POST" || r.URL.Path != ResumePath || r.ContentLength != 0 || r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get(ResumeHeader) != want || r.Header.Get(InstanceHeader) != peer || r.Header.Get("X-Request-ID") != id {
						t.Error("invalid resume lookup")
					}
					if tc.bad {
						want = "0:wrong"
					}
					fmt.Fprintf(b, "HTTP/1.1 200 OK\r\nConnection: close\r\nContent-Type: text/event-stream\r\n%s: %s\r\n%s: %s\r\nX-Request-ID: %s\r\n\r\n%s", ResumeHeader, want, InstanceHeader, peer, id, stream[tc.cut:])
				}()
				return a, nil
			}
			body := c.streamBody(req, resp, c.routes[0].active.Load(), peer, id)
			defer body.Close()
			got, err := io.ReadAll(body)
			if tc.bad {
				if err == nil || string(got) != stream[:tc.cut] {
					t.Fatal("accepted invalid response")
				}
				return
			}
			if err != nil || string(got) != stream {
				t.Fatalf("stream mismatch %q %v", got, err)
			}
			if c.routes[0].isOpen() != (tc.cut < len(stream)) {
				t.Fatal("incorrect circuit state")
			}
		})
	}
}

func TestStreamTermination(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		c, _ := newClientRoutes([]string{"https://one.example"})
		ctx, cancel := context.WithCancel(t.Context())
		data := SSEProviderError
		if cancelled {
			cancel()
			data = "partial"
		}
		s := &resumableStream{ReadCloser: io.NopCloser(strings.NewReader(data)), ctx: ctx, routes: c, window: c.routes[0].active.Load(), prefix: sha256.New()}
		got, err := io.ReadAll(s)
		cancel()
		s.Close()
		if string(got) != data || c.routes[0].isOpen() || (cancelled && err != context.Canceled) || (!cancelled && err != nil) {
			t.Fatalf("unexpected termination: cancelled=%v err=%v", cancelled, err)
		}
	}
}

func TestResumeHandshakeTimeout(t *testing.T) {
	c, _ := newClientRoutes([]string{"https://one.example", "https://two.example"})
	defer c.transport.CloseIdleConnections()
	peer := strings.Repeat("a", 26)
	c.routes[1].instance.Store(peer)
	c.transport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		a, b := net.Pipe()
		go func() { defer b.Close(); io.Copy(io.Discard, b) }()
		return a, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	s := &resumableStream{ctx: ctx, routes: c, window: c.routes[0].active.Load(), peer: peer, seen: map[string]bool{"one.example": true}, prefix: sha256.New()}
	if s.resume(20*time.Millisecond) || ctx.Err() != nil || !c.routes[1].isOpen() {
		t.Fatal("timeout failed to isolate the stalled backup")
	}
}
