package main

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/legibet/myskills/internal/agent"
	"github.com/legibet/myskills/internal/core"
)

func (h *harness) defaults() []string {
	h.t.Helper()
	cfg, err := h.svc.Config()
	if err != nil {
		h.t.Fatal(err)
	}
	return cfg.DefaultAgents()
}

func TestDefaultAgents(t *testing.T) {
	h := newHarness(t).start()
	h.click("Agents")
	h.want("Universal", "Claude Code", filepath.FromSlash(".claude/skills"))

	h.click("Default for Universal")
	if got := h.defaults(); !slices.Equal(got, []string{"claude-code"}) {
		t.Fatalf("defaults = %v", got)
	}
	// The last default stays on.
	h.click("Default for Claude Code")
	if got := h.defaults(); !slices.Equal(got, []string{"claude-code"}) {
		t.Fatalf("defaults = %v, want the last one kept", got)
	}
	h.click("Default for Universal")
	if got := h.defaults(); !slices.Equal(got, []string{"universal", "claude-code"}) {
		t.Fatalf("defaults = %v", got)
	}
}

func TestRapidDefaultAgentToggleBlocked(t *testing.T) {
	h := newHarness(t)
	if err := h.svc.AddAgent(agent.Agent{ID: "grok", Name: "Grok", Project: ".grok/skills"}); err != nil {
		t.Fatal(err)
	}
	h.start()
	h.click("Agents")

	if err := h.tt.Click("Default for Universal"); err != nil {
		t.Fatal(err)
	}
	if !h.a.busy.PeekHas(agentsKey) {
		t.Fatal("agentsKey not busy immediately after click")
	}
	if h.a.working.PeekHas(agentsKey) {
		t.Fatal("working set before busyDelay elapsed")
	}
	h.wantNo("Working")

	if err := h.tt.Click("Default for Grok"); err != nil {
		t.Fatal(err)
	}
	if h.tt.Checked("Default for Grok") {
		t.Fatal("disabled sibling switch flipped visually within busyDelay")
	}

	h.settle()
	if got := h.defaults(); !slices.Equal(got, []string{"claude-code"}) {
		t.Fatalf("defaults = %v, want [claude-code]", got)
	}
	if h.tt.Checked("Default for Grok") {
		t.Fatal("Grok switch stayed checked after settle")
	}
}

func TestAddAndRemoveAgent(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	h.start()
	h.click("Agents")

	h.click("Add Agent…")
	h.typeText("grok")
	h.tt.Key(0, ui.KeyTab)
	h.typeText("Grok")
	h.tt.Key(0, ui.KeyTab)
	h.typeText("/abs/skills")
	h.click("Add")
	if d := h.a.agents.adding.Peek(); d == nil || d.refused.Peek() == "" {
		t.Fatal("an invalid agent was not refused in the dialog")
	}
	h.want("must be relative to the project root")

	h.click("Project directory")
	h.tt.Key(ui.Cmd, ui.KeyA)
	h.typeText(".grok/skills")
	h.click("Add")
	if d := h.a.agents.adding.Peek(); d != nil {
		t.Fatalf("dialog still open: %s", d.refused.Peek())
	}
	agents, _ := h.svc.Agents()
	ag, ok := agent.Find(agents, "grok")
	if !ok || ag.Name != "Grok" || ag.Project != ".grok/skills" {
		t.Fatalf("agent = %+v", ag)
	}
	h.want("Grok", ".grok/skills")

	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{Agents: []string{"grok"}})
	h.settle()
	h.click("Remove Grok…")
	h.confirm("Remove Grok?")
	agents, _ = h.svc.Agents()
	if _, ok := agent.Find(agents, "grok"); ok {
		t.Fatal("grok was not removed")
	}
	if got := h.enabled(proj); len(got) != 0 {
		t.Errorf("its link stayed: %v", got)
	}
}
