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
	oldEvery := streamWatchEvery
	streamWatchEvery = 20 * time.Millisecond
	t.Cleanup(func() { streamWatchEvery = oldEvery })

	s1 := &paneStream{client: func() *rex.Client { return nil }, sid: "s1"}
	s2 := &paneStream{client: func() *rex.Client { return nil }, sid: "s2"}
	registerStreamWatch(s1)
	registerStreamWatch(s2)

	streamWatchMu.Lock()
	running := streamWatchRunning
	count := len(streamWatchSet)
	streamWatchMu.Unlock()
	if !running || count != 2 {
		t.Fatalf("watch running=%v count=%d, want true and 2", running, count)
	}

	_ = s1.Close()
	_ = s2.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		streamWatchMu.Lock()
		running = streamWatchRunning
		count = len(streamWatchSet)
		streamWatchMu.Unlock()
		if !running && count == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("shared stream watcher did not stop after all streams closed (running=%v, count=%d)", running, count)
}
