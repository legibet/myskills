package main

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/legibet/myskills/internal/core"
	"github.com/legibet/myskills/internal/skill"
	"github.com/legibet/myskills/internal/source"
)

// skillsPage is the state of the Skills page.
type skillsPage struct {
	query        *ui.Signal[string]
	filter       *ui.Signal[int]    // showAll, showEnabled or showUnused
	path         *ui.Signal[string] // the skill chosen
	width        *ui.Signal[float32]
	updateStatus *ui.Signal[string] // Update All, shown under the page title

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
	return skillsPage{
		query: ui.NewSignal(""), filter: ui.NewSignal(showAll), path: ui.NewSignal(""),
		width: ui.NewSignal[float32](listWidth), updateStatus: ui.NewSignal(""),
	}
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
			badges: badges(sk, uses),
		})
	}
	return rows
}

func badges(sk core.Skill, uses []use) []badge {
	var out []badge
	if !sk.Valid() {
		out = append(out, badge{"Invalid", s.Palette.Danger})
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
			ui.Show(a.showsWork(updatesKey), func() {
				toolSpinner("Updating skills")
			}, func() {
				toolButton(iconRefresh, "Update All Skills").Disabled(func() bool {
					return a.busy.Len() > 0 || !slices.ContainsFunc(a.data.Get().lib, core.Skill.Updatable)
				}).OnClick(a.updateAll)
			})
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

// libraryDetail shows the library size until the first Update All.
func (a *app) libraryDetail() string {
	if status := a.skills.updateStatus.Get(); status != "" {
		return status
	}
	d := a.data.Get()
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
					pathText(sk.Path).Selectable()
				}
				if label, date := sk.VersionDate(); label != "" {
					dot()
					ui.Text(label + " " + date.Format("Jan 2, 2006")).Style(s.NoShrink(true))
				}
			})
		})
		notes := derive(func() []string { return skillNotes(sk.Get()) })
		ui.For(notes, func(n string) string { return n }, note)
		ui.Show(func() bool { return sk.Get().Valid() }, func() {
			section("Enabled in", func() { a.enabledIn(path) })
		})
		doc := derive(func() doc { return a.data.Get().docs[path] })
		ui.Dynamic(func() {
			if d := doc.Get(); d.meta.Name != "" {
				docView(d)
			}
		})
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

// skillActions are the actions on the selected skill.
func (a *app) skillActions(path string, sk *ui.Memo[core.Skill]) {
	busy := a.showsWork(path)
	ui.Show(busy, func() { toolSpinner("Working") })
	toolButton(iconReveal, revealLabel).OnClick(func() { a.desk.reveal(sk.Peek().Dir) })
	toolButton(iconFile, "Open SKILL.md").Disabled(func() bool { return !sk.Get().Valid() }).
		OnClick(func() { a.desk.open(filepath.Join(sk.Peek().Dir, skill.FileName)) })
	changing := func() bool { return busy() || a.busy.Has(updatesKey) }
	toolButton(iconTrash, "Remove from Library…").Disabled(changing).OnClick(func() { a.confirmRemove(sk.Peek()) })
	ui.Show(func() bool { return sk.Get().Updatable() || a.data.Get().outdated(path) }, func() {
		result := ui.NewSignal("")
		showing := func() bool { return result.Get() != "" }
		label := func() string {
			if showing() {
				return result.Get()
			}
			if sk.Get().Updatable() {
				return "Update"
			}
			return "Refresh Copies"
		}
		// Reserve room for the result so the neighboring tools stay put.
		b := button(label).Label(func() string { return label() + " " + sk.Get().Name }).
			Style(s.Margin(0, 0, 0, 6), s.MinWidth(func() float32 { return ui.Current().Theme().FontSize * 7.25 }),
				s.When(showing, s.Padding(5, 4), s.Disabled(s.Opacity(1), s.Background(s.Transparent)))).
			Disabled(func() bool { return changing() || showing() })
		b.OnClick(func() {
			current := sk.Peek()
			a.update(current, func(text string) {
				// A refresh-only button disappears with the last outdated copy.
				if !current.Updatable() || !b.Valid() || a.page.Peek() != pageSkills {
					a.toast(current.Name + ": " + text)
					return
				}
				result.Set("✓ " + text)
				a.c.Announce(current.Name + ": " + text)
				a.c.After(3*time.Second, func() { result.Set("") })
			})
		})
	})
}

