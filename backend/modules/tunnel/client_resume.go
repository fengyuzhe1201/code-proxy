package tunnel

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"hash"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

const (
	ResumePath       = "/v1/chat/completions/resume"
	ResumeHeader     = "X-Code-Proxy-Resume"
	SSEDone          = "data: [DONE]\n\n"
	SSEProviderError = "data: {\"error\":{\"message\":\"Provider stream interrupted\",\"type\":\"server_error\"}}\n\n"
)

// Read runs inside ReverseProxy's synchronous copy loop. The next read only
// happens once the previous bytes have been written to the downstream client.
type resumableStream struct {
	io.ReadCloser
	ctx            context.Context
	routes         *clientRoutes
	window         *routeWindow
	peer, id, auth string
	seen           map[string]bool
	prefix         hash.Hash
	offset         int
	tail           [max(len(SSEDone), len(SSEProviderError))]byte
	ended          bool
	cancel         context.CancelFunc
}

func (s *resumableStream) Close() error {
	if s.ReadCloser == nil {
		return nil
	}
	if s.cancel != nil {
		s.cancel()
	}
	body := s.ReadCloser
	s.ReadCloser = nil
	return body.Close()
}

func (s *resumableStream) Read(p []byte) (int, error) {
	if s.ReadCloser == nil {
		return 0, io.ErrClosedPipe
	}
	for {
		if !s.ended {
			n, readErr := s.ReadCloser.Read(p)
			if n > 0 {
				s.prefix.Write(p[:n])
				s.offset += n
				k := min(n, len(s.tail))
				copy(s.tail[:], s.tail[k:])
				copy(s.tail[len(s.tail)-k:], p[n-k:n])
				s.ended = readErr != nil
				return n, nil
			}
			if readErr == nil {
				return 0, nil
			}
		}
		if s.ctx.Err() != nil {
			return 0, s.ctx.Err()
		}
		// A provider error is a complete event, not a transport failure.
		if bytes.HasSuffix(s.tail[:], []byte(SSEDone)) || bytes.HasSuffix(s.tail[:], []byte(SSEProviderError)) {
			return 0, io.EOF
		}
		s.window.trip("response interrupted")
		s.Close()
		if !s.resume(routeTimeout) {
			log.Printf("[CLIENT] SSE resume unavailable at byte %d", s.offset)
			return 0, io.ErrUnexpectedEOF
		}
		s.ended = false
	}
}

// No prompt is submitted on recovery. Only previously configured routes
// that verified the same server instance can receive this lookup.
func (s *resumableStream) resume(timeout time.Duration) bool {
	start := time.Now()
	cursor := fmt.Sprintf("%d:%x", s.offset, s.prefix.Sum(nil))
	from := s.window.route.host
	for _, route := range s.routes.ordered() {
		window := route.active.Load()
		if window == nil || s.seen[route.host] || route.instance.Load() != s.peer {
			continue
		}
		if s.ctx.Err() != nil {
			return false
		}
		s.seen[route.host] = true
		ctx, cancel := context.WithCancel(s.ctx)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+route.host+ResumePath, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("Authorization", s.auth)
		req.Header.Set("ngrok-skip-browser-warning", "1")
		req.Header.Set("Accept-Encoding", "identity")
		req.Header.Set("X-Request-ID", s.id)
		req.Header.Set(InstanceHeader, s.peer)
		req.Header.Set(ResumeHeader, cursor)
		// Limit just the handshake. The rest of the stream can be long-lived.
		timer := time.AfterFunc(timeout, cancel)
		resp, err := s.routes.transport.RoundTrip(req)
		if !timer.Stop() || err != nil {
			if resp != nil {
				resp.Body.Close()
			}
			cancel()
			if s.ctx.Err() == nil {
				window.trip("transport failure")
			}
			continue
		}
		if !matchesStream(resp, s.id, cursor) || resp.Header.Get(InstanceHeader) != s.peer {
			resp.Body.Close()
			cancel()
			if gatewayFailure(resp) {
				window.trip("gateway unavailable")
			}
			continue
		}
		s.ReadCloser, s.window, s.cancel = resp.Body, window, cancel
		s.routes.last.Store(route)
		log.Printf("[CLIENT] SSE resumed %s -> %s at byte %d in %v", from, route.host, s.offset, time.Since(start).Round(time.Millisecond))
		return true
	}
	return false
}

func matchesStream(resp *http.Response, id, cursor string) bool {
	contentType, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	return resp.StatusCode == http.StatusOK && resp.Header.Get("X-Request-ID") == id &&
		resp.Header.Get(ResumeHeader) == cursor && strings.EqualFold(strings.TrimSpace(contentType), "text/event-stream") &&
		resp.Header.Get("Content-Encoding") == ""
}

func (c *clientRoutes) streamBody(r *http.Request, resp *http.Response, window *routeWindow, peer, id string) io.ReadCloser {
	if id != "" && matchesStream(resp, id, "bytes") {
		return &resumableStream{
			ReadCloser: resp.Body, ctx: r.Context(), routes: c, window: window,
			peer: peer, id: id, auth: r.Header.Get("Authorization"),
			seen: map[string]bool{window.route.host: true}, prefix: sha256.New(),
		}
	}
	return &routeBody{ReadCloser: resp.Body, window: window, ctx: r.Context()}
}
