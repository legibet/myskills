package main

import (
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/legibet/myskills/internal/agent"
	"github.com/legibet/myskills/internal/core"
)

func TestEmptyLibrary(t *testing.T) {
	h := newHarness(t).start()
	h.want("Your library is empty", "Find Skills")
	h.click("Find Skills")
	if h.a.page.Peek() != pageFind {
		t.Errorf("page = %q, want find", h.a.page.Peek())
	}
}

func TestFailedReadKeepsLastRead(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	h.start()
	writeFile(t, filepath.Join(h.home, ".myskills", "lock.json"), "not json")
	h.a.reload()
	h.settle()
	h.wantAlert("Couldn't read the library")
	h.want("review")
}

func TestEnableGloballyAndInProject(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	proj := h.project("web")
	h.start()
	h.want("review", "tdd", "Not enabled", "The body of review.")

	h.click("Enable")
	if got := h.enabled(core.Global); !slices.Equal(got, []string{"review"}) {
		t.Fatalf("global = %v, want [review]", got)
	}

	h.folder = proj.Root
	h.choose("Enable in Project…", "Choose Folder…")
	if got := h.enabled(proj); !slices.Equal(got, []string{"review"}) {
		t.Fatalf("project = %v, want [review]", got)
	}
	h.want("web", "Global, 1 project")

	// A known project is offered by name once it has a skill.
	h.click("tdd")
	h.choose("Enable in Project…", core.Tilde(proj.Root))
	if got := h.enabled(proj); !slices.Equal(got, []string{"review", "tdd"}) {
		t.Fatalf("project = %v, want [review tdd]", got)
	}
}

func TestChooseHomeFolderIsRefused(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	h.start()
	h.folder = h.home
	h.choose("Enable in Project…", "Choose Folder…")
	h.wantAlert("Can't enable skills in ~")
	if !strings.Contains(h.alert().message, "home directory") {
		t.Errorf("message = %q", h.alert().message)
	}
}

func TestFilterAndSearch(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	h.enable(core.Global, "review", core.EnableOptions{})
	h.start()
	h.click("Unused")
	h.want("tdd")
	h.wantNo("review")
	h.click("Enabled")
	h.want("review")
	h.wantNo("tdd")
	h.click("All")
	h.tt.Key(ui.Cmd, ui.KeyF)
	// The descriptions' words: the search covers the source too, whose temp
	// path has random letters but no spaces.
	h.typeText("use td")
	h.want("tdd")
	h.wantNo("review")

	// ⌘F selects the query, so typing replaces it.
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.typeText("use rev")
	h.want("review")
	h.wantNo("tdd")
}

func TestDisableCopyAsks(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{Mode: core.Copy})
	h.start()

	h.click("Disable in web")
	h.dismiss("Disable review in web?")
	if got := h.enabled(proj); len(got) != 1 {
		t.Fatalf("disabled without confirming: %v", got)
	}
	h.click("Disable in web")
	h.confirm("Disable review in web?")
	if got := h.enabled(proj); len(got) != 0 {
		t.Fatalf("project = %v, want nothing", got)
	}
}

func TestDisableModifiedCopyDiscards(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{Mode: core.Copy, Agents: []string{"universal", "claude-code"}})
	pls := h.status(proj).Enablements[0].Placements
	modified, kept := pls[0].Path, pls[1].Path
	writeFile(t, filepath.Join(modified, "notes.md"), "mine")
	h.start()
	h.want("Modified")

	h.click("Disable in web")
	h.wantAlert("Disable review in web?")
	if msg, want := h.alert().message, "This deletes the copied files:\n"+core.Tilde(modified)+" (local changes will be lost)\n"+core.Tilde(kept); msg != want {
		t.Errorf("message = %q, want %q", msg, want)
	}
	h.confirm("Disable review in web?")
	for _, p := range []string{modified, kept} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("copy %s left: %v", p, err)
		}
	}
}

func TestSwitchMode(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{})
	h.start()

	h.choose("Link", "Copy")
	if e := h.status(proj).Enablements[0]; e.Mode != core.Copy {
		t.Fatalf("mode = %s, want copy", e.Mode)
	}
	h.choose("Copy", "Link")
	h.confirm("Replace the copies of review with links?")
	if e := h.status(proj).Enablements[0]; e.Mode != core.Link {
		t.Fatalf("mode = %s, want link", e.Mode)
	}
}

