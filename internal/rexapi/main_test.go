package rexapi

import (
	"os"
	"runtime"
	"testing"

	"gorex/internal/rex"
	"gorex/internal/testrex"
)

// TestMain points the home and configuration directories at a temporary
// one, so that no test reaches the user's GoRex directory, and fails the
// run when a server wrote in the default directory.
func TestMain(m *testing.M) { os.Exit(runTests(m)) }

func runTests(m *testing.M) int {
	// A flooding session's program (TestFloodHelper) starts no server, and
	// ends with os.Exit, which would leave a temporary home behind.
	if os.Getenv("GOREX_TEST_FLOOD") != "" {
		return m.Run()
	}
	return testrex.RunMain(m, rex.Dir)
}

// TestDefaultDirIsChecked starts a server on the default directory, as one
// that outlives its test does: CheckDefaultDir sees it.
func TestDefaultDirIsChecked(t *testing.T) {
	t.Setenv("GOREX_DIR", "")
	if got := rex.Dir(); got != testrex.DefaultDir() {
		t.Fatalf("Dir %s, want %s", got, testrex.DefaultDir())
	}
	sock, done := serveHere(t)
	stopServer(t, sock, done)
	err := testrex.CheckDefaultDir()
	if err := os.RemoveAll(testrex.DefaultDir()); err != nil {
		t.Fatal(err)
	}
	if err == nil {
		t.Fatal("CheckDefaultDir passes a server in the default directory")
	}
}

// failingTB is a test that fails: Fatal ends the goroutine that calls it,
// and run runs the cleanups after, last first, as the testing package does.
type failingTB struct {
	testing.TB
	cleanups []func()
}

func (f *failingTB) Helper()               {}
func (f *failingTB) Cleanup(fn func())     { f.cleanups = append(f.cleanups, fn) }
func (f *failingTB) Fatal(...any)          { runtime.Goexit() }
func (f *failingTB) Fatalf(string, ...any) { runtime.Goexit() }
func (f *failingTB) Setenv(key, value string) {
	old, had := os.LookupEnv(key)
	os.Setenv(key, value)
	f.Cleanup(func() {
		if had {
			os.Setenv(key, old)
		} else {
			os.Unsetenv(key)
		}
	})
}

// run runs body as a test, then the cleanups.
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

// TestServerStopsWithFailedTest fails a test once its server runs, as
// #719's failed at its first dial: the server has stopped when the test's
// cleanups end, so it cannot resolve Dir once GOREX_DIR is given back.
func TestServerStopsWithFailedTest(t *testing.T) {
	ft := &failingTB{TB: t}
	var done <-chan struct{}
	ft.run(func() {
		_, done = startServer(ft)
		ft.Fatal("the test fails")
	})
	if done == nil {
		t.Fatal("the server did not start")
	}
	select {
	case <-done:
	default:
		t.Fatal("the server outlived its failed test")
	}
}
