package main

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/legibet/myskills/internal/core"
	"github.com/legibet/myskills/internal/skill"
	"github.com/legibet/myskills/internal/source"
)

// skillsPage is the state of the Skills page.
type skillsPage struct {
	query  *ui.Signal[string]
	filter *ui.Signal[int]    // showAll, showEnabled or showUnused
	path   *ui.Signal[string] // the skill chosen
	width  *ui.Signal[float32]

	field *ui.TextInputElement
	list  *ui.ListElement[skillRow, string]
	rows  *ui.Memo[[]skillRow]
}

const (
	showAll = iota
	showEnabled
	showUnused
)

func newSkillsPage() skillsPage {
	return skillsPage{query: ui.NewSignal(""), filter: ui.NewSignal(showAll), path: ui.NewSignal(""), width: ui.NewSignal[float32](listWidth)}
}

// skillRow is what the list shows of a skill.
type skillRow struct {
	path, name, dir string
	detail          string // its source and where it is enabled
	badges          []badge
}

// badge is a state a skill's row shows.
type badge struct {
	text  string
	color s.Color
}

// skillRows returns the library skills the search and the filter leave.
func (a *app) skillRows() []skillRow {
	d := a.data.Get()
	var rows []skillRow
	for _, sk := range d.lib {
		uses := d.uses(sk.Path)
		filter := a.skills.filter.Get()
		if filter == showEnabled && len(uses) == 0 || filter == showUnused && len(uses) > 0 {
			continue
		}
		if !matches(a.skills.query.Get(), sk.Path, sk.Name, sk.Description, sk.SourceLabel()) {
			continue
		}
		rows = append(rows, skillRow{
			path: sk.Path, name: sk.Name, dir: d.skillDir(sk),
			detail: core.Tilde(sk.SourceLabel()) + " · " + where(uses),
			badges: a.badges(sk, uses),
		})
	}
	return rows
}

func (a *app) badges(sk core.Skill, uses []use) []badge {
	var out []badge
	switch {
	case !sk.Valid():
		out = append(out, badge{"Invalid", s.Palette.Danger})
	case a.updates.checks.Get()[sk.Path].State == core.Available:
		out = append(out, badge{"Update", s.Palette.Accent})
	}
	if slices.ContainsFunc(uses, func(u use) bool { return u.Outdated() }) {
		out = append(out, badge{"Outdated", s.Palette.Warning})
	}
	if sk.Modified || slices.ContainsFunc(uses, func(u use) bool { return u.Modified() }) {
		out = append(out, badge{"Modified", s.Palette.Warning})
	}
	return out
}

// where says where a skill is enabled: "Global, 2 projects".
func where(uses []use) string {
	var parts []string
	projects := len(uses)
	if projects > 0 && uses[0].place.scope.IsGlobal() {
		parts = append(parts, "Global")
		projects--
	}
	if projects > 0 {
		parts = append(parts, plural(projects, "project", "projects"))
	}
	if len(parts) == 0 {
		return "Not enabled"
	}
	return strings.Join(parts, ", ")
}

// show opens a skill on the Skills page.
func (a *app) show(path string) {
	p := &a.skills
	p.query.Set("")
	p.filter.Set(showAll)
	p.path.Set(path)
	a.open(pageSkills)
	p.list.ScrollTo(slices.IndexFunc(p.rows.Peek(), func(r skillRow) bool { return r.path == path }), s.Center)
}