func TestAgentsMenu(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{Agents: []string{"universal"}})
	h.start()

	h.click("Universal")
	h.click("Claude Code")
	e := h.status(proj).Enablements[0]
	if len(e.Placements) != 2 {
		t.Fatalf("placements = %+v, want two", e.Placements)
	}
	h.click("Universal")
	if e := h.status(proj).Enablements[0]; len(e.Placements) != 1 || !slices.Contains(e.Placements[0].Agents, "claude-code") {
		t.Fatalf("placements = %+v, want Claude Code's", e.Placements)
	}
}

func TestUpdateRefreshesCopies(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{Mode: core.Copy})
	writeSkill(t, h.path("pack", "skills", "review"), "review", "Use review.", "The new body.")
	commitAll(t, h.path("pack"))
	h.start()

	h.click("Check for Updates")
	h.want("Update All", "1 update available", "Update review")
	if n := h.a.updates.available(); n != 1 {
		t.Fatalf("available = %d, want 1", n)
	}
	h.click("Update review")
	if body, _ := os.ReadFile(filepath.Join(h.skill("review").Dir, "SKILL.md")); !strings.Contains(string(body), "The new body.") {
		t.Fatalf("library not updated: %s", body)
	}
	pl := h.status(proj).Enablements[0].Placements[0]
	if pl.Outdated {
		t.Error("the copy is still outdated")
	}
	if body, _ := os.ReadFile(filepath.Join(pl.Path, "SKILL.md")); !strings.Contains(string(body), "The new body.") {
		t.Errorf("copy not refreshed: %s", body)
	}
	h.wantNo("Update All")
}

// A check that finds a skill unchanged at a new commit records it, and the
// next update still applies.
func TestUpdateAfterVerifiedCommit(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	h.start()
	writeFile(t, h.path("pack", "README.md"), "unrelated")
	commitAll(t, h.path("pack"))
	h.click("Check for Updates")
	writeSkill(t, h.path("pack", "skills", "review"), "review", "Use review.", "The new body.")
	commitAll(t, h.path("pack"))
	h.click("Check for Updates")
	h.click("Update All")
	if got := h.alert(); got.title != "" {
		t.Fatalf("alert %q: %s", got.title, got.message)
	}
	h.want("The new body.")
}

