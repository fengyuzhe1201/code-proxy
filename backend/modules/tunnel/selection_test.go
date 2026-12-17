package tunnel

import (
	"context"
	"errors"

	"net"

	"net/netip"

	"testing"
	"time"
)

func TestIsolationAndRecovery(t *testing.T) {
	now := time.Now()
	bad := nodeResult{Status: "tcpTimeout"}
	bad.update(nodeResult{}, now)
	if bad.Role != "suspect" {
		t.Fatal(bad)
	}
	bad.update(bad, now)
	if bad.Role != "isolated" {
		t.Fatal(bad)
	}
	good := nodeResult{Status: "ok"}
	good.update(bad, now.Add(retryNodes))
	if good.Role != "recovering" {
		t.Fatal(good)
	}
	bad.update(good, now.Add(2*retryNodes))
	if bad.Role != "isolated" {
		t.Fatal(bad)
	}
	good.update(bad, now.Add(3*retryNodes))
	good.update(good, now.Add(4*retryNodes))
	if good.Role != "backup" || good.Failures != 0 {
		t.Fatal(good)
	}
	good.update(bad, now.Add(isolation))
	if good.Role != "backup" {
		t.Fatal(good)
	}
}

func TestRankAndFailover(t *testing.T) {
	for _, mode := range []string{Ngrok, Quick, Named, Funnel} {
		slow, fast := int64(100), int64(10)
		a, b := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")
		s := newSelector(context.Background(), "a.example.org", nil)
		r := &diagnosticReport{Nodes: []nodeResult{
			{IP: a, Role: "backup", TCP: &slow, TLS: &slow}, {IP: b, Role: "backup", TCP: &fast, TLS: &fast},
			{Role: "excluded"}, {Role: "isolated"},
		}}
		r.rank()
		s.report = r
		if ips := r.candidates(); len(ips) != 2 || ips[0] != b {
			t.Fatal(mode, ips)
		}
		s.failed(nodeResult{IP: b, Status: "tcpTimeout"}, time.Now())
		if r.Nodes[0].Role != "preferred" || s.snapshot().candidates()[0] != a {
			t.Fatal("bad snapshot or failover")
		}
		if _, err := s.dialTLS(context.Background(), "tcp", "other.example.org:443"); err == nil {
			t.Fatal("host mismatch")
		}
	}
}

func TestRaceNodes(t *testing.T) {
	a, b := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")
	for _, hang := range []bool{true, false} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		stopped := make(chan struct{})
		c, err := raceNodes(ctx, []netip.Addr{a, b}, func(ctx context.Context, ip netip.Addr) (net.Conn, error) {
			if ip == a {
				if hang {
					<-ctx.Done()
				}
				close(stopped)
				return nil, errors.New("offline")
			}
			x, y := net.Pipe()
			y.Close()
			return x, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		c.Close()
		select {
		case <-stopped:
		case <-ctx.Done():
			t.Fatal("loser not cancelled")
		}
		cancel()
	}
}
