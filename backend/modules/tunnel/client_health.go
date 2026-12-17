package tunnel

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sync/atomic"
	"time"
)

const (
	routeInterval = time.Minute
	routeRetry    = 5 * time.Second
	routeTimeout  = 12 * time.Second
)

type clientRoute struct {
	host   string
	active atomic.Pointer[routeWindow]
	wake   chan struct{}
}

// Each recovery creates a new window. Late failures from a previous
// connection cannot trip a route after it has recovered.
type routeWindow struct{ route *clientRoute }

func newClientRoute(host string) *clientRoute {
	r := &clientRoute{host: host, wake: make(chan struct{}, 1)}
	r.restore()
	return r
}

func (r *clientRoute) restore()     { r.active.Store(&routeWindow{route: r}) }
func (r *clientRoute) isOpen() bool { return r.active.Load() == nil }

func gatewayFailure(resp *http.Response) bool {
	switch resp.StatusCode {
	case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return resp.Header.Get("ngrok-error-code") != ""
}

func (w *routeWindow) trip(reason string) {
	r := w.route
	if r.active.CompareAndSwap(w, nil) {
		log.Printf("[CLIENT] %s circuit open (%s)", r.host, reason)
		select {
		case r.wake <- struct{}{}:
		default:
		}
	}
}

// One monitor owns each route's recovery. User requests never act as probes.
func (c *clientRoutes) monitorRoutes(ctx context.Context) {
	for _, route := range c.routes {
		go route.monitor(ctx, c.probeRoute, routeInterval, routeRetry)
	}
}

func (r *clientRoute) monitor(ctx context.Context, probe func(context.Context, string) bool, interval, retry time.Duration) {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	delay := retry
	confirmed := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-r.wake:
			delay = retry
			confirmed = false
			timer.Reset(delay)
			continue
		case <-timer.C:
		}
		window := r.active.Load()
		ok := probe(ctx, r.host)
		if ctx.Err() != nil {
			return
		}
		switch {
		case window != nil:
			// An in-flight healthy probe cannot clear a concurrent trip.
			if !ok {
				window.trip("health check failed")
			}
			delay = interval
		case !ok:
			confirmed = false
			delay = min(delay*2, interval)
		case !confirmed:
			confirmed = true
			delay = retry
		default:
			r.restore()
			log.Printf("[CLIENT] %s recovered, restoring configured priority", r.host)
			delay = interval
		}
		timer.Reset(delay)
	}
}

// The public gateway always rejects a missing key. Validate its exact JSON
// response so a captive portal or unrelated 401 cannot restore a route.
func (c *clientRoutes) probeRoute(parent context.Context, host string) bool {
	ctx, cancel := context.WithTimeout(parent, routeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/v1/models", nil)
	if err != nil {
		return false
	}
	req.Header.Set("ngrok-skip-browser-warning", "1")
	req.Header.Set("Cache-Control", "no-store")
	resp, err := c.transport.RoundTrip(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || gatewayFailure(resp) {
		return false
	}
	var body struct{ Error struct{ Message string } }
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return err == nil && json.Unmarshal(data, &body) == nil && body.Error.Message == "Missing API key"
}

// A broken response affects future requests only. Do not turn client
// cancellations into an outage or attempt to resume a partial SSE stream.
type routeBody struct {
	io.ReadCloser
	window *routeWindow
	ctx    context.Context
}

func (b *routeBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF && b.ctx.Err() == nil {
		b.window.trip("response interrupted")
	}
	return n, err
}