func (a *app) skillsView() {
	p := &a.skills
	p.rows = derive(a.skillRows)
	// The first row stands in for a skill chosen that the rows don't have.
	ui.WatchFunc(p.rows.Get, func(rows, _ []skillRow) {
		if len(rows) > 0 && !slices.ContainsFunc(rows, func(r skillRow) bool { return r.path == p.path.Peek() }) {
			p.path.Set(rows[0].path)
		}
	}, nil)
	columns(p.width, func() {
		bar().Children(func() {
			paneTitle("Skills", a.libraryDetail)
			a.updateActions()
		})
		ui.Column().Style(s.Padding(0, 12, 10, 12), s.Gap(8)).Children(func() {
			p.field = searchField(p.query, "Search")
			chips(p.filter, "Show", "All", "Enabled", "Unused")
		})
		p.list = ui.List(p.rows, func(r skillRow) string { return r.path }, func(sk skillRow, r ui.ListRow) {
			listRow(r, func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.RichText(func() { nameAndDir(sk.name, sk.dir) }).Style(oneLine, s.Grow(1), s.Shrink(1))
					for _, b := range sk.badges {
						tag(b.text, b.color)
					}
				})
				rowDetail(sk.detail).TruncateMiddle()
			})
		}).Select(p.path).RowLabel(func(r skillRow) string { return r.name })
		pageList(p.list, "Skills").Children(func() {
			ui.Show(func() bool { return a.data.Get().loaded() && len(a.data.Get().lib) > 0 }, func() {
				ui.Text("No skills match").Style(small, s.Padding(20), s.TextAlign(s.Center))
			})
		})
	}, func() {
		pane := func() string {
			switch d := a.data.Get(); {
			case !d.loaded():
				return "loading"
			case len(d.lib) == 0:
				return "empty"
			case len(p.rows.Get()) == 0:
				return ""
			}
			return "skill"
		}
		ui.DynamicOn(pane, func(pane string) {
			switch pane {
			case "loading":
				bar()
				waiting("Loading…")
			case "empty":
				bar()
				emptyState("Your library is empty", "Add skills from skills.sh, a git repository or a folder, then enable them where you need them.", func() {
					primary("Find Skills").OnClick(func() { a.open(pageFind) })
				})
			case "skill":
				ui.DynamicOn(p.path.Get, a.skillDetail)
			}
		})
	})
}

// nameAndDir is a skill's name, and the folder that tells it from others of
// that name, in a RichText.
func nameAndDir(name, dir string) {
	ui.Text(name).Style(strong)
	if dir != "" {
		ui.Text("  " + dir).Style(s.Opacity(0.6))
	}
}

// libraryDetail is the line under the Skills title: how many skills, or how
// the check for updates goes.
func (a *app) libraryDetail() string {
	d := a.data.Get()
	switch c := a.updates.checking.Get(); {
	case c.total == 0:
	case c.done == 0:
		return "Checking for updates…"
	default:
		return fmt.Sprintf("Checking %d of %d…", c.done, c.total)
	}
	if n := a.updates.available(); n > 0 {
		return plural(n, "update", "updates") + " available"
	}
	if !d.loaded() {
		return ""
	}
	return plural(len(d.lib), "skill", "skills")
}

// skillDetail is the skill chosen: what it is, where it is enabled, and its
// SKILL.md. Each part is made anew only when what it shows changed.
func (a *app) skillDetail(path string) {
	sk := derive(func() core.Skill {
		sk, _ := a.data.Get().skill(path)
		return sk
	})
	detailBar(func() { a.skillActions(path, sk) })
	detailPane(func() {
		ui.Dynamic(func() {
			sk := sk.Get()
			detailHeader(sk.Name, sk.Description, func() {
				label := core.Tilde(sk.SourceLabel())
				if url := webURL(sk); url != "" {
					webLink(label, url)
				} else {
					pathText(label).Selectable()
				}
				if sk.Path != sk.Name {
					dot()
					pathText(sk.Path).Style(s.NoShrink(true)).Selectable()
				}
			})
		})
		notes := derive(func() []string { return a.notes(sk.Get()) })
		ui.For(notes, func(n string) string { return n }, note)
		ui.Show(func() bool { return sk.Get().Valid() }, func() {
			section("Enabled in", func() { a.enabledIn(path) })
		})
		a.skillDoc(path)
	})
}

type docRequest struct {
	data *data
	dir  string
}

