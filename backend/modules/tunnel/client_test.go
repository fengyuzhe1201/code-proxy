package tunnel

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientLimits(t *testing.T) {
	for _, v := range []string{"http://other.example", "https://a.example/foo", "https://a.example?x", "https://key@a.example", "https://127.0.0.1"} {
		if _, err := newClientRoutes([]string{v}); err == nil {
			t.Fatal(v)
		}
	}
	c, err := newClientRoutes([]string{"https://one.example/v1/", "https://ONE.example"})
	if err != nil {
		t.Fatal(err)
	}
	if len(c.routes) != 1 {
		t.Fatal("duplicate origins")
	}
	for _, v := range []struct {
		path, host string
		code       int
	}{{"/v1/%6dodels", "localhost:3458", 404}, {"/api/logs", "localhost:3458", 404}, {"/v1/models", "evil.example", 403}, {"/v1/models", "localhost:3458", 401}} {
		r := httptest.NewRequest("GET", v.path, nil)
		r.Host = v.host
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != v.code {
			t.Fatal(w.Code, v)
		}
	}
}

func TestClientFailover(t *testing.T) {
	for status, want := range map[string]int{
		"200 OK": 200, "503 Unavailable": 503, "502 Bad Gateway": 502, "504 Gateway Timeout": 504,
		"429 Too Many Requests": 429, "302 Found": 502, "disconnect": 502,
	} {
		t.Run(status, func(t *testing.T) {
			c, err := newClientRoutes([]string{"https://one.example", "https://two.example", "https://three.example"})
			if err != nil {
				t.Fatal(err)
			}
			defer c.transport.CloseIdleConnections()
			received := make(chan string, 3)
			c.transport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
				if addr == "one.example:443" {
					return nil, dialFailure{errors.New("timeout")}
				}
				a, b := net.Pipe()
				go func() {
					defer b.Close()
					req, err := http.ReadRequest(bufio.NewReader(b))
					if err != nil {
						t.Error(err)
						return
					}
					body, _ := io.ReadAll(req.Body)
					received <- req.Host + ":" + string(body) + ":" + req.Header.Get("Cookie")
					if status != "disconnect" {
						io.WriteString(b, "HTTP/1.1 "+status+"\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
					}
				}()
				return a, nil
			}
			r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader("ping"))
			r.Host = "127.0.0.1:3458"
			r.Header.Set("Authorization", "Bearer test")
			r.Header.Set("Cookie", "private=1")
			w := httptest.NewRecorder()
			c.ServeHTTP(w, r)
			if !c.routes[0].isOpen() || c.routes[1].isOpen() != (want >= 500) || c.routes[2].isOpen() {
				t.Fatal("unexpected circuit state")
			}
			if w.Code != want || len(received) != 1 || <-received != "two.example:ping:" {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}