// Quitting removes the checkouts of a check that finished after the window
// closed, when nothing posted to it runs.
func TestQuitRemovesUpdateCheckouts(t *testing.T) {
	h := newHarness(t)
	t.Setenv("TMPDIR", h.path())
	t.Setenv("TMP", h.path())
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	writeSkill(t, h.path("pack", "skills", "review"), "review", "Use review.", "The new body.")
	commitAll(t, h.path("pack"))
	h.start()
	if err := h.tt.Click("Check for Updates"); err != nil {
		t.Fatal(err)
	}
	h.a.work.Wait()
	if left, _ := filepath.Glob(h.path("myskills-update-*")); len(left) == 0 {
		t.Fatal("the check made no checkout")
	}
	h.a.close()
	if left, _ := filepath.Glob(h.path("myskills-update-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestNoUpdateForCurrentCopies(t *testing.T) {
	h := newHarness(t)
	dir := h.path("linked")
	writeSkill(t, filepath.Join(dir, "review"), "review", "Use review.", "The body of review.")
	if _, err := h.svc.LinkLocal(dir); err != nil {
		t.Fatal(err)
	}
	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{Mode: core.Copy})
	h.start()
	h.want("The body of review.")
	h.wantNo("Update review")
}

func TestUpdateAll(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	for _, name := range []string{"review", "tdd"} {
		writeSkill(t, h.path("pack", "skills", name), name, "Use "+name+".", "New "+name+".")
	}
	commitAll(t, h.path("pack"))
	h.start()

	h.click("Check for Updates")
	h.click("Update All")
	for _, name := range []string{"review", "tdd"} {
		if body, _ := os.ReadFile(filepath.Join(h.skill(name).Dir, "SKILL.md")); !strings.Contains(string(body), "New "+name+".") {
			t.Errorf("%s not updated: %s", name, body)
		}
	}
	if h.a.updates.checkouts.Load() != nil || h.a.updates.available() != 0 {
		t.Error("the check is kept after updating all")
	}
}

func TestRemoveFromLibrary(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	h.enable(core.Global, "review", core.EnableOptions{})
	writeSkill(t, h.path("pack", "skills", "review"), "review", "Use review.", "The new body.")
	commitAll(t, h.path("pack"))
	h.start()
	h.click("Check for Updates")

	h.click("Remove from Library…")
	h.wantAlert("Remove review from the library?")
	if msg := h.alert().message; !strings.Contains(msg, "Enabled in Global") {
		t.Errorf("message = %q", msg)
	}
	h.confirm("Remove review from the library?")
	if _, err := h.svc.Resolve("review"); err == nil {
		t.Fatal("review is still in the library")
	}
	if got := h.enabled(core.Global); len(got) != 0 {
		t.Errorf("global = %v, want nothing", got)
	}
	if n := h.a.updates.available(); n != 0 {
		t.Errorf("available = %d, want 0", n)
	}
	h.want("tdd")
}

func TestUpdateAllSkipsLocalChanges(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	for _, name := range []string{"review", "tdd"} {
		writeSkill(t, h.path("pack", "skills", name), name, "Use "+name+".", "New "+name+".")
	}
	commitAll(t, h.path("pack"))
	writeFile(t, filepath.Join(h.skill("tdd").Dir, "mine.md"), "mine")
	h.start()

	h.click("Check for Updates")
	h.click("Update All")
	h.wantAlert("Some updates were skipped")
	if msg := h.alert().message; !strings.Contains(msg, "tdd has local changes in the library") {
		t.Errorf("message = %q", msg)
	}
	h.confirm("Some updates were skipped")
	// review is updated; tdd still offers its update, which asks first.
	if h.a.updates.checkouts.Load() != nil {
		t.Error("the check's checkouts are kept")
	}
	if _, ok := h.a.updates.checks.Peek()[h.skill("review").Path]; ok {
		t.Error("review still has its check")
	}
	h.click("tdd")
	h.click("Update tdd")
	h.wantAlert("Discard local changes?")
	if msg := h.alert().message; msg != "Your changes to tdd in the library are replaced by the update." {
		t.Errorf("message = %q", msg)
	}
	h.confirm("Discard local changes?")
	if body, _ := os.ReadFile(filepath.Join(h.skill("tdd").Dir, "SKILL.md")); !strings.Contains(string(body), "New tdd.") {
		t.Errorf("tdd not updated: %s", body)
	}
}

func TestRefreshModifiedCopyAsks(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{Mode: core.Copy})
	copied := h.status(proj).Enablements[0].Placements[0].Path
	writeFile(t, filepath.Join(copied, "notes.md"), "mine")
	writeFile(t, filepath.Join(h.skill("review").Dir, "extra.md"), "library edit")
	h.start()

	h.click("Refresh")
	h.wantAlert("Discard local changes?")
	if msg := h.alert().message; msg != "These copies have local changes that will be lost:\n"+core.Tilde(copied) {
		t.Errorf("message = %q", msg)
	}
	h.confirm("Discard local changes?")
	if _, err := os.Stat(filepath.Join(copied, "notes.md")); !os.IsNotExist(err) {
		t.Errorf("the local change stayed: %v", err)
	}
}

// The arrows move in the list of the page shown, from the start and after
// going to another page and back, which keeps the skill chosen.
func TestPagesTakeTheKeyboard(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"pdf": "skills/pdf", "review": "skills/review", "tdd": "skills/tdd"}))
	h.start()
	down := func(want string) {
		t.Helper()
		h.tt.Key(0, ui.KeyDown)
		h.settle()
		if got := h.a.skills.path.Peek(); got != want {
			t.Fatalf("chosen %q, want %q", got, want)
		}
	}
	down("review")
	h.tt.Key(ui.Cmd, ui.Key4)
	h.settle()
	h.tt.Key(ui.Cmd, ui.Key1)
	h.settle()
	down("tdd")
}

// fill is the color that the row or the sidebar's page in r is filled with,
// at its end, where it has no text.
func (h *harness) fill(r ui.Rect) color.RGBA {
	return h.tt.Image().At(int(r.X+r.W)-4, int(r.Y+r.H/2)).(color.RGBA)
}

// rect is where text shows.
func (h *harness) rect(text string) ui.Rect {
	h.t.Helper()
	r, ok := h.tt.Find(text)
	if !ok {
		h.t.Fatalf("%s is not shown", text)
	}
	return r
}