// skillDoc loads SKILL.md off the main thread for the selected skill and
// refreshes it when a reload replaces a.data, discarding stale results.
func (a *app) skillDoc(path string) {
	loaded := ui.NewSignalFunc(doc{}, func(x, y doc) bool { return reflect.DeepEqual(x, y) })
	loading := ui.NewSignal(false)
	var seq uint64
	disposed := false
	ui.OnCleanup(func() {
		disposed = true
		seq++
	})
	ui.Watch(func() docRequest {
		d := a.data.Get()
		sk, ok := d.skill(path)
		if !ok || !sk.Valid() {
			return docRequest{data: d}
		}
		return docRequest{data: d, dir: sk.Dir}
	}, func(req, _ docRequest) {
		seq++
		gen := seq
		if req.dir == "" {
			loading.Set(false)
			loaded.Set(doc{})
			return
		}
		if loaded.Peek().meta.Name == "" {
			loading.Set(true)
		}
		go func() {
			var out doc
			if meta, err := skill.Read(req.dir); err == nil {
				body, _ := skill.Body(req.dir)
				out = doc{meta: meta, body: body}
			}
			a.c.Post(func() {
				if disposed || seq != gen {
					return
				}
				loading.Set(false)
				loaded.Set(out)
			})
		}()
	})
	ui.Dynamic(func() {
		if d := loaded.Get(); d.meta.Name != "" {
			docView(d)
			return
		}
		if loading.Get() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				spinner("Loading")
				ui.Text("Loading SKILL.md…").Style(small)
			})
		}
	})
}

// webURL is the repository page of a git skill, or "".
func webURL(sk core.Skill) string {
	if sk.Linked || sk.Record == nil || sk.Record.Source.Type != "git" {
		return ""
	}
	src := sk.Record.Source
	return source.WebURL(src.URL, src.Ref, src.Path)
}

// skillActions are the detail bar's: its files, removing it, and Update,
// the primary action while the last check found one.
func (a *app) skillActions(path string, sk *ui.Memo[core.Skill]) {
	busy := a.showsWork(path)
	ui.Show(busy, func() { toolSpinner("Working") })
	toolButton(iconReveal, revealLabel).OnClick(func() { a.desk.reveal(sk.Peek().Dir) })
	toolButton(iconFile, "Open SKILL.md").Disabled(func() bool { return !sk.Get().Valid() }).
		OnClick(func() { a.desk.open(filepath.Join(sk.Peek().Dir, skill.FileName)) })
	toolButton(iconTrash, "Remove from Library…").Disabled(busy).OnClick(func() { a.confirmRemove(sk.Peek()) })
	ui.DynamicOn(func() string {
		switch {
		case !sk.Get().Updatable() && !a.data.Get().outdated(path):
			return ""
		case a.updates.checks.Get()[path].State == core.Available:
			return "primary"
		}
		return "plain"
	}, func(kind string) {
		var b ui.Element
		switch kind {
		case "":
			return
		case "primary":
			b = primary("Update")
		default:
			b = button("Update")
		}
		b.Label("Update " + sk.Peek().Name).Style(s.Margin(0, 0, 0, 6)).Disabled(busy).OnClick(func() { a.update(sk.Peek()) })
	})
}

// notes say what is wrong with a skill, or what its last check found.
func (a *app) notes(sk core.Skill) []string {
	var out []string
	if !sk.Valid() {
		out = append(out, "This skill can't be enabled: "+sk.Issue)
	}
	if sk.Modified {
		out = append(out, "Edited in the library since it was added; updating replaces the edits.")
	}
	switch c := a.updates.checks.Get()[sk.Path]; c.State {
	case core.RemovedUpstream:
		out = append(out, "Removed upstream; the library keeps its copy.")
	case core.CheckFailed:
		out = append(out, "Couldn't check for an update: "+c.Err.Error())
	}
	return out
}

