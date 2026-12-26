package app

import (
	"maps"
	"slices"
	"sync"
	"time"
)

// saveLimit is how long the end of the program waits for its saves. Each one
// waits up to two seconds for the lock of its file.
const saveLimit = 5 * time.Second

// pendingSaves is the writes of the session files that have not ended. The program
// drops a tea.Cmd that has not begun when it ends, and does not wait for one that
// runs, so finish does both.
type pendingSaves struct {
	mu    sync.Mutex
	last  int
	saves map[int]func()
}

// add returns save for a tea.Cmd. It runs once: here or in finish.
func (p *pendingSaves) add(save func()) func() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.last++
	id := p.last
	once := sync.OnceFunc(func() {
		save()
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(p.saves, id)
	})
	if p.saves == nil {
		p.saves = make(map[int]func())
	}
	p.saves[id] = once
	return once
}

// finish runs each save that has not begun, waits for the others, and reports
// whether all of them ended within limit.
func (p *pendingSaves) finish(limit time.Duration) bool {
	p.mu.Lock()
	saves := slices.Collect(maps.Values(p.saves))
	p.mu.Unlock()
	if len(saves) == 0 {
		return true
	}
	var running sync.WaitGroup
	for _, save := range saves {
		running.Go(save)
	}
	ended := make(chan struct{})
	go func() {
		running.Wait()
		close(ended)
	}()
	select {
	case <-ended:
		return true
	case <-time.After(limit):
		return false
	}
}

// FinishSaves writes what the program still had to save when it ended. Call it
// after the program ended; it returns at once when there is nothing to save.
func (m Model) FinishSaves() {
	if !m.saves.finish(saveLimit) {
		m.logger().Warn("agent sessions not saved", "error", "the program ended after "+saveLimit.String()+" with a save in flight")
	}
}
