package testrex

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func TestMain(m *testing.M) {
	os.Exit(RunMain(m, func() string {
		if d := os.Getenv("GOREX_DIR"); d != "" {
			return d
		}
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".gorex")
	}))
}

type failingTB struct {
	testing.TB
	cleanups []func()
}

func (f *failingTB) Helper()               {}
func (f *failingTB) Cleanup(fn func())     { f.cleanups = append(f.cleanups, fn) }
func (f *failingTB) Fatal(...any)          { runtime.Goexit() }
func (f *failingTB) Fatalf(string, ...any) { runtime.Goexit() }

func (f *failingTB) run(body func()) {
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		body()
	}()
	<-ran
	for i := len(f.cleanups) - 1; i >= 0; i-- {
		f.cleanups[i]()
	}
}

func TestServeStopsOnFailedTest(t *testing.T) {
	dir := ShortTempDir(t)
	sock := filepath.Join(dir, "server.sock")
	var (
		mu sync.Mutex
		ln net.Listener
	)
	serve := func() error {
		l, err := net.Listen("unix", sock)
		if err != nil {
			return err
		}
		mu.Lock()
		ln = l
		mu.Unlock()
		for {
			c, err := l.Accept()
			if err != nil {
				return nil
			}
			c.Close()
		}
	}
	shutdown := func(string) error {
		mu.Lock()
		l := ln
		mu.Unlock()
		if l != nil {
			return l.Close()
		}
		return os.ErrNotExist
	}

	ft := &failingTB{TB: t}
	var done <-chan struct{}
	ft.run(func() {
		done = Serve(ft, sock, serve, shutdown)
		ft.Fatal("test fails")
	})
	if done == nil {
		t.Fatal("Serve did not return done channel")
	}
	select {
	case <-done:
	default:
		t.Fatal("server outlived failed test")
	}
}

func TestCheckDefaultDirDetectsFiles(t *testing.T) {
	if DefaultDir() == "" {
		t.Fatal("DefaultDir is empty")
	}
	if err := os.MkdirAll(DefaultDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(DefaultDir(), "leaked"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := CheckDefaultDir()
	if rmErr := os.RemoveAll(DefaultDir()); rmErr != nil {
		t.Fatal(rmErr)
	}
	if err == nil {
		t.Fatal("CheckDefaultDir missed file in default directory")
	}
}
