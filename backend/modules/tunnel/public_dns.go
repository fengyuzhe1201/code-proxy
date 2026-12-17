package tunnel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"time"
)

var dnsClient = &http.Client{
	Timeout:       2500 * time.Millisecond,
	CheckRedirect: noRedirect,
}

// Reserve part of the DNS budget for networks where DoH is unavailable.
func publicLookup(ctx context.Context, network, host string) ([]netip.Addr, error) {
	secure, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	ips, err := lookupHTTPS(secure, host)
	if len(ips) > 0 || ctx.Err() != nil {
		return ips, err
	}
	resolver := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, "1.1.1.1:53")
	}}
	return resolver.LookupNetIP(ctx, network, host+".")
}

func lookupHTTPS(ctx context.Context, host string) ([]netip.Addr, error) {
	type answer struct {
		ips []netip.Addr
		err error
	}
	answers := make(chan answer, 2)
	for _, kind := range []string{"A", "AAAA"} {
		go func() {
			var a answer
			for _, endpoint := range []string{"https://cloudflare-dns.com/dns-query", "https://dns.google/resolve"} {
				a.ips, a.err = queryDNS(ctx, endpoint, host, kind)
				if a.err == nil || ctx.Err() != nil {
					break
				}
			}
			answers <- a
		}()
	}
	var ips []netip.Addr
	var err error
	for range 2 {
		a := <-answers
		if a.err != nil {
			err = a.err
		}
		ips = append(ips, a.ips...)
	}
	if len(ips) > 0 {
		return ips, nil
	}
	return nil, err
}

func queryDNS(ctx context.Context, endpoint, host, kind string) ([]netip.Addr, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint+"?name="+host+"&type="+kind, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/dns-json")
	resp, err := dnsClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var data struct {
		Status *int
		TC     bool
		Answer []struct {
			Type int
			Data string
		}
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&data) != nil || data.Status == nil || *data.Status != 0 || data.TC {
		return nil, errors.New("public DNS unavailable")
	}
	var ips []netip.Addr
	for _, a := range data.Answer {
		ip, e := netip.ParseAddr(a.Data)
		if e == nil && ((kind == "A" && a.Type == 1 && ip.Is4()) || (kind == "AAAA" && a.Type == 28 && ip.Is6())) {
			ips = append(ips, ip.Unmap())
		}
	}
	return ips, nil
}
