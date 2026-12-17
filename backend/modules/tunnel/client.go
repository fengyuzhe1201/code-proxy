package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const clientAddr = "127.0.0.1:3458"

func clientServer(c *clientRoutes) *http.Server {
	return &http.Server{Addr: clientAddr, Handler: c, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second}
}

// RunClient runs on the caller's machine. Only explicitly configured origins
// can receive credentials. The dashboard and the server database are not needed.
func RunClient(origins []string) error {
	c, err := newClientRoutes(origins)
	if err != nil {
		return err
	}
	defer c.transport.CloseIdleConnections()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.monitorRoutes(ctx)
	server := clientServer(c)
	fmt.Println("Code Proxy client listening on http://127.0.0.1:3458/v1")
	return server.ListenAndServe()
}

type clientRoutes struct {
	proxy     httputil.ReverseProxy
	mu        sync.RWMutex
	routes    []*clientRoute
	last      atomic.Pointer[clientRoute]
	transport *http.Transport
}

func clientHost(origin string) string {
	base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(origin), "/"), "/v1")
	if !validPublicURL(base) || len(base) > 261 {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(base, "https://"))
}

func newClientRoutes(origins []string) (*clientRoutes, error) {
	if len(origins) == 0 || len(origins) > 4 {
		return nil, errors.New("usage: code-proxy --client https://primary.example/v1 [https://backup.example/v1]")
	}
	c := &clientRoutes{transport: &http.Transport{
		DialTLSContext: clientDial, IdleConnTimeout: 90 * time.Second, MaxIdleConnsPerHost: 8,
	}}
	seen := make(map[string]bool)
	for _, origin := range origins {
		host := clientHost(origin)
		if host == "" {
			return nil, errors.New("expected a trusted HTTPS tunnel URL with no credentials or query parameters")
		}

		if !seen[host] {
			seen[host] = true
			c.routes = append(c.routes, newClientRoute(host))
		}
	}
	c.proxy = httputil.ReverseProxy{
		Transport: c, FlushInterval: -1,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Scheme = "https"
			p.Out.Header.Del("Cookie")
			p.Out.Header.Set("ngrok-skip-browser-warning", "1")
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) { http.Error(w, "tunnel unavailable", 502) },
	}
	return c, nil
}

type dialFailure struct{ error }

func clientDial(ctx context.Context, network, addr string) (net.Conn, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 7*time.Second)
	defer cancel()
	lookup := net.DefaultResolver.LookupNetIP
	// MagicDNS may point back to a private device instead of the Funnel edge.
	if strings.HasSuffix(strings.ToLower(host), ".ts.net") {
		lookup = publicLookup
	}
	ips, err := lookup(ctx, "ip", host)
	if err != nil {
		return nil, dialFailure{err}
	}
	nodes := ips[:0]
	for _, ip := range ips {
		ip = ip.Unmap()
		if publicIP(ip) && !slices.Contains(nodes, ip) {
			nodes = append(nodes, ip)
		}
		if len(nodes) == 16 {
			break
		}
	}
	conn, err := raceNodes(ctx, nodes, func(ctx context.Context, ip netip.Addr) (net.Conn, error) {
		node := nodeResult{IP: ip}
		return node.connect(ctx, host, (&net.Dialer{}).DialContext)
	})
	if err != nil {
		return nil, dialFailure{err}
	}
	return conn, nil
}

// Only try another configured origin when the previous dial failed before
// sending HTTP. Never replay a model request on an HTTP or stream failure.
func (c *clientRoutes) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Body != nil {
		defer r.Body.Close()
	}
	for _, route := range c.ordered() {
		window := route.active.Load()
		if window == nil {
			continue
		}
		// Refuse to switch once the transport has acquired a connection, even
		// if a later internal redial returns a dialFailure.
		var connected atomic.Bool
		trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }}
		req := r.Clone(httptrace.WithClientTrace(r.Context(), trace))
		req.URL.Host, req.Host = route.host, route.host
		req.GetBody = nil
		if r.Body != nil && r.Body != http.NoBody {
			req.Body = io.NopCloser(r.Body)
		}
		resp, err := c.transport.RoundTrip(req)
		if r.Context().Err() != nil {
			return resp, err
		}
		if err == nil {
			switch {
			case resp.StatusCode/100 == 3:
				resp.Body.Close()
				window.trip("redirect refused")
				return nil, errors.New("tunnel redirect refused")
			case gatewayFailure(resp) || (req.Method == http.MethodGet && resp.StatusCode == http.StatusNotFound):
				window.trip("gateway unavailable")
			case resp.StatusCode/100 == 2:
				if c.last.Swap(route) != route {
					log.Printf("[CLIENT] serving requests via %s", route.host)
				}
				resp.Body = &routeBody{ReadCloser: resp.Body, window: window, ctx: r.Context()}
			}
			return resp, nil
		}
		window.trip("transport failure")
		var failed dialFailure
		if connected.Load() || !errors.As(err, &failed) {
			return nil, err
		}
	}
	return nil, errors.New("all client routes unavailable")
}

func (c *clientRoutes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	localHost := r.Host == clientAddr || r.Host == "localhost:3458"
	if !localHost || r.URL.IsAbs() || r.Header.Get("Origin") != "" || r.Header.Get("Upgrade") != "" {
		http.Error(w, "loopback API clients only", 403)
		return
	}
	if !IsAPIRequest(r) {
		http.NotFound(w, r)
		return
	}
	if token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); !ok || strings.TrimSpace(token) == "" {
		http.Error(w, "Bearer token required", 401)
		return
	}
	c.proxy.ServeHTTP(w, r)
}
