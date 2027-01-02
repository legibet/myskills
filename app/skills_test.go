package main

import (
	"errors"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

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
	proj2 := h.project("api")
	proj3 := h.project("cli")
	h.start()
	h.want("review", "tdd", "Not enabled", "The body of review.")

	h.click("Enable")
	if got := h.enabled(core.Global); !slices.Equal(got, []string{"review"}) {
		t.Fatalf("global = %v, want [review]", got)
	}

	// With no other known projects, Enable in Project… opens the folder chooser directly.
	h.folder = proj.Root
	h.click("Enable in Project…")
	if got := h.tt.Menu(); len(got) > 0 {
		t.Fatalf("opened menu with no known projects: %q", got)
	}
	if got := h.enabled(proj); !slices.Equal(got, []string{"review"}) {
		t.Fatalf("project = %v, want [review]", got)
	}
	h.want("web", "Global, 1 project")

	// A known project without the skill opens the menu with it and Choose Folder….
	h.click("tdd")
	h.folder = proj2.Root
	h.choose("Enable in Project…", "Choose Folder…")
	if got := h.enabled(proj2); !slices.Equal(got, []string{"tdd"}) {
		t.Fatalf("project2 = %v, want [tdd]", got)
	}

	h.choose("Enable in Project…", core.Tilde(proj.Root))
	if got := h.enabled(proj); !slices.Equal(got, []string{"review", "tdd"}) {
		t.Fatalf("project = %v, want [review tdd]", got)
	}

	// Once every known project has the skill, it returns to opening the folder chooser directly.
	h.folder = proj3.Root
	h.click("Enable in Project…")
	if got := h.tt.Menu(); len(got) > 0 {
		t.Fatalf("opened menu once all known projects had the skill: %q", got)
	}
	if got := h.enabled(proj3); !slices.Equal(got, []string{"tdd"}) {
		t.Fatalf("project3 = %v, want [tdd]", got)
	}
}

func TestChooseHomeFolderIsRefused(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	h.start()
	h.folder = h.home
	h.click("Enable in Project…")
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
		if _, err := os.Stat(p); !errors.Is(err, fs.ErrNotExist) {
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

	h.want("Added ")
	before := h.rect("Remove from Library…")
	h.click("Update review")
	h.want("✓ Updated", "Updated "+h.skill("review").Record.UpdatedAt.Local().Format("Jan 2, 2006"))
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
	h.tt.Advance(4 * time.Second)
	h.click("Update review")
	h.want("✓ Up to date")
	if h.rect("Remove from Library…") != before {
		t.Error("the update result moved the toolbar buttons")
	}
	h.click("tdd")
	h.want("Update tdd")
	h.wantNo("✓ Up to date")
}

// A check that finds a skill unchanged at a new commit records it, and the
// next update still applies.
func TestUpdateAfterVerifiedCommit(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	h.start()
	writeFile(t, h.path("pack", "README.md"), "unrelated")
	commitAll(t, h.path("pack"))
	h.click("Update All Skills")
	h.want("All up to date", "Added ")
	writeSkill(t, h.path("pack", "skills", "review"), "review", "Use review.", "The new body.")
	commitAll(t, h.path("pack"))
	h.click("Update All Skills")
	if got := h.alert(); got.title != "" {
		t.Fatalf("alert %q: %s", got.title, got.message)
	}
	h.want("The new body.", "1 skill updated")
	h.wantNo("All up to date")
}

func TestLinkedSkillRefreshesOnlyOutdatedCopies(t *testing.T) {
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
	h.wantNo("Update review", "Refresh Copies", "Added ")
	writeSkill(t, filepath.Join(dir, "review"), "review", "Use review.", "New content.")
	h.a.reload()
	h.settle()
	h.click("Refresh Copies")
	h.want("review: Refreshed")
	if h.status(proj).Enablements[0].Outdated() {
		t.Fatal("copy still outdated")
	}
}

func TestUpdateAll(t *testing.T) {
	h := newHarness(t)
	t.Setenv("TMPDIR", h.path())
	t.Setenv("TMP", h.path())
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	proj := h.project("web")
	h.enable(proj, "review", core.EnableOptions{Mode: core.Copy})
	for _, name := range []string{"review", "tdd"} {
		writeSkill(t, h.path("pack", "skills", name), name, "Use "+name+".", "New "+name+".")
	}
	commitAll(t, h.path("pack"))
	h.start()

	h.click("Search")
	h.typeText("tdd")
	h.click("Update All Skills")
	h.want("2 skills updated")
	if h.status(proj).Enablements[0].Outdated() {
		t.Error("copy of the filtered-out skill is still outdated")
	}
	for _, name := range []string{"review", "tdd"} {
		if body, _ := os.ReadFile(filepath.Join(h.skill(name).Dir, "SKILL.md")); !strings.Contains(string(body), "New "+name+".") {
			t.Errorf("%s not updated: %s", name, body)
		}
	}
	if left, _ := filepath.Glob(h.path("myskills-update-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestRemoveFromLibrary(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	h.enable(core.Global, "review", core.EnableOptions{})
	h.start()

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
	h.want("tdd")
}

func TestUpdateAllReportsUnavailableSources(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review"}))
	writeSkill(t, h.path("tdd"), "tdd", "Use tdd.", "The body of tdd.")
	h.add(h.path("tdd"))
	h.start()
	if err := os.Rename(h.path("pack"), h.path("moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(h.path("tdd", "SKILL.md")); err != nil {
		t.Fatal(err)
	}

	h.click("Update All Skills")
	h.wantAlert("Some updates were skipped")
	h.want("review:", "tdd was removed upstream")
	h.confirm("Some updates were skipped")
	h.wantNo("All up to date")
	h.click("tdd")
	h.want("The body of tdd.")
}

func TestUpdateAllSkipsLocalChanges(t *testing.T) {
	h := newHarness(t)
	h.add(h.repo("pack", map[string]string{"review": "skills/review", "tdd": "skills/tdd"}))
	for _, name := range []string{"review", "tdd"} {
		writeSkill(t, h.path("pack", "skills", name), name, "Use "+name+".", "New "+name+".")
	}
	commitAll(t, h.path("pack"))
	writeFile(t, filepath.Join(h.skill("tdd").Dir, "mine.md"), "mine")
	h.enable(core.Global, "review", core.EnableOptions{Mode: core.Copy, Agents: []string{"universal"}})
	copyEdit := filepath.Join(h.status(core.Global).Enablements[0].Placements[0].Path, "mine.md")
	writeFile(t, copyEdit, "mine")
	h.start()

	h.click("Update All Skills")
	h.wantAlert("Some updates were skipped")
	if msg := h.alert().message; !strings.Contains(msg, "tdd has local changes in the library") {
		t.Errorf("message = %q", msg)
	}
	h.confirm("Some updates were skipped")
	h.want("New review.", "1 skill updated", "Outdated")
	if _, err := os.Stat(copyEdit); err != nil {
		t.Fatal(err)
	}
	h.click("Update review")
	h.confirm("Discard local changes?")
	h.want("✓ Refreshed")
	h.wantNo("Outdated")
	if _, err := os.Stat(filepath.Join(h.skill("tdd").Dir, "mine.md")); err != nil {
		t.Fatal(err)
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
	if _, err := os.Stat(filepath.Join(copied, "notes.md")); !errors.Is(err, fs.ErrNotExist) {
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