// enabledIn lists the places with the skill, Global always, and enables it
// in a project.
func (a *app) enabledIn(path string) {
	rows := derive(func() []placement {
		d := a.data.Get()
		sk, ok := d.skill(path)
		if !ok {
			return nil
		}
		var rows []placement
		for _, p := range d.places {
			if e, ok := p.enablement(path); ok || p.scope.IsGlobal() {
				rows = append(rows, placement{skill: sk, scope: p.scope, dirs: p.dirs, how: e})
			}
		}
		return rows
	})
	a.placementCard(rows.Get, placeLead, func() {
		ui.Row().Style(rowStyle, s.MinHeight(42)).Children(func() {
			action(iconAdd, "Enable in Project…").Disabled(a.showsWork(path)).Menu(func(m *ui.Menu) { a.projectsMenu(m, path) })
		})
	})
}

// projectsMenu enables a skill in a known project that doesn't have it, or
// in a folder chosen.
func (a *app) projectsMenu(m *ui.Menu, path string) {
	d := a.data.Peek()
	sk, ok := d.skill(path)
	if !ok {
		return
	}
	known := false
	for _, p := range d.places {
		if _, ok := p.enablement(path); ok || p.scope.IsGlobal() {
			continue
		}
		known = true
		m.Item(core.Tilde(p.scope.Root)).OnClick(func() {
			a.enable(p.scope, sk, core.EnableOptions{Mode: core.Link})
		})
	}
	if known {
		m.Separator()
	}
	m.Item("Choose Folder…").OnClick(func() {
		a.chooseFolder("Choose a project folder", func(dir string) {
			sc, err := a.svc.ProjectScope(dir) // docs/enabling.md
			if err != nil {
				a.fail("Can't enable skills in "+core.Tilde(dir), err)
				return
			}
			a.enable(sc, sk, core.EnableOptions{})
		})
	})
}

// docView shows a SKILL.md: the optional frontmatter fields that are set,
// then the body, as a document.
func docView(d doc) {
	fields := [][2]string{{"License", d.meta.License}, {"Compatibility", d.meta.Compatibility}, {"Allowed tools", d.meta.AllowedTools}}
	for _, k := range slices.Sorted(maps.Keys(d.meta.Metadata)) {
		fields = append(fields, [2]string{k, d.meta.Metadata[k]})
	}
	fields = slices.DeleteFunc(fields, func(f [2]string) bool { return f[1] == "" })
	section("SKILL.md", func() {
		card(func() {
			if len(fields) > 0 {
				ui.Box().Style(s.Columns(s.Tracks(s.FitContent(), s.Fr(1))), s.GapX(20), s.GapY(6), s.Padding(12, 20)).Children(func() {
					for _, f := range fields {
						ui.Text(f[0]).Style(small)
						ui.Text(f[1]).Style(smallSize).Selectable()
					}
				})
			}
			ui.Column().Style(s.Padding(18, 20, 20, 20)).Children(func() { markdown.View(d.body, docOptions) })
		})
	})
}

// docOptions is the look of a SKILL.md: headings a step smaller than a
// page's, as the document sits under the skill's own title.
var docOptions = func() *markdown.Options {
	th := &markdown.Theme{}
	for i, size := range []float32{1.3, 1.15, 1.05, 1, 0.95, 0.9} {
		th.Headings[i] = markdown.HeadingStyle{Size: size, Weight: 650, Top: 1.3, Bottom: 0.5}
	}
	return &markdown.Options{Theme: th}
}()

// updates is the last check for updates.
type updates struct {
	checking *ui.Signal[progress]
	checks   *ui.Signal[map[string]core.UpdateCheck] // by library path; replaced, never changed
	ready    *ui.Signal[bool]                        // the checkouts are there for Update All

	// checkouts are what the check compared. The check leaves them here off
	// the main thread, where quitting finds them: a window that closed runs
	// nothing posted to it.
	checkouts atomic.Pointer[core.Updates]
}

// updatesKey is the op.key of updating every skill.
const updatesKey = "updates:"

// progress is how many sources a check is done with: zero while none runs.
type progress struct{ done, total int }

func newUpdates() updates {
	return updates{
		checking: ui.NewSignal(progress{}),
		checks:   ui.NewSignalFunc[map[string]core.UpdateCheck](nil, nil),
		ready:    ui.NewSignal(false),
	}
}

