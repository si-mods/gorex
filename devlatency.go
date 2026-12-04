package main

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// Input latency (docs/DSK-020-developer-mode.md): the time from the app
// writing a key press to a pane's next output from its session. A pane's
// stream stamps its writes only while Developer Mode is on.

// The latency keeps the last latencyKeep samples, and drops a key that no
// output answered within latencyDrop: not every key has an answer.
const (
	latencyKeep = 20
	latencyDrop = 5 * time.Second
	// latencyQuiet is how long a pane has to be without output before a
	// key counts.
	latencyQuiet = 100 * time.Millisecond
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
	// lastOut is when the pane last had output.
	lastOut time.Time
}

// stamp notes a key written at now, unless the pane had output within
// latencyQuiet before it: a spinner, a tail or a streaming program would
// answer such a key at once, whatever it did with it.
func (l *inputLatency) stamp(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.expire(now)
	if now.Sub(l.lastOut) < latencyQuiet {
		return
	}
	if len(l.pending) < latencyKeep {
		l.pending = append(l.pending, now)
	}
}

// output answers the first key waiting at now with the output that came:
// one sample for an answer, the keys after it wait for the next.
func (l *inputLatency) output(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.expire(now)
	l.lastOut = now
	if len(l.pending) > 0 {
		l.samples = append(l.samples, now.Sub(l.pending[0]))
		l.pending = slices.Delete(l.pending, 0, 1)
	}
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
	l.pending, l.samples, l.lastOut = nil, nil, time.Time{}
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
