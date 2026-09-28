package backend

import (
	"testing"
	"time"
)

func TestWaitForExtensionSessionProcessExitRetriesUntilProcessStops(t *testing.T) {
	t.Parallel()

	checks := 0
	exited := waitForExtensionSessionProcessExit(42, time.Second, time.Millisecond, func(pid int) bool {
		if pid != 42 {
			t.Fatalf("unexpected pid: %d", pid)
		}
		checks++
		return checks < 3
	})

	if !exited {
		t.Fatal("expected the shutdown wait to continue after the process exited")
	}
	if checks != 3 {
		t.Fatalf("unexpected liveness check count: got=%d want=3", checks)
	}
}

func TestWaitForExtensionSessionProcessExitStopsAtTimeout(t *testing.T) {
	t.Parallel()

	startedAt := time.Now()
	exited := waitForExtensionSessionProcessExit(42, 15*time.Millisecond, time.Millisecond, func(int) bool {
		return true
	})

	if exited {
		t.Fatal("expected a process that remains alive to time out")
	}
	if elapsed := time.Since(startedAt); elapsed < 10*time.Millisecond {
		t.Fatalf("shutdown wait returned before its timeout: %s", elapsed)
	}
}

func TestWaitForExtensionSessionProcessExitIgnoresMissingPID(t *testing.T) {
	t.Parallel()

	called := false
	exited := waitForExtensionSessionProcessExit(0, time.Second, time.Millisecond, func(int) bool {
		called = true
		return true
	})

	if !exited || called {
		t.Fatalf("missing pid should already be treated as exited: exited=%v called=%v", exited, called)
	}
}
