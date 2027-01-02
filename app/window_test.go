package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSidebarBrandFollowsTitleBar(t *testing.T) {
	h := newHarness(t).start()

	// No left-side window controls (Linux tiling/right buttons, Windows, full screen).
	h.want("MySkills")

	// Left-side window controls (macOS traffic lights, Linux left buttons) take the spot.
	h.tt.SetTitleBar(ui.TitleBar{Height: barHeight, Left: 87, Bottom: 33, ControlsLeft: 19})
	h.settle()
	h.wantNo("MySkills")

	// Entering full screen hides the controls; the brand returns.
	h.tt.SetTitleBar(ui.TitleBar{})
	h.settle()
	h.want("MySkills")
}

func TestSidebarFooterMenu(t *testing.T) {
	h := newHarness(t)
	h.version = "0.5.0"
	h.start()

	h.want("v0.5.0")

	h.choose("App menu", "Check for Updates…")
	if h.updateChecks != 1 {
		t.Fatalf("updateChecks = %d, want 1", h.updateChecks)
	}

	h.choose("App menu", "About MySkills")
	h.want("Version 0.5.0", "github.com/legibet/myskills")
	h.click("Check for Updates…")
	if h.updateChecks != 2 {
		t.Fatalf("updateChecks = %d, want 2", h.updateChecks)
	}
	if h.a.about.Peek() {
		t.Fatal("About dialog stayed open after Check for Updates")
	}

	h.choose("App menu", "About MySkills")
	h.click("Close")
	if h.a.about.Peek() {
		t.Fatal("About dialog stayed open after Close")
	}

	h.a.updateAvailable.Set("0.6.0")
	h.settle()
	h.choose("App menu", "Update to v0.6.0…")
	if h.updateChecks != 3 {
		t.Fatalf("updateChecks = %d, want 3", h.updateChecks)
	}

	h.choose("App menu", "Quit")
	if h.quits != 1 {
		t.Fatalf("quits = %d, want 1", h.quits)
	}
}

func TestSidebarFooterHiddenWithAppMenu(t *testing.T) {
	h := newHarness(t)
	h.version = "0.5.0"
	h.hasAppMenu = true
	h.start()

	h.wantNo("v0.5.0")
}

func TestSidebarUpdateBanner(t *testing.T) {
	for _, tc := range []struct {
		name       string
		hasAppMenu bool
	}{
		{name: "without app menu", hasAppMenu: false},
		{name: "with app menu", hasAppMenu: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.version = "0.5.0"
			h.hasAppMenu = tc.hasAppMenu
			h.start()

			h.wantNo("Update to v0.6.0", "Restart to update")

			h.a.updateAvailable.Set("0.6.0")
			h.settle()
			h.want("Update to v0.6.0")
			h.click("Update to v0.6.0")
			if h.updateChecks != 1 {
				t.Fatalf("updateChecks = %d, want 1", h.updateChecks)
			}

			h.a.updateReady.Set(true)
			h.settle()
			h.want("Restart to update")
			h.wantNo("Update to v0.6.0")
			h.click("Restart to update")
			if h.updateChecks != 2 {
				t.Fatalf("updateChecks = %d, want 2", h.updateChecks)
			}

			h.a.updateReady.Set(false)
			h.a.updateAvailable.Set("")
			h.settle()
			h.wantNo("Restart to update", "Update to v0.6.0")
		})
	}
}