func skillNotes(sk core.Skill) []string {
	var out []string
	if !sk.Valid() {
		out = append(out, "This skill can't be enabled: "+sk.Issue)
	}
	if sk.Modified {
		out = append(out, "Edited in the library since it was added; updating replaces the edits.")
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
	hasOtherProjects := func() bool {
		return slices.ContainsFunc(a.data.Get().places, func(p place) bool {
			_, ok := p.enablement(path)
			return !ok && !p.scope.IsGlobal()
		})
	}
	a.placementCard(rows.Get, placeLead, func() {
		ui.Row().Style(rowStyle, s.MinHeight(42)).Children(func() {
			// Skip the menu when Choose Folder… would be its only item.
			ui.Show(hasOtherProjects, func() {
				action(iconAdd, "Enable in Project…").Disabled(a.showsWork(path)).Menu(func(m *ui.Menu) { a.projectsMenu(m, path) })
			}, func() {
				action(iconAdd, "Enable in Project…").Disabled(a.showsWork(path)).OnClick(func() { a.chooseProject(path) })
			})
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
	for _, p := range d.places {
		if _, ok := p.enablement(path); ok || p.scope.IsGlobal() {
			continue
		}
		m.Item(core.Tilde(p.scope.Root)).OnClick(func() {
			a.enable(p.scope, sk, core.EnableOptions{Mode: core.Link})
		})
	}
	m.Separator()
	m.Item("Choose Folder…").OnClick(func() { a.chooseProject(path) })
}

// chooseProject asks for a folder and enables path in it.
func (a *app) chooseProject(path string) {
	sk, ok := a.data.Peek().skill(path)
	if !ok {
		return
	}
	a.chooseFolder("Choose a project folder", func(dir string) {
		sc, err := a.svc.ProjectScope(dir) // docs/enabling.md
		if err != nil {
			a.fail("Can't enable skills in "+core.Tilde(dir), err)
			return
		}
		a.enable(sc, sk, core.EnableOptions{})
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

// update checks the skill, then refreshes outdated copies. Each place is a
// separate change so confirming a discard only forces that one refresh.
func (a *app) update(sk core.Skill, done func(string)) {
	var state core.UpdateState
	refresh := func() {
		var places []core.Scope
		for _, u := range a.data.Peek().uses(sk.Path) {
			if u.Outdated() {
				places = append(places, u.place.scope)
			}
		}
		var next func([]core.Scope)
		next = func(rest []core.Scope) {
			if len(rest) == 0 {
				switch {
				case state == core.Available:
					done("Updated")
				case len(places) > 0:
					done("Refreshed")
				case state == core.UpToDate:
					done("Up to date")
				}
				return
			}
			o := a.refresh(rest[0], []string{sk.Path}, sk.Path, "Couldn't refresh the copies of "+sk.Name+" in "+placeName(rest[0]))
			o.then = func() { next(rest[1:]) }
			a.start(o, false)
		}
		next(places)
	}
	if !sk.Updatable() {
		refresh()
		return
	}
	a.start(op{key: sk.Path, fail: "Couldn't update " + sk.Name, discard: "Your changes to " + sk.Name + " in the library are replaced by the update.", run: func(force bool) outcome {
		var err error
		state, err = a.svc.UpdateSkill(a.ctx, sk, force)
		if state == core.RemovedUpstream {
			return outcome{warnings: []string{sk.Name + " was removed upstream; the library keeps its copy"}}
		}
		return outcome{err: err}
	}, then: refresh}, false)
}

const updatesKey = "updates:"

// updateAll installs from the checkouts it just checked. Local changes
// are skipped; updating a skill individually lets the user replace them.
func (a *app) updateAll() {
	d := a.data.Peek()
	status := a.skills.updateStatus
	status.Set("Checking for updates…")
	a.start(op{key: updatesKey, fail: "Some updates were skipped", run: func(bool) outcome {
		found, err := a.svc.CheckUpdates(a.ctx, d.lib, func(done, total int) {
			a.c.Post(func() { status.Set(fmt.Sprintf("Checking %d of %d…", done, total)) })
		})
		if err != nil {
			a.c.Post(func() { status.Set("Update failed") })
			return outcome{err: err}
		}
		defer func() { _ = found.Close() }()
		var updated, skipped []string
		var available bool
		for _, c := range found.Checks {
			switch c.State {
			case core.Available:
				available = true
			case core.CheckFailed:
				skipped = append(skipped, c.Skill.Path+": "+c.Err.Error())
			case core.RemovedUpstream:
				skipped = append(skipped, c.Skill.Path+" was removed upstream; the library keeps its copy")
			}
		}
		if available {
			a.c.Post(func() { status.Set("Updating skills…") })
			for _, r := range a.svc.ApplyUpdates(found, nil, false) {
				switch {
				case errors.Is(r.Err, core.ErrModified):
					skipped = append(skipped, r.Skill+" has local changes in the library")
				case r.Err != nil:
					skipped = append(skipped, r.Skill+": "+r.Err.Error())
				default:
					updated = append(updated, r.Skill)
				}
			}
		}
		if len(updated) > 0 {
			for _, p := range d.places {
				if _, err := a.svc.RefreshCopies(p.scope, updated, false); err != nil {
					skipped = append(skipped, placeName(p.scope)+": "+err.Error())
				}
			}
		}
		summary := plural(len(updated), "skill", "skills") + " updated"
		if len(updated) == 0 && len(skipped) == 0 {
			summary = "All up to date"
		}
		a.c.Post(func() {
			status.Set(summary)
			a.c.Announce(summary)
		})
		if len(skipped) > 0 {
			// Don't wrap ErrModified: retrying would force the whole batch.
			return outcome{err: errors.New(strings.Join(skipped, "\n"))}
		}
		return outcome{}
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
		}}, false)
	})
}
