package provider

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	workerLimit   = 4
	workerIdle    = 30 * time.Minute
	workerThreads = 64
)

var errCodexClosed = errors.New("Codex shutting down")

// A worker handles exactly one turn at a time. Session workers are never pooled.
type workerPool struct {
	idleFor time.Duration
	slots   chan struct{}
	done    chan struct{}
	mu      sync.Mutex
	idle    map[*codexWorker]*time.Timer
}

func newWorkerPool() *workerPool {
	return &workerPool{
		idleFor: workerIdle,
		slots:   make(chan struct{}, workerLimit),
		done:    make(chan struct{}),
		idle:    make(map[*codexWorker]*time.Timer),
	}
}

func (p *workerPool) take(ctx context.Context, start func() (*codexWorker, error)) (*codexWorker, error) {
	select {
	case p.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-p.done:
		return nil, errCodexClosed
	}
	p.mu.Lock()
	if err := ctx.Err(); err != nil || p.idle == nil {
		p.mu.Unlock()
		<-p.slots
		if err != nil {
			return nil, err
		}
		return nil, errCodexClosed
	}
	for w, t := range p.idle {
		if t.Stop() {
			delete(p.idle, w)
			p.mu.Unlock()
			return w, nil
		}
	}
	p.mu.Unlock()
	w, err := start()
	if err != nil {
		<-p.slots
	}
	return w, err
}

func (p *workerPool) release(w *codexWorker, keep bool) {
	defer func() { <-p.slots }()
	p.mu.Lock()
	if !keep || p.idle == nil {
		p.mu.Unlock()
		w.close()
		return
	}
	p.idle[w] = time.AfterFunc(p.idleFor, func() {
		p.mu.Lock()
		delete(p.idle, w)
		p.mu.Unlock()
		w.close()
	})
	p.mu.Unlock()
}

func (p *workerPool) close() {
	p.mu.Lock()
	if p.idle == nil {
		p.mu.Unlock()
		return
	}
	close(p.done)
	idle := p.idle
	p.idle = nil
	p.mu.Unlock()
	for w, t := range idle {
		if t.Stop() {
			w.close()
		}
	}
}

// A completed response is still valid if cleanup fails. Discard the process
// unless the server acknowledges detachment from the ephemeral thread.
func (w *codexWorker) detach(ctx context.Context) bool {
	if len(w.used) >= workerThreads || ctx.Err() != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = w.cmd.Process.Kill() })
	msg, err := w.call(4, "thread/unsubscribe", map[string]string{"threadId": w.thread})
	if !stop() || err != nil || msg.Result.Status != "unsubscribed" || ctx.Err() != nil {
		return false
	}
	w.thread = ""
	return true
}

func (c *Codex) stream(ctx context.Context, model, prompt string, req *Request) (<-chan Event, error) {
	return streamTurn(ctx, func(ctx context.Context, emit func(string) error) error {
		start := time.Now()
		w, err := c.workers.take(ctx, c.startWorker)
		if err != nil {
			return err
		}
		req.WorkerReused = w.used != nil
		req.AcquireMS = time.Since(start).Milliseconds()
		err = w.run(ctx, model, prompt, emit)
		c.workers.release(w, err == nil && w.detach(ctx))
		return err
	})
}

// ConfigureWorkers is called once before serving requests.
func (c *Codex) ConfigureWorkers(value string) error {
	if value == "" {
		return nil
	}
	idle, err := time.ParseDuration(value)
	if err != nil || idle < time.Minute || idle > 24*time.Hour {
		return errors.New("CODEX_WORKER_IDLE must be between 1m and 24h")
	}
	c.workers.idleFor = idle
	return nil
}

// Warmup asks for metadata only. Never open a thread or submit a model turn.
func (c *Codex) Warmup(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	w, err := c.workers.take(ctx, c.startWorker)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { _ = w.cmd.Process.Kill() })
	if err = w.initialize(); err == nil {
		_, err = w.call(5, "model/list", map[string]any{})
	}
	keep := stop() && ctx.Err() == nil && err == nil
	c.workers.release(w, keep)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
