package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/legibet/myskills/internal/agent"
	"github.com/legibet/myskills/internal/core"
)

func TestProjectsList(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	web := h.project("web")
	api := h.project("api")
	h.enable(web, "review", core.EnableOptions{})
	h.enable(web, "tdd", core.EnableOptions{})
	h.enable(api, "tdd", core.EnableOptions{})
	h.start()
	h.click("Projects")
	h.want("Global", "0 skills · Every project", "2 skills · "+core.Tilde(web.Root), "1 skill · "+core.Tilde(api.Root))
	// Global first, then the projects by name.
	if names := []string{placeName(h.a.data.Peek().places[1].scope), placeName(h.a.data.Peek().places[2].scope)}; !slices.Equal(names, []string{"api", "web"}) {
		t.Errorf("projects = %v", names)
	}

	h.click("web")
	h.want("Use review.", "Use tdd.")
	h.click(revealLabel)
	if !slices.Equal(h.revealed, []string{web.Root}) {
		t.Errorf("revealed %v", h.revealed)
	}

	// A skill's name opens it on Skills.
	h.click("tdd")
	if h.a.page.Peek() != pageSkills || h.a.skills.path.Peek() != h.skill("tdd").Path {
		t.Errorf("page %q, skill %q", h.a.page.Peek(), h.a.skills.path.Peek())
	}
}

func TestAddSkills(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd", "pdf": "skills/pdf"}))
	web := h.project("web")
	h.enable(web, "review", core.EnableOptions{})
	h.start()
	h.click("Projects")
	h.click("web")

	h.click("Add Skills…")
	h.want("Add Skills to web", "tdd", "pdf")
	h.click("tdd")
	h.click("pdf")
	h.click("Copy")
	h.click("Enable 2")
	st := h.status(web)
	if len(st.Enablements) != 3 {
		t.Fatalf("enablements = %+v, want three", st.Enablements)
	}
	for _, e := range st.Enablements {
		want := core.Copy
		if e.Name == "review" {
			want = core.Link
		}
		if e.Mode != want {
			t.Errorf("%s mode = %s, want %s", e.Name, e.Mode, want)
		}
	}
	if h.a.projects.adding.Peek() != nil {
		t.Error("the dialog is still open")
	}
}

// The dialog follows what changes elsewhere while it is open: a skill
// enabled there meanwhile is left alone, and a project gone closes it.
func TestAddSkillsFollowsChanges(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd", "pdf": "skills/pdf"}))
	web := h.project("web")
	h.enable(web, "pdf", core.EnableOptions{})
	h.start()
	h.click("Projects")
	h.click("web")
	h.click("Add Skills…")
	h.click("tdd")
	h.click("review")
	h.want("Enable 2")
	h.enable(web, "review", core.EnableOptions{Mode: core.Copy})
	h.a.reload()
	h.settle()
	h.click("Enable 1")
	for _, e := range h.status(web).Enablements {
		if e.Name == "review" && e.Mode != core.Copy {
			t.Errorf("review mode = %s, want the copy kept", e.Mode)
		}
	}
	if got := h.enabled(web); !slices.Equal(got, []string{"pdf", "review", "tdd"}) {
		t.Errorf("enabled %v", got)
	}

	h.click("Disable in web")
	h.click("Add Skills…")
	if err := os.RemoveAll(web.Root); err != nil {
		t.Fatal(err)
	}
	h.a.reload()
	h.settle()
	if h.a.projects.adding.Peek() != nil {
		t.Error("the dialog of a project that is gone is still open")
	}
}

// Every control stays in the smallest window with large text, the long
// lists scrolling.
func TestSmallWindow(t *testing.T) {
	h := newHarness(t)
	skills := map[string]string{}
	for i := range 20 {
		skills[fmt.Sprintf("skill-%02d", i)] = fmt.Sprintf("skills/skill-%02d", i)
	}
	h.add(h.repo("pack", skills))
	for i := range 15 {
		id := fmt.Sprintf("agent-%02d", i)
		if err := h.svc.AddAgent(agent.Agent{ID: id, Name: id, Global: "~/." + id}); err != nil {
			t.Fatal(err)
		}
	}
	h.enable(core.Global, "skill-00", core.EnableOptions{})
	h.start()
	h.tt.Resize(840, 520)
	p := h.a.c.Preferences()
	p.TextScale = 1.5
	h.tt.SetPreferences(p)
	h.settle()
	inside := func(s string) {
		t.Helper()
		if r, ok := h.tt.Find(s); !ok || r.Y < 0 || r.Y+r.H > 520 {
			t.Errorf("%q is at %+v, outside the window", s, r)
		}
	}
	h.click("Projects")
	h.click("Universal, Claude Code")
	inside("agent-00")
	if r, ok := h.tt.Find("agent-00"); ok {
		h.tt.Scroll(ui.Point{X: r.X + 5, Y: r.Y + 5}, 0, 5000)
		h.settle()
	}
	inside("agent-14")
	h.tt.Key(0, ui.KeyEscape)
	h.settle()
	h.click("Add Skills…")
	inside("Add Skills to Global")
	inside("Cancel")
	h.click("skill-01")
	h.click("Enable 1")
	if got := h.enabled(core.Global); !slices.Equal(got, []string{"skill-00", "skill-01"}) {
		t.Errorf("enabled %v", got)
	}
}

