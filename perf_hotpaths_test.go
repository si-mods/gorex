package main

import (
	"testing"
	"time"

	"gorex/internal/rex"
)

func TestAmbientFPSBatteryCap(t *testing.T) {
	orig := onBattery.Load()
	t.Cleanup(func() { onBattery.Store(orig) })

	onBattery.Store(false)
	if got := ambientFPS(30); got != 30 {
		t.Fatalf("ambientFPS(30) on AC = %v, want 30", got)
	}
	if got := ambientFPS(15); got != 15 {
		t.Fatalf("ambientFPS(15) on AC = %v, want 15", got)
	}

	onBattery.Store(true)
	if got := ambientFPS(30); got != 15 {
		t.Fatalf("ambientFPS(30) on battery = %v, want 15", got)
	}
	if got := ambientFPS(10); got != 10 {
		t.Fatalf("ambientFPS(10) on battery = %v, want 10", got)
	}
}

func TestSharedStreamWatchLifecycle(t *testing.T) {
	oldEvery, oldLog := setStreamWatchTiming(20*time.Millisecond, time.Second)
	t.Cleanup(func() { setStreamWatchTiming(oldEvery, oldLog) })

	streamWatchMu.Lock()
	baseCount := len(streamWatchSet)
	streamWatchMu.Unlock()

	s1 := &paneStream{client: func() *rex.Client { return nil }, sid: "s1"}
	s2 := &paneStream{client: func() *rex.Client { return nil }, sid: "s2"}
	registerStreamWatch(s1)
	registerStreamWatch(s2)

	streamWatchMu.Lock()
	running := streamWatchRunning
	count := len(streamWatchSet)
	streamWatchMu.Unlock()
	if !running || count != baseCount+2 {
		t.Fatalf("watch running=%v count=%d, want true and %d", running, count, baseCount+2)
	}

	_ = s1.Close()
	_ = s2.Close()

	streamWatchMu.Lock()
	afterClose := len(streamWatchSet)
	streamWatchMu.Unlock()
	if afterClose != baseCount {
		t.Fatalf("count after close = %d, want %d", afterClose, baseCount)
	}
	if baseCount > 0 {
		return
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		streamWatchMu.Lock()
		running = streamWatchRunning
		streamWatchMu.Unlock()
		if !running {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("shared stream watcher did not stop after all streams closed")
}
