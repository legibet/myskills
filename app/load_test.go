package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestInitialLoadFailureAndRetry(t *testing.T) {
	h := newHarness(t)
	lockPath := filepath.Join(h.home, ".myskills", "lock.json")
	writeFile(t, lockPath, "not json")
	h.start()

	// Skills exits Loading… and shows the inline error state without a modal alert.
	h.wantNo("Loading…")
	h.want(readFailTitle, "Retry")
	if al := h.alert(); al.title != "" {
		t.Fatalf("unexpected modal alert on initial load failure: %+v", al)
	}

	// Projects and Agents also show the inline error state instead of Loading….
	h.click("Projects")
	h.wantNo("Loading…")
	h.want(readFailTitle, "Retry")

	h.click("Agents")
	h.wantNo("Loading…")
	h.want(readFailTitle, "Retry")

	// Repeated reloads (e.g. OnDidBecomeActive) while inline error is visible
	// must not pop up or stack modal alerts.
	h.a.reload()
	h.settle()
	h.a.reload()
	h.settle()
	if al := h.alert(); al.title != "" || len(h.a.alerts) != 0 {
		t.Fatalf("unexpected modal alerts while inline error shown: current=%+v queued=%d", al, len(h.a.alerts))
	}

	// Fixing the file and clicking Retry recovers all three pages.
	if err := os.Remove(lockPath); err != nil {
		t.Fatal(err)
	}
	h.click("Retry")
	h.wantNo(readFailTitle)
	h.want("Universal", "Claude Code")

	h.click("Projects")
	h.wantNo(readFailTitle)
	h.want("Global", "Every project")

	h.click("Skills")
	h.wantNo(readFailTitle)
	h.want("Your library is empty")
}

func TestReloadShortcutRecoversFromLoadFailure(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	cfgPath := filepath.Join(h.home, ".myskills", "config.json")
	writeFile(t, cfgPath, "{bad json")
	h.start()

	h.wantNo("Loading…")
	h.want(readFailTitle, "Retry")

	if err := os.Remove(cfgPath); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyR)
	h.settle()

	h.wantNo(readFailTitle)
	h.want("review", "Use review.")
}

func TestBackgroundReloadFailureAlertIsRetryableAndDeduplicated(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	h.start()

	lockPath := filepath.Join(h.home, ".myskills", "lock.json")
	orig, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, lockPath, "not json")

	h.a.reload()
	h.settle()
	h.wantAlert(readFailTitle)
	h.want("review")

	// A second failed background reload while the alert is open does not stack.
	h.a.reload()
	h.settle()
	if len(h.a.alerts) != 0 {
		t.Fatalf("queued alerts = %d, want 0", len(h.a.alerts))
	}

	// Restoring lock.json and confirming the alert clicks Retry and recovers.
	writeFile(t, lockPath, string(orig))
	h.confirm(readFailTitle)
	if al := h.alert(); al.title != "" {
		t.Fatalf("unexpected alert after retry: %+v", al)
	}
	h.want("review")
}
