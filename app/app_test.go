package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/legibet/myskills/internal/store"
)

func TestCloseWaitsForReloadAndSkipsFollowUp(t *testing.T) {
	h := newHarness(t)
	h.start()

	// Hold the exclusive lock so the next reload blocks inside read(a.svc).
	lockPath := filepath.Join(h.home, ".myskills", ".lock")
	release, err := store.Acquire(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	released := false
	defer func() {
		if !released {
			_ = release()
		}
	}()

	thenCalled := false
	h.a.reload(func() { thenCalled = true })
	// Queue a follow-up reload while the first one is in flight.
	h.a.reload(func() { thenCalled = true })

	closed := make(chan struct{})
	go func() {
		h.a.close()
		close(closed)
	}()

	// close() must wait while the in-flight reload is still blocked on .lock.
	select {
	case <-closed:
		t.Fatal("close returned while reload was still in flight")
	case <-time.After(150 * time.Millisecond):
	}

	released = true
	if err := release(); err != nil {
		t.Fatal(err)
	}

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("close did not return after reload unblocked")
	}

	// Pump a frame to ensure no UI update or follow-up reload ran after cancel.
	h.tt.Frame()
	if thenCalled {
		t.Error("reload callback ran after close")
	}

	// Asking for another reload after close is a no-op.
	h.a.reading = false
	h.a.reload(func() { thenCalled = true })
	if h.a.reading {
		t.Error("reload started after close")
	}
}