// The chosen row is the same gray wherever the keyboard is, and under the
// pointer, whose hover is lighter on the others.
func TestListRowColors(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	h.start()
	hover := func(text string) {
		if err := h.tt.Hover(text); err != nil {
			t.Fatal(err)
		}
		h.settle()
	}
	row := h.rect("tdd")
	plain := h.fill(row)
	hover("tdd")
	hovered := h.fill(row)
	h.click("tdd")
	chosen := h.fill(row)
	if chosen.R != chosen.G || chosen.R >= hovered.R || hovered.R >= plain.R {
		t.Errorf("a row is %v, %v under the pointer and %v chosen, want ever darker grays", plain, hovered, chosen)
	}
	for _, step := range []struct {
		name string
		do   func()
	}{
		{"without the pointer", func() { hover("Search") }},
		{"with the keyboard in the search field", func() { h.tt.Key(ui.Cmd, ui.KeyF) }},
		{"in an inactive window", func() { h.tt.SetWindowActive(false) }},
	} {
		step.do()
		h.settle()
		if got := h.fill(row); got != chosen {
			t.Errorf("the chosen row is %v %s, want %v", got, step.name, chosen)
		}
	}
}

// A page opens as the pointer goes down, and neither the page left nor the one
// opened shows in the accent meanwhile.
func TestSidebarPress(t *testing.T) {
	h := newHarness(t).start()
	agents, find := h.rect("Agents"), h.rect("Find")
	plain := h.fill(agents)
	h.click("Agents")
	chosen := h.fill(agents)
	if chosen == plain {
		t.Fatal("the page chosen is not filled")
	}
	at := ui.Point{X: find.X + find.W/2, Y: find.Y + find.H/2}
	h.tt.Press(at, 0)
	h.settle()
	if page := h.a.page.Peek(); page != pageFind {
		t.Errorf("the page is %s while Find is pressed", page)
	}
	if left, opened := h.fill(agents), h.fill(find); left != plain || opened != chosen {
		t.Errorf("while Find is pressed, Agents is %v and Find %v, want %v and %v", left, opened, plain, chosen)
	}
	h.tt.Release(at)
	h.settle()
	h.tt.Type("tdd")
	if got := h.a.find.query.Peek(); got != "tdd" {
		t.Errorf("Find's field holds %q after typing, want the keyboard in it", got)
	}
}

func TestRapidPlacementCheckboxToggleBlocked(t *testing.T) {
	h := newHarness(t)
	if err := h.svc.AddAgent(agent.Agent{ID: "grok", Name: "Grok", Project: ".grok/skills"}); err != nil {
		t.Fatal(err)
	}
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{Agents: []string{"universal"}})
	h.start()

	h.click("Universal")
	if err := h.tt.Click("Claude Code"); err != nil {
		t.Fatal(err)
	}
	if !h.a.busy.PeekHas("review") {
		t.Fatal("review not busy immediately after checkbox click")
	}
	if h.a.working.PeekHas("review") {
		t.Fatal("working set before busyDelay elapsed")
	}
	h.wantNo("Working")

	if err := h.tt.Click("Grok"); err != nil {
		t.Fatal(err)
	}
	if h.tt.Checked("Grok") {
		t.Fatal("disabled placement checkbox flipped visually within busyDelay")
	}

	h.settle()
	e := h.status(proj).Enablements[0]
	if got := e.Agents(); !slices.Equal(got, []string{"universal", "claude-code"}) {
		t.Fatalf("agents = %v, want [universal claude-code]", got)
	}
}

