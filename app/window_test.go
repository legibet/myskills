package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAppNameGivesWayToWindowControls(t *testing.T) {
	h := newHarness(t).start()
	h.want("MySkills")
	h.tt.SetTitleBar(ui.TitleBar{Height: barHeight, Left: 87, Bottom: 33, ControlsLeft: 19})
	h.settle()
	h.wantNo("MySkills")
	h.tt.SetTitleBar(ui.TitleBar{}) // full screen
	h.settle()
	h.want("MySkills")
}

func TestAppMenuInSidebar(t *testing.T) {
	h := newHarness(t).start()
	h.want("Version 1.2.3")
	h.choose("App Menu", "Check for Updates…")
	if h.checks != 1 {
		t.Errorf("checks = %d, want 1", h.checks)
	}
	h.choose("App Menu", "About MySkills")
	h.want("github.com/legibet/myskills")
	h.click("Close")
	h.wantNo("github.com/legibet/myskills")
	h.choose("App Menu", "Quit")
	if h.quits != 1 {
		t.Errorf("quits = %d, want 1", h.quits)
	}
}

func TestUpdateShowsInSidebar(t *testing.T) {
	h := newHarness(t)
	h.menuBar = true
	h.start()
	h.wantNo("Version 1.2.3", "App Menu")
	h.a.appUpdate.Set("Update to 1.3.0")
	h.settle()
	h.click("Update to 1.3.0")
	if h.checks != 1 {
		t.Errorf("checks = %d, want 1", h.checks)
	}
	h.a.appUpdate.Set("")
	h.settle()
	h.wantNo("Update to 1.3.0")
}