// available counts the updates the last check found.
func (u *updates) available() int {
	n := 0
	for _, c := range u.checks.Get() {
		if c.State == core.Available {
			n++
		}
	}
	return n
}

// forget drops what the last check found of skills that changed since.
func (u *updates) forget(paths ...string) {
	u.checks.Update(func(checks map[string]core.UpdateCheck) map[string]core.UpdateCheck {
		checks = maps.Clone(checks)
		for _, path := range paths {
			delete(checks, path)
		}
		return checks
	})
}

// keep keeps the checkouts of a check, nil for none, and removes those of
// the check before.
func (u *updates) keep(found *core.Updates) {
	if old := u.checkouts.Swap(found); old != nil {
		_ = old.Close()
	}
}

// updateActions are the Skills bar's: updating all that the last check
// found, and checking again.
func (a *app) updateActions() {
	u := &a.updates
	busy := a.showsWork(updatesKey)
	ui.Show(func() bool { return u.available() > 0 && u.ready.Get() && u.checking.Get().total == 0 }, func() {
		primary("Update All").Disabled(busy).OnClick(a.updateAll)
	})
	ui.Show(func() bool { return u.checking.Get().total > 0 || busy() }, func() { toolSpinner("Checking for updates") }, func() {
		toolButton(iconRefresh, "Check for Updates").Disabled(func() bool { return len(a.data.Get().lib) == 0 }).OnClick(a.checkUpdates)
	})
}

// checkUpdates checks every updatable skill (docs/library.md).
func (a *app) checkUpdates() {
	u := &a.updates
	skills := slices.DeleteFunc(slices.Clone(a.data.Peek().lib), func(sk core.Skill) bool { return !sk.Updatable() })
	if len(skills) == 0 {
		a.toast("No skill has a source to update from")
		return
	}
	if u.checking.Peek().total > 0 {
		return
	}
	u.checking.Set(progress{total: len(skills)})
	a.work.Go(func() {
		found, err := a.svc.CheckUpdates(a.ctx, skills, func(done, total int) {
			a.c.Post(func() { u.checking.Set(progress{done, total}) })
		})
		if err == nil {
			u.keep(found)
		}
		if a.ctx.Err() != nil {
			return
		}
		a.c.Post(func() {
			u.checking.Set(progress{})
			if err != nil {
				a.fail("Couldn't check for updates", err)
				return
			}
			u.ready.Set(true)
			checks := map[string]core.UpdateCheck{}
			failed := 0
			for _, ch := range found.Checks {
				checks[ch.Skill.Path] = ch
				if ch.State == core.CheckFailed {
					failed++
				}
			}
			u.checks.Set(checks)
			a.reload() // the check records the commits it verified, which updating compares
			switch {
			case failed > 0:
				a.toast("Couldn't check " + plural(failed, "skill", "skills"))
			case u.available() == 0:
				a.toast("Every skill is up to date")
			}
		})
	})
}

// update is the TUI's u: check the skill and update the library, then
// refresh its outdated copies in each place. Each step is its own change,
// so that discarding the local changes of one forces only that one.
func (a *app) update(sk core.Skill) {
	d := a.data.Peek()
	var places []core.Scope
	for _, u := range d.uses(sk.Path) {
		if len(copiesOf(u.Enablement, nil)) > 0 {
			places = append(places, u.place.scope)
		}
	}
	stale := d.outdated(sk.Path)
	var refresh func(places []core.Scope)
	refresh = func(places []core.Scope) {
		if len(places) == 0 {
			return
		}
		o := a.refresh(places[0], []string{sk.Path}, sk.Path, "Couldn't refresh the copies of "+sk.Name+" in "+placeName(places[0]))
		o.then = func() { refresh(places[1:]) }
		a.start(o, false)
	}
	if !sk.Updatable() {
		refresh(places)
		return
	}
	a.start(op{key: sk.Path, fail: "Couldn't update " + sk.Name, discard: "Your changes to " + sk.Name + " in the library are replaced by the update.", run: func(force bool) outcome {
		state, err := a.svc.UpdateSkill(a.ctx, sk, force)
		switch {
		case err != nil:
			return outcome{err: err}
		case state == core.RemovedUpstream:
			return outcome{warnings: []string{sk.Name + " was removed upstream; the library keeps its copy"}}
		case state != core.Available && !stale:
			return outcome{note: sk.Name + " is up to date"}
		}
		return outcome{}
	}, then: func() {
		a.updates.forget(sk.Path)
		refresh(places)
	}}, false)
}

