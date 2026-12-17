package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"code-proxy/modules/tunnel"
)

// One cache per public handler, shared by all connectors. Never evict a live
// request or reuse an ID after losing its response within the retry window.
type replayKey struct {
	token [32]byte
	id    string
}

type replayCache struct {
	instance string
	mu       sync.Mutex
	entries  map[replayKey]*recording
	bytes    int
}

func newReplayCache() *replayCache {
	return &replayCache{instance: rand.Text(), entries: make(map[replayKey]*recording)}
}

type recording struct {
	cache       *replayCache
	fingerprint [32]byte
	changed     chan struct{}
	code        int
	contentType string
	data        []byte
	done, lost  bool
}

// Allocate a notification channel only when a duplicate actually waits.
// Both registration and notification happen under the cache lock.
func (e *recording) notify() {
	if e.changed != nil {
		close(e.changed)
		e.changed = nil
	}
}

// The first caller receives writes immediately. A disconnected caller must
// not abort generation while a second tunnel is attaching to the same ID.
type liveWriter struct {
	http.ResponseWriter
	rec         *recording
	wroteHeader bool
}

func (w *liveWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	e := w.rec
	e.cache.mu.Lock()
	e.code = status
	e.contentType = w.Header().Get("Content-Type")
	e.cache.mu.Unlock()
	w.ResponseWriter.WriteHeader(status)
}

func (w *liveWriter) Write(p []byte) (int, error) {
	w.WriteHeader(200)
	e := w.rec
	c := e.cache
	c.mu.Lock()
	if !e.lost {
		if len(e.data)+len(p) > 2<<20 || c.bytes+len(p) > 32<<20 {
			e.lost = true
			c.bytes -= len(e.data)
			e.data = nil
		} else {
			e.data = append(e.data, p...)
			c.bytes += len(p)
		}
		e.notify()
	}
	c.mu.Unlock()
	_, _ = w.ResponseWriter.Write(p)
	return len(p), nil
}

func (w *liveWriter) Flush() {
	w.WriteHeader(200)
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (e *recording) follow(w http.ResponseWriter, r *http.Request, offset int, started bool) {
	for {
		e.cache.mu.Lock()
		if !e.done && !e.lost && e.changed == nil {
			e.changed = make(chan struct{})
		}
		lost, done, ch, code, ct, data := e.lost, e.done, e.changed, e.code, e.contentType, e.data
		e.cache.mu.Unlock()
		if lost {
			if started {
				panic(http.ErrAbortHandler)
			}
			writeError(w, "Response unavailable; request already accepted", 409)
			return
		}
		if len(data) > offset || done {
			if !started {
				started = true
				w.Header().Set("Content-Type", ct)
				w.WriteHeader(code)
			}
			if len(data) > offset {
				if _, err := w.Write(data[offset:]); err != nil {
					return
				}
				offset = len(data)
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
		}
		if done {
			return
		}
		select {
		case <-ch:
		case <-r.Context().Done():
			return
		}
	}
}

func (c *replayCache) serve(w http.ResponseWriter, r *http.Request, next http.Handler) {
	id := r.Header.Get("X-Request-ID")
	if len(id) != 26 || r.Header.Get(tunnel.InstanceHeader) != c.instance {
		writeError(w, "Invalid request ID or server instance changed", 409)
		return
	}
	key := replayKey{sha256.Sum256([]byte(extractBearerToken(r))), id}
	w.Header().Set("X-Request-ID", id)
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == tunnel.ResumePath {
		c.resume(w, r, key)
		return
	}
	w.Header().Set(tunnel.ResumeHeader, "bytes")
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, tunnel.ReplayLimit))
	if err != nil {
		writeError(w, "Cannot read retryable request", 400)
		return
	}
	hash := sha256.New()
	fmt.Fprintf(hash, "%q %q %q ", r.Header.Values("X-Code-Proxy-Mode"), r.Header.Values("X-Session-ID"), r.Header.Values("X-Session-Reset"))
	hash.Write(body)
	fp := [32]byte(hash.Sum(nil))
	c.mu.Lock()
	if e := c.entries[key]; e != nil {
		c.mu.Unlock()
		if e.fingerprint != fp {
			writeError(w, "Request ID conflict", 409)
			return
		}
		w.Header().Set("X-Code-Proxy-Replayed", "true")
		e.follow(w, r, 0, false)
		return
	}
	if len(c.entries) >= 256 {
		c.mu.Unlock()
		writeError(w, "Retry cache full", 429)
		return
	}
	e := &recording{cache: c, fingerprint: fp}
	c.entries[key] = e
	c.mu.Unlock()
	completed := false
	defer func() {
		c.mu.Lock()
		e.done = true
		e.lost = e.lost || !completed || e.code == 0
		e.notify()
		c.mu.Unlock()
		time.AfterFunc(2*time.Minute, func() {
			c.mu.Lock()
			c.bytes -= len(e.data)
			delete(c.entries, key)
			c.mu.Unlock()
		})
	}()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 10*time.Minute)
	defer cancel()
	req := r.Clone(ctx)
	req.Body = io.NopCloser(bytes.NewReader(body))
	req.URL.Path = "/v1/chat/completions"
	req.URL.RawPath = ""
	next.ServeHTTP(&liveWriter{ResponseWriter: w, rec: e}, req)
	completed = true
}

// A resume is a lookup only. A stale cursor, lost cache, or new process must
// never fall through to the completion handler.
func (c *replayCache) resume(w http.ResponseWriter, r *http.Request, key replayKey) {
	cursor := r.Header.Get(tunnel.ResumeHeader)
	raw, digest, ok := strings.Cut(cursor, ":")
	offset, err := strconv.Atoi(raw)
	if !ok || err != nil || offset < 0 || len(digest) != 64 {
		writeError(w, "Invalid stream cursor", 400)
		return
	}
	c.mu.Lock()
	e := c.entries[key]
	if e == nil || e.lost || offset > len(e.data) || e.code != 200 || e.contentType != "text/event-stream" {
		c.mu.Unlock()
		writeError(w, "Stream unavailable", 409)
		return
	}
	// The recorded prefix is immutable even as new bytes are appended.
	prefix := e.data[:offset]
	c.mu.Unlock()
	if fmt.Sprintf("%x", sha256.Sum256(prefix)) != digest {
		writeError(w, "Stream prefix mismatch", 409)
		return
	}
	w.Header().Set(tunnel.InstanceHeader, c.instance)
	w.Header().Set(tunnel.ResumeHeader, cursor)
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(200)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	e.follow(w, r, offset, true)
}
