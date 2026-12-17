package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// RunClient runs on the caller's machine. Only explicitly configured origins
// can receive credentials. The dashboard and the server database are not needed.
func RunClient(origins []string) error {
	c, err := newClientRoutes(origins)
	if err != nil {
		return err
	}
	defer c.transport.CloseIdleConnections()
	server := http.Server{Addr: "127.0.0.1:3458", Handler: c, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 90 * time.Second}
	fmt.Println("Code Proxy client listening on http://127.0.0.1:3458/v1")
	return server.ListenAndServe()
}

type clientRoutes struct {
	proxy     httputil.ReverseProxy
	hosts     []string
	transport *http.Transport
}

func newClientRoutes(origins []string) (*clientRoutes, error) {
	if len(origins) == 0 || len(origins) > 4 {
		return nil, errors.New("usage: code-proxy --client https://primary.example/v1 [https://backup.example/v1]")
	}
	c := &clientRoutes{transport: &http.Transport{
		DialTLSContext: clientDial, IdleConnTimeout: 90 * time.Second, MaxIdleConnsPerHost: 8,
	}}
	for _, origin := range origins {
		base := strings.TrimSuffix(strings.TrimSuffix(origin, "/"), "/v1")
		if !validPublicURL(base) {
			return nil, errors.New("expected a trusted HTTPS tunnel URL with no credentials or query parameters")
		}
		host := strings.ToLower(strings.TrimPrefix(base, "https://"))
		if !slices.Contains(c.hosts, host) {
			c.hosts = append(c.hosts, host)
		}
	}
	c.proxy = httputil.ReverseProxy{
		Transport: c, FlushInterval: -1,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL.Scheme = "https"
			p.Out.Header.Del("Cookie")

			p.Out.Header.Set("ngrok-skip-browser-warning", "1")
		},
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode >= 300 && resp.StatusCode < 400 {
				return errors.New("tunnel redirect refused")
			}
			return nil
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
	for i, host := range c.hosts {
		req := r.Clone(r.Context())
		req.URL.Host, req.Host = host, host
		if r.Body != nil && r.Body != http.NoBody {
			req.Body = io.NopCloser(r.Body)
		}
		resp, err := c.transport.RoundTrip(req)
		var failed dialFailure
		if !errors.As(err, &failed) || r.Context().Err() != nil || i == len(c.hosts)-1 {
			return resp, err
		}
	}
	return nil, errors.New("no client routes")
}

func (c *clientRoutes) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	localHost := r.Host == "127.0.0.1:3458" || r.Host == "localhost:3458"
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