// updateAll installs every update the last check found, then refreshes the
// outdated copies of the skills updated in every place. Skills and copies
// with local changes are skipped, as the CLI's update does; updating one
// alone asks whether to discard them.
func (a *app) updateAll() {
	// The work takes the check's checkouts, and removes them when done.
	found := a.updates.checkouts.Swap(nil)
	a.updates.ready.Set(false)
	var paths []string
	for path, ch := range a.updates.checks.Peek() {
		if ch.State == core.Available {
			paths = append(paths, path)
		}
	}
	places := a.data.Peek().places
	a.start(op{key: updatesKey, fail: "Some updates were skipped", run: func(bool) outcome {
		defer func() { _ = found.Close() }()
		var out outcome
		var updated, skipped []string
		for _, r := range a.svc.ApplyUpdates(found, paths, false) {
			switch {
			case r.Updated:
				updated = append(updated, r.Skill)
			case errors.Is(r.Err, core.ErrModified):
				skipped = append(skipped, r.Skill+" has local changes in the library")
			case r.Err != nil:
				skipped = append(skipped, r.Skill+": "+r.Err.Error())
			}
		}
		a.c.Post(func() { a.updates.forget(updated...) })
		if len(updated) > 0 {
			for _, p := range places {
				results, err := a.svc.RefreshCopies(p.scope, updated, false)
				for _, r := range results {
					out.warnings = append(out.warnings, warnings(r)...)
				}
				if err != nil {
					skipped = append(skipped, placeName(p.scope)+": "+err.Error())
				}
			}
		}
		if len(skipped) > 0 {
			// Not ErrModified: confirming would force updates already applied.
			out.err = errors.New(strings.Join(skipped, "\n"))
		}
		return out
	}}, false)
}

// confirmRemove asks before removing a skill from the library (docs/library.md).
func (a *app) confirmRemove(sk core.Skill) {
	d := a.data.Peek()
	affected := []string{sk.Path}
	var body []string
	if sk.Linked {
		var others []string
		for _, o := range d.lib {
			if o.Entry == sk.Entry && o.Path != sk.Path {
				others = append(others, o.Name)
				affected = append(affected, o.Path)
			}
		}
		body = append(body, fmt.Sprintf("%s belongs to the linked folder %s. The whole entry leaves the library: only the link is removed, never the files behind it.", sk.Name, sk.SourceLabel()))
		if len(others) > 0 {
			body = append(body, "Also removed: "+strings.Join(others, ", ")+".")
		}
	} else {
		body = append(body, "Deletes "+core.Tilde(sk.Dir)+".")
	}
	var places []string
	for _, p := range d.places {
		if slices.ContainsFunc(affected, func(path string) bool { _, ok := p.enablement(path); return ok }) {
			places = append(places, placeName(p.scope))
		}
	}
	if len(places) > 0 {
		body = append(body, "Enabled in "+strings.Join(places, ", ")+": links there are removed, copies stay as unmanaged files.")
	}
	a.ask("Remove "+sk.Name+" from the library?", strings.Join(body, "\n\n"), "Remove", func() {
		a.start(op{key: sk.Path, fail: "Couldn't remove " + sk.Name, run: func(bool) outcome {
			res, err := a.svc.Remove(sk)
			out := outcome{err: err, warnings: res.Warnings}
			if n := len(res.Released); n > 0 {
				out.warnings = append(out.warnings, plural(n, "copy", "copies")+" left in place as unmanaged files")
			}
			return out
		}, then: func() { a.updates.forget(affected...) }}, false)
	})
}
