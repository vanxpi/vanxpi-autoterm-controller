package handler

import (
	"sync"
	"time"
)

// pendingEntry represents a single pending confirmation waiting for a
// matching frame. The channel receives the raw frame bytes when confirmed.
type pendingEntry struct {
	ch    chan []byte
	timer *time.Timer
}

// PendingRegistry holds pending entries keyed by a string key (typically
// msgType:sender formatted as hex). Handlers register expectations before
// sending commands and the routed frame handlers call Confirm to deliver
// matching frames to the waiting goroutine.
type PendingRegistry struct {
	mu      sync.Mutex
	entries map[string]*pendingEntry
}

// NewPendingRegistry constructs a new PendingRegistry.
func NewPendingRegistry() *PendingRegistry {
	return &PendingRegistry{entries: make(map[string]*pendingEntry)}
}

// Register adds a pending entry for key and returns a channel that will
// receive the raw frame bytes when a matching frame is confirmed. The
// entry is removed after timeout if not confirmed.
func (r *PendingRegistry) Register(key string, timeout time.Duration) <-chan []byte {
	ch := make(chan []byte, 1)
	r.mu.Lock()
	if r.entries == nil {
		r.entries = make(map[string]*pendingEntry)
	}
	// If an existing entry exists, cancel it and replace to ensure latest wins.
	if e, ok := r.entries[key]; ok {
		if e.timer != nil {
			e.timer.Stop()
		}
		close(e.ch)
	}
	e := &pendingEntry{ch: ch}
	e.timer = time.AfterFunc(timeout, func() {
		r.mu.Lock()
		// remove if still present
		if cur, ok := r.entries[key]; ok && cur == e {
			delete(r.entries, key)
			close(ch)
		}
		r.mu.Unlock()
	})
	r.entries[key] = e
	r.mu.Unlock()
	return ch
}

// Confirm delivers frame to a registered pending entry for key. If an
// entry is found, it is removed and the frame is sent on the entry's
// channel. Returns true when a pending entry was matched.
func (r *PendingRegistry) Confirm(key string, frame []byte) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.entries == nil {
		return false
	}
	e, ok := r.entries[key]
	if !ok {
		return false
	}
	delete(r.entries, key)
	if e.timer != nil {
		e.timer.Stop()
	}
	// deliver non-blocking
	select {
	case e.ch <- frame:
	default:
	}
	close(e.ch)
	return true
}

// Global default pending registry helpers. The default is initialized
// eagerly — it was previously nil unless SetDefaultPending was called,
// which never happened, so every pending-confirmation wait silently
// timed out and only the router path published state.
var (
	defaultPending = NewPendingRegistry()
	dpMu           sync.RWMutex
)

// SetDefaultPending registers the provided registry as the global default.
func SetDefaultPending(r *PendingRegistry) {
	dpMu.Lock()
	defer dpMu.Unlock()
	defaultPending = r
}

// DefaultPending returns the registered global PendingRegistry or nil.
func DefaultPending() *PendingRegistry {
	dpMu.RLock()
	defer dpMu.RUnlock()
	return defaultPending
}