func TestModeHint(t *testing.T) {
	project := core.Scope{Root: "/web"}
	for _, tc := range []struct {
		scope core.Scope
		mode  core.Mode
		want  string
	}{
		{project, core.Link, "Linked to the library, and kept out of git."},
		{project, core.Copy, "Copied into the project, to commit with it."},
		{core.Global, core.Link, "Linked to the library."},
		{core.Global, core.Copy, "Copied from the library; Refresh brings in its later changes."},
	} {
		if got := modeHint(tc.scope, tc.mode); got != tc.want {
			t.Errorf("modeHint(%v, %s) = %q, want %q", tc.scope, tc.mode, got, tc.want)
		}
	}
}

func TestRefreshCopies(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	web := h.project("web")
	h.enable(web, "review", core.EnableOptions{Mode: core.Copy})
	writeFile(t, h.skill("review").Dir+"/extra.md", "library edit")
	h.start()
	h.click("Projects")
	h.click("web")
	h.want("Outdated")

	h.click("Refresh Copies")
	if pl := h.status(web).Enablements[0].Placements[0]; pl.Outdated {
		t.Fatal("the copy is still outdated")
	}
	h.wantNo("Refresh Copies")
}

func TestRemoveBrokenLink(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	web := h.project("web")
	h.enable(web, "tdd", core.EnableOptions{Agents: []string{"claude-code"}})
	if err := os.RemoveAll(h.skill("tdd").Dir); err != nil {
		t.Fatal(err)
	}
	if len(h.status(web).Broken) != 1 {
		t.Fatalf("status = %+v, want a broken link", h.status(web))
	}
	writeFile(t, web.Root+"/.claude/skills/mine/SKILL.md", "---\nname: mine\ndescription: Mine.\n---\n")
	h.start()
	h.click("Projects")
	h.click("web")
	h.want("Broken links", "Not managed by MySkills", "mine")

	h.click("Remove")
	if st := h.status(web); len(st.Broken) != 0 || len(st.Others) != 1 {
		t.Fatalf("status = %+v, want only the unmanaged entry", st)
	}
}

func TestShowSkillScrollsToIt(t *testing.T) {
	h := newHarness(t)
	skills := map[string]string{}
	for i := range 40 {
		name := fmt.Sprintf("skill-%02d", i)
		skills[name] = "skills/" + name
	}
	h.add(h.repo("pack", skills))
	web := h.project("web")
	h.enable(web, "skill-39", core.EnableOptions{})
	h.start()
	if first, last := h.a.skills.list.Visible(); last >= 39 {
		t.Fatalf("rows %d to %d show at first; the test needs skill-39 out of view", first, last)
	}
	h.click("Projects")
	h.click("web")
	h.click("skill-39")
	if first, last := h.a.skills.list.Visible(); h.a.skills.path.Peek() != h.skill("skill-39").Path || first > 39 || last < 39 {
		t.Errorf("chosen %q, rows %d to %d show", h.a.skills.path.Peek(), first, last)
	}
}

func TestUnreadableProjectRetryAndForget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits")
	}
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	web := h.project("web")
	h.enable(web, "review", core.EnableOptions{Agents: []string{"claude-code"}})
	keepFile := filepath.Join(web.Root, "keep.txt")
	writeFile(t, keepFile, "do not delete\n")

	skillsDir := filepath.Join(web.Root, ".claude", "skills")
	if err := os.Chmod(skillsDir, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(skillsDir, 0o755) })

	h.start()
	h.click("Projects")
	h.click("web")
	h.want("Couldn't read this place:", "Retry", "Forget Project")

	// Restoring permissions and clicking Retry recovers the project detail.
	if err := os.Chmod(skillsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	h.click("Retry")
	h.want("Use review.")
	h.wantNo("Forget Project")

	// Make it unreadable again and reload via Cmd+R, then forget the project.
	if err := os.Chmod(skillsDir, 0o000); err != nil {
		t.Fatal(err)
	}
	h.tt.Key(ui.Cmd, ui.KeyR)
	h.settle()
	h.want("Couldn't read this place:", "Retry", "Forget Project")

	// Dismissing confirmation keeps the project.
	h.click("Forget Project")
	h.dismiss("Forget web?")
	h.want("web", "Forget Project")

	// Confirming removes it from lock.Projects and the sidebar without touching disk files.
	h.click("Forget Project")
	h.confirm("Forget web?")
	h.wantNo("web")

	scopes, err := h.svc.Scopes()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(scopes, []core.Scope{core.Global}) {
		t.Fatalf("scopes = %v, want [Global]", scopes)
	}
	if _, err := os.Stat(keepFile); err != nil {
		t.Fatalf("keep.txt was touched: %v", err)
	}
}
