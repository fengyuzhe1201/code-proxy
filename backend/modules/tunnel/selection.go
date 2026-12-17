package tunnel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sort"
	"sync"
	"time"
)

const (
	retryNodes = 2 * time.Minute
	isolation  = 10 * time.Minute
	stagger    = 250 * time.Millisecond
)

// One selector per online tunnel generation. Snapshots are immutable once published.
type selector struct {
	ctx       context.Context
	host      string
	verify    verifyNode
	transport *http.Transport
	scan      sync.Mutex
	mu        sync.Mutex
	report    *diagnosticReport
}

func newSelector(ctx context.Context, host string, verify verifyNode) *selector {
	s := &selector{ctx: ctx, host: host, verify: verify, transport: http.DefaultTransport.(*http.Transport).Clone()}
	s.transport.Proxy = nil
	s.transport.DialTLSContext = s.dialTLS
	return s
}

func (s *selector) snapshot() *diagnosticReport {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.report
}

func (r *diagnosticReport) needsRetry() bool {
	for _, n := range r.Nodes {
		if n.Failures > 0 || n.Role == "recovering" {
			return true
		}
	}
	return false
}

func (s *selector) refresh() *diagnosticReport {
	// Share a scan with a simultaneous manual check or cold connection.
	if !s.scan.TryLock() {
		s.scan.Lock()
		defer s.scan.Unlock()
		return s.snapshot()
	}
	defer s.scan.Unlock()
	r := diagnose(s.ctx, s.host, publicLookup, s.verify)
	if s.ctx.Err() != nil {
		return nil
	}
	s.mu.Lock()
	prev := map[netip.Addr]nodeResult{}
	if s.report != nil {
		for _, n := range s.report.Nodes {
			prev[n.IP] = n
		}
	}
	for i := range r.Nodes {
		n := &r.Nodes[i]
		n.update(prev[n.IP], r.At)
	}
	r.rank()
	// Retire idle sockets if their endpoint has just been excluded.
	retire := false
	if s.report != nil {
		active := r.candidates()
		for _, n := range s.report.Nodes {
			if (n.Role == "preferred" || n.Role == "backup") && !slices.Contains(active, n.IP) {
				retire = true
				break
			}
		}
	}
	s.report = &r
	s.mu.Unlock()
	if retire {
		s.transport.CloseIdleConnections()
	}
	return &r
}

func (n *nodeResult) update(old nodeResult, now time.Time) {
	switch n.Status {
	case "noRoute", "skipped", "limit":
		n.Role = "excluded"
	case "ok", "slow":
		n.Role = "backup"
		// Two good checks can restore an isolated node before its cooldown expires.
		if old.Role == "isolated" && now.Before(old.until) {
			n.Role = "recovering"
			n.until = old.until
		}
	default:
		n.Failures = old.Failures + 1
		n.Role = "suspect"
		if n.Failures >= 2 || old.Role == "recovering" {
			n.Role = "isolated"
			n.until = old.until
			if !now.Before(n.until) {
				n.until = now.Add(isolation)
			}
		}
	}
}

func (r *diagnosticReport) rank() {
	for i := range r.Nodes {
		if r.Nodes[i].Role == "preferred" {
			r.Nodes[i].Role = "backup"
		}
	}
	sort.SliceStable(r.Nodes, func(i, j int) bool {
		a, b := r.Nodes[i], r.Nodes[j]
		if a.Role != "backup" {
			return false
		}
		if b.Role != "backup" {
			return true
		}
		return *a.TCP+*a.TLS < *b.TCP+*b.TLS
	})
	if len(r.Nodes) > 0 && r.Nodes[0].Role == "backup" {
		r.Nodes[0].Role = "preferred"
	}
}

func (r *diagnosticReport) candidates() []netip.Addr {
	var ips []netip.Addr
	for _, n := range r.Nodes {
		if n.Role == "preferred" || n.Role == "backup" {
			ips = append(ips, n.IP)
		}
	}
	// If every path failed, permit a verified recovering path before the next scan.
	if len(ips) == 0 {
		for _, n := range r.Nodes {
			if n.Role == "recovering" {
				ips = append(ips, n.IP)
			}
		}
	}
	return ips
}

func (s *selector) failed(n nodeResult, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.report == nil || s.report.At.After(at) {
		return
	}
	r := *s.report
	r.Nodes = append([]nodeResult(nil), r.Nodes...)
	for i, old := range r.Nodes {
		if old.IP != n.IP {
			continue
		}
		n.update(old, at)
		r.Nodes[i] = n
		r.rank()
		s.report = &r
		return
	}
}

func (s *selector) dialTLS(ctx context.Context, network, address string) (net.Conn, error) {
	if address != net.JoinHostPort(s.host, "443") {
		return nil, errors.New("unexpected tunnel endpoint")
	}
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	r := s.snapshot()
	if r == nil || len(r.candidates()) == 0 {
		r = s.refresh()
	}
	if r == nil || s.ctx.Err() != nil {
		return nil, context.Canceled
	}
	return raceNodes(ctx, r.candidates(), func(ctx context.Context, ip netip.Addr) (net.Conn, error) {
		n := nodeResult{IP: ip}
		at := time.Now()
		conn, err := n.connect(ctx, s.host, (&net.Dialer{}).DialContext)
		if err != nil && ctx.Err() == nil {
			s.failed(n, at)
		}
		return conn, err
	})
}

// Race verified connections only. The HTTP request is sent once by the transport.
func raceNodes(ctx context.Context, ips []netip.Addr, dial func(context.Context, netip.Addr) (net.Conn, error)) (net.Conn, error) {
	if len(ips) == 0 {
		return nil, errors.New("no reachable tunnel IP")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		conn net.Conn
		err  error
	}
	results := make(chan result)
	timer := time.NewTimer(0)
	defer timer.Stop()
	pending := 0
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-timer.C:
			ip := ips[0]
			ips = ips[1:]
			pending++
			go func() {
				c, e := dial(ctx, ip)
				select {
				case results <- result{c, e}:
				case <-ctx.Done():
					if c != nil {
						c.Close()
					}
				}
			}()
			if len(ips) > 0 {
				timer.Reset(stagger)
			}
		case res := <-results:
			pending--
			if res.err == nil {
				return res.conn, nil
			}
			if pending == 0 {
				if len(ips) == 0 {
					return nil, res.err
				}
				timer.Reset(0)
			}
		}
	}
}
