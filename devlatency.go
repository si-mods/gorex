package main

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Input latency (docs/DSK-019-developer-mode.md): the time from the app
// writing a key press to a pane's next output from its session. A pane's
// stream stamps its writes only while Developer Mode is on.

// The latency keeps the last latencyKeep samples, and drops a key that no
// output answered within latencyDrop: not every key has an answer.
const (
	latencyKeep = 20
	latencyDrop = 5 * time.Second
)

// devActive tells that Developer Mode is on, for the goroutines that
// stamp and read the streams: prefs belong to the main thread. syncDevMode
// sets it.
var devActive atomic.Bool

// syncDevMode copies the switch to devActive. Call it on the main thread.
func syncDevMode() { devActive.Store(prefs.DeveloperMode) }

// inputLatency is a pane's measure: the keys written and still waiting for
// output, and the samples of those answered. The zero value is ready.
type inputLatency struct {
	mu      sync.Mutex
	pending []time.Time
	samples []time.Duration
}

// stamp notes a key written at now.
func (l *inputLatency) stamp(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.expire(now)
	if len(l.pending) < latencyKeep {
		l.pending = append(l.pending, now)
	}
}

// output answers every key waiting at now with the output that came: one
// sample for each.
func (l *inputLatency) output(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.expire(now)
	for _, at := range l.pending {
		l.samples = append(l.samples, now.Sub(at))
	}
	l.pending = l.pending[:0]
	if n := len(l.samples) - latencyKeep; n > 0 {
		l.samples = slices.Delete(l.samples, 0, n)
	}
}

// expire drops the keys that waited latencyDrop or longer by now, mu held.
func (l *inputLatency) expire(now time.Time) {
	l.pending = slices.DeleteFunc(l.pending, func(at time.Time) bool { return now.Sub(at) >= latencyDrop })
}

// reset forgets every key and sample, as the switch turning off does.
func (l *inputLatency) reset() {
	l.mu.Lock()
	l.pending, l.samples = nil, nil
	l.mu.Unlock()
}

// summary is the last sample and the median of those kept; ok is false
// before the first.
func (l *inputLatency) summary() (last, median time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.samples) == 0 {
		return 0, 0, false
	}
	return l.samples[len(l.samples)-1], medianOf(l.samples), true
}

// medianOf is the median of d, the mean of the two in the middle for an
// even count; 0 for none.
func medianOf(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(d))
	if n := len(s); n%2 == 0 {
		return (s[n/2-1] + s[n/2]) / 2
	}
	return s[len(s)/2]
}
