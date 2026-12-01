package handler

import (
	"sync"
	"time"
)

type debounceEntry struct {
	timer   *time.Timer
	payload []byte
}

// Debouncer provides a simple "latest wins" debounce mechanism keyed by
// a string (typically the MQTT topic). When multiple events arrive for
// the same key within `delay`, only the most recent payload is passed to
// the provided handler when the timer elapses.
type Debouncer struct {
	mu      sync.Mutex
	entries map[string]*debounceEntry
}

// NewDebouncer constructs a Debouncer.
func NewDebouncer() *Debouncer {
	return &Debouncer{entries: make(map[string]*debounceEntry)}
}

// Debounce registers an event for `key` with `payload`. After `delay`
// elapses without newer events for the same key, `fn` is invoked with
// the latest payload. If newer events arrive they replace the payload
// and reset the timer.
func (d *Debouncer) Debounce(key string, payload []byte, delay time.Duration, fn func([]byte)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.entries == nil {
		d.entries = make(map[string]*debounceEntry)
	}
	if e, ok := d.entries[key]; ok {
		// replace payload and reset timer
		e.payload = append([]byte(nil), payload...)
		if e.timer != nil {
			e.timer.Reset(delay)
		} else {
			e.timer = time.AfterFunc(delay, func() {
				d.fire(key, fn)
			})
		}
		return
	}
	// new entry
	ent := &debounceEntry{payload: append([]byte(nil), payload...)}
	ent.timer = time.AfterFunc(delay, func() { d.fire(key, fn) })
	d.entries[key] = ent
}

func (d *Debouncer) fire(key string, fn func([]byte)) {
	d.mu.Lock()
	e, ok := d.entries[key]
	if !ok {
		d.mu.Unlock()
		return
	}
	delete(d.entries, key)
	payload := e.payload
	d.mu.Unlock()
	// call outside lock
	fn(payload)
}

// package-level default debouncer
var (
	defaultDebouncer *Debouncer
	dbMu             sync.RWMutex
)

// SetDefaultDebouncer registers a global debouncer used by handlers.
func SetDefaultDebouncer(d *Debouncer) {
	dbMu.Lock()
	defer dbMu.Unlock()
	defaultDebouncer = d
}

// DefaultDebouncer returns the registered global Debouncer or nil.
func DefaultDebouncer() *Debouncer {
	dbMu.RLock()
	defer dbMu.RUnlock()
	return defaultDebouncer
}
