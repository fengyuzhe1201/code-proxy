package tunnel

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"syscall"
	"time"
)

type diagnosticReport struct {
	System  []netip.Addr `json:"system_ips"`
	Host    string       `json:"host"`
	DNS     int64        `json:"dns_ms"`
	Failure string       `json:"failure,omitempty"`
	Nodes   []nodeResult `json:"nodes"`
	At      time.Time    `json:"at"`
}
type nodeResult struct {
	Role     string `json:"role"`
	Failures int    `json:"failures,omitempty"`
	until    time.Time
	IP       netip.Addr `json:"ip"`
	TCP      *int64     `json:"tcp_ms,omitempty"`
	TLS      *int64     `json:"tls_ms,omitempty"`
	Status   string     `json:"status"`
	HTTP     *int64     `json:"http_ms,omitempty"`
}

func (m *Manager) diagnosticHost(mode, base string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state != "online" || mode != m.mode || base != m.url || !validPublicURL(m.url) {
		return ""
	}
	return strings.TrimPrefix(m.url, "https://")
}

func diagnosticTimeout(err error) bool {
	var e net.Error
	return errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &e) && e.Timeout())
}

type lookupIP func(context.Context, string, string) ([]netip.Addr, error)

type verifyNode func(context.Context, string, net.Conn) bool

func diagnose(ctx context.Context, host string, lookup lookupIP, verify verifyNode) diagnosticReport {
	r := diagnosticReport{Host: host, At: time.Now(), Nodes: []nodeResult{}}
	dns, cancel := context.WithTimeout(ctx, 5*time.Second)
	system := make(chan []netip.Addr, 1)
	go func() {
		ips, _ := net.DefaultResolver.LookupNetIP(dns, "ip", host)
		system <- ips
	}()
	ips, err := lookup(dns, "ip", host)
	r.DNS = time.Since(r.At).Milliseconds()
	r.System = <-system
	cancel()
	if err != nil || len(ips) == 0 {
		r.Failure = "dnsFailed"
		if diagnosticTimeout(err) {
			r.Failure = "dnsTimeout"
		}
		return r
	}
	seen := map[netip.Addr]bool{}
	for _, ip := range ips {
		ip = ip.Unmap()
		if seen[ip] {
			continue
		}
		seen[ip] = true
		r.Nodes = append(r.Nodes, nodeResult{IP: ip})
	}
	var wg sync.WaitGroup
	for i := range r.Nodes {
		n := &r.Nodes[i]
		if !publicIP(n.IP) {
			n.Status = "skipped"
			continue
		}
		if i >= 32 {
			n.Status = "limit"
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if c, err := n.connect(ctx, host, (&net.Dialer{}).DialContext); err == nil {
				defer c.Close()
				start := time.Now()
				ok := verify(ctx, host, c)
				elapsed := time.Since(start).Milliseconds()
				n.HTTP = &elapsed
				if !ok {
					n.Status = "httpFailed"
				} else if elapsed >= 1000 {
					n.Status = "slow"
				}
			}
		}()
	}
	wg.Wait()
	return r
}

// Dial each DNS answer directly, retaining the original name for SNI and certificate checks.
func (n *nodeResult) connect(ctx context.Context, host string, dial func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	tcp, cancel := context.WithTimeout(ctx, 2*time.Second)
	start := time.Now()
	conn, err := dial(tcp, "tcp", net.JoinHostPort(n.IP.String(), "443"))
	elapsed := time.Since(start).Milliseconds()
	cancel()
	n.TCP = &elapsed
	if err != nil {
		switch {
		case diagnosticTimeout(err):
			n.Status = "tcpTimeout"
		case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH):
			n.Status = "noRoute"
		default:
			n.Status = "tcpFailed"
		}
		return nil, err
	}
	secure, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	client := tls.Client(conn, &tls.Config{ServerName: host})
	start = time.Now()
	err = client.HandshakeContext(secure)
	handshake := time.Since(start).Milliseconds()
	n.TLS = &handshake
	if err != nil {
		n.Status = "tlsFailed"
		if diagnosticTimeout(err) {
			n.Status = "tlsTimeout"
		}
		conn.Close()
		return nil, err
	}
	n.Status = "ok"
	if elapsed >= 1000 || handshake >= 1000 {
		n.Status = "slow"
	}
	return client, nil
}

// Exclude private, shared, local and IPv6 transition addresses.
var nonPublic = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("::/96"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	for _, p := range nonPublic {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// Reuse exactly the verified TLS socket. No proxy, second lookup or redirects.
func (m *Manager) verifyPublic(ctx context.Context, host string, c net.Conn) bool {
	tr := &http.Transport{DisableKeepAlives: true, DialTLSContext: func(context.Context, string, string) (net.Conn, error) { return c, nil }}
	ok, _ := m.challenge(ctx, "https://"+host, tr)
	return ok
}

func (r *diagnosticReport) result() (bool, string) {
	if r == nil || r.Failure != "" {
		return false, "DNS unavailable"
	}
	attempted := false
	for _, n := range r.Nodes {
		if n.HTTP != nil && (n.Status == "ok" || n.Status == "slow") {
			return true, ""
		}
		if n.Status != "noRoute" && n.Status != "skipped" && n.Status != "limit" {
			attempted = true
		}
	}
	if !attempted {
		return false, "No public route"
	}
	return false, "Public verification failed"
}
