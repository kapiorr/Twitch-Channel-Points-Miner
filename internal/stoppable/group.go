package stoppable

import (
	"sync"
	"time"
)

// Group keeps count of work that must not outlive what started it. The zero
// value is ready to use.
type Group struct {
	mu      sync.Mutex
	ended   bool
	running sync.WaitGroup
}

// Do runs f, unless the group has ended, and reports whether it ran.
func (g *Group) Do(f func()) bool {
	if !g.enter() {
		return false
	}
	defer g.running.Done()
	f()
	return true
}

// Go runs f in a goroutine of its own, unless the group has ended.
func (g *Group) Go(f func()) {
	if !g.enter() {
		return
	}
	go func() {
		defer g.running.Done()
		f()
	}()
}

// End turns away new work and waits up to limit for what is running. It
// reports whether everything finished in time.
func (g *Group) End(limit time.Duration) bool {
	g.mu.Lock()
	g.ended = true
	g.mu.Unlock()

	finished := make(chan struct{})
	go func() {
		g.running.Wait()
		close(finished)
	}()
	return Wait(limit, finished)
}

func (g *Group) enter() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ended {
		return false
	}
	g.running.Add(1)
	return true
}