func TestUpdateAllBlocksConcurrentCheckAndCheckoutLeak(t *testing.T) {
	h := newHarness(t)
	t.Setenv("TMPDIR", h.path())
	t.Setenv("TMP", h.path())
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	writeSkill(t, h.path("pack", "skills", "review"), "review", "Use review.", "Body v2.")
	commitAll(t, h.path("pack"))
	h.start()

	h.click("Check for Updates")
	h.want("Update All")

	if err := h.tt.Click("Update All"); err != nil {
		t.Fatal(err)
	}
	if !h.a.busy.PeekHas(updatesKey) {
		t.Fatal("updatesKey not busy immediately after clicking Update All")
	}
	if h.a.working.PeekHas(updatesKey) {
		t.Fatal("working set before busyDelay elapsed")
	}
	h.wantNo("Checking for updates")

	// Clicking Check for Updates within 300ms must not start a concurrent check.
	if err := h.tt.Click("Check for Updates"); err != nil {
		t.Fatal(err)
	}
	if c := h.a.updates.checking.Peek(); c.total != 0 {
		t.Fatalf("concurrent check started while Update All was busy: %+v", c)
	}
	h.settle()

	// Invoking updateAll while updatesKey is busy must not clear staged checkouts.
	writeSkill(t, h.path("pack", "skills", "review"), "review", "Use review.", "Body v3.")
	commitAll(t, h.path("pack"))
	h.click("Check for Updates")
	staged := h.a.updates.checkouts.Load()
	if staged == nil {
		t.Fatal("expected staged checkouts after Check for Updates")
	}
	h.a.busy.Add(updatesKey)
	h.a.updateAll()
	if got := h.a.updates.checkouts.Load(); got != staged {
		t.Fatal("updateAll cleared staged checkouts while updatesKey was busy")
	}
	if !h.a.updates.ready.Peek() {
		t.Fatal("updateAll cleared ready flag while updatesKey was busy")
	}
	h.a.busy.Delete(updatesKey)
	h.a.close()

	if left, _ := filepath.Glob(h.path("myskills-update-*")); len(left) != 0 {
		t.Errorf("leaked temporary checkouts: %v", left)
	}
}

func TestChooseFolderResolvesOffMainThreadAndCancels(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script")
	}
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}

	t.Run("off main thread", func(t *testing.T) {
		h := newHarness(t)
		h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
		proj := h.project("web")
		h.start()

		bin := h.path("bin")
		started := filepath.Join(bin, "started")
		release := filepath.Join(bin, "release")
		script := "#!/bin/sh\n" +
			"case \"$*\" in\n" +
			"  *\"rev-parse --show-toplevel\"*)\n" +
			"    : > '" + started + "'\n" +
			"    while [ ! -f '" + release + "' ]; do sleep 0.02; done\n" +
			"    ;;\n" +
			"esac\n" +
			"exec '" + realGit + "' \"$@\"\n"
		mkdirAll(t, bin)
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

		h.folder = proj.Root
		if err := h.tt.Click("Enable in Project…"); err != nil {
			t.Fatal(err)
		}
		if err := h.tt.ChooseMenuItem("Choose Folder…"); err != nil {
			t.Fatal(err)
		}

		// Pump UI frames while git rev-parse is blocked; the UI thread must stay responsive.
		deadline := time.Now().Add(5 * time.Second)
		for {
			h.tt.Frame()
			if _, err := os.Stat(started); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("ProjectScope did not invoke git rev-parse in background")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !h.a.busy.PeekHas("review") {
			t.Fatal("review not marked busy while ProjectScope runs")
		}

		writeFile(t, release, "")
		h.settle()
		if got := h.enabled(proj); !slices.Equal(got, []string{"review"}) {
			t.Fatalf("project = %v, want [review]", got)
		}
	})

	t.Run("cancels on close", func(t *testing.T) {
		h := newHarness(t)
		h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
		proj := h.project("web")
		h.start()

		bin := h.path("bin")
		started := filepath.Join(bin, "started")
		script := "#!/bin/sh\n" +
			"case \"$*\" in\n" +
			"  *\"rev-parse --show-toplevel\"*)\n" +
			"    : > '" + started + "'\n" +
			"    exec sleep 30\n" +
			"    ;;\n" +
			"esac\n" +
			"exec '" + realGit + "' \"$@\"\n"
		mkdirAll(t, bin)
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

		h.folder = proj.Root
		if err := h.tt.Click("Enable in Project…"); err != nil {
			t.Fatal(err)
		}
		if err := h.tt.ChooseMenuItem("Choose Folder…"); err != nil {
			t.Fatal(err)
		}

		deadline := time.Now().Add(5 * time.Second)
		for {
			h.tt.Frame()
			if _, err := os.Stat(started); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("ProjectScope did not invoke git rev-parse in background")
			}
			time.Sleep(10 * time.Millisecond)
		}

		closed := make(chan struct{})
		go func() {
			h.a.close()
			close(closed)
		}()
		select {
		case <-closed:
		case <-time.After(5 * time.Second):
			t.Fatal("app.close() hung waiting on blocked git rev-parse subprocess")
		}
	})
}
