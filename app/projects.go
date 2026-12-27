package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/legibet/myskills/internal/core"
)

// projectsPage is the state of the Projects page.
type projectsPage struct {
	root   *ui.Signal[string] // the place chosen; "" is Global
	width  *ui.Signal[float32]
	adding *ui.Signal[*addSkills] // the Add Skills dialog, nil while it is closed

	list *ui.ListElement[placeRow, string]
}

func newProjectsPage() projectsPage {
	return projectsPage{root: ui.NewSignal(""), width: ui.NewSignal[float32](listWidth), adding: ui.NewSignal[*addSkills](nil)}
}

// placeRow is what the list shows of a place.
type placeRow struct {
	root, name, detail string
	attention          int
}

func (a *app) placeRows() []placeRow {
	var rows []placeRow
	for _, p := range a.data.Get().places {
		where := "Every project"
		if !p.scope.IsGlobal() {
			where = core.Tilde(p.scope.Root)
		}
		rows = append(rows, placeRow{
			root: p.scope.Root, name: placeName(p.scope),
			detail:    plural(len(p.status.Enablements), "skill", "skills") + " · " + where,
			attention: p.attention(),
		})
	}
	return rows
}

func (a *app) projectsView() {
	p := &a.projects
	rows := derive(a.placeRows)
	// A project left with nothing enabled leaves the list.
	ui.WatchFunc(rows.Get, func(rows, _ []placeRow) {
		if !slices.ContainsFunc(rows, func(r placeRow) bool { return r.root == p.root.Peek() }) {
			p.root.Set("")
		}
	}, nil)
	columns(p.width, func() {
		bar().Children(func() {
			paneTitle("Projects", func() string {
				if a.loadState.Get() == loadReady {
					return plural(len(a.data.Get().places)-1, "project", "projects")
				}
				return ""
			})
		})
		p.list = ui.List(rows, func(r placeRow) string { return r.root }, func(p placeRow, r ui.ListRow) {
			listRow(r, func() {
				ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
					ui.Text(p.name).Style(strong, oneLine, s.Grow(1), s.Shrink(1))
					if n := p.attention; n > 0 {
						tag(strconv.Itoa(n), s.Palette.Warning).Tooltip(plural(n, "skill needs", "skills need") + " attention")
					}
				})
				rowDetail(p.detail).TruncateMiddle()
			})
		}).Select(p.root).RowLabel(func(r placeRow) string { return r.name })
		pageList(p.list, "Places")
	}, func() {
		ui.DynamicOn(a.loadState.Get, func(st loadState) {
			switch st {
			case loadLoading:
				bar()
				waiting("Loading…")
			case loadFailed:
				bar()
				a.loadErrorView()
			case loadReady:
				ui.DynamicOn(p.root.Get, func(root string) { a.placeDetail(core.Scope{Root: root}) })
			}
		})
	})
	ui.DialogFor(p.adding, a.addSkillsView)
}

// placeDetail is the place chosen: its skills, its broken links and the
// entries myskills doesn't manage.
func (a *app) placeDetail(sc core.Scope) {
	place := derive(func() place { return a.data.Get().place(sc) })
	readable := func() bool { return place.Get().err == nil }
	key := "place:" + sc.Root
	busy := a.showsWork(key)
	detailBar(func() {
		ui.Show(busy, func() { toolSpinner("Working") })
		if !sc.IsGlobal() {
			toolButton(iconReveal, revealLabel).OnClick(func() { a.desk.reveal(sc.Root) })
		}
		ui.Show(func() bool { return refreshable(place.Get()) }, func() {
			toolButton(iconRefresh, "Refresh Copies").Disabled(busy).OnClick(func() {
				a.start(a.refresh(sc, nil, key, "Couldn't refresh the copies in "+placeName(sc)), false)
			})
		})
		ui.Show(readable, func() {
			primary("Add Skills…").Style(s.Margin(0, 0, 0, 6)).Disabled(busy).OnClick(func() { a.projects.adding.Set(newAddSkills(sc)) })
		})
	})
	detailPane(func() {
		if sc.IsGlobal() {
			detailHeader("Global", "Skills every project gets, from the agents' global skill directories.", nil)
		} else {
			detailHeader(placeName(sc), "", func() { pathText(core.Tilde(sc.Root)).Selectable() })
		}
		ui.Show(readable, func() { a.placeSkills(place) }, func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				ui.Dynamic(func() {
					if err := place.Get().err; err != nil {
						note("Couldn't read this place: " + err.Error())
					}
				})
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					button("Retry").Disabled(func() bool { return a.reloading.Get() || busy() }).OnClick(func() { a.reload() })
					if !sc.IsGlobal() {
						button("Forget Project").Disabled(busy).OnClick(func() { a.confirmForgetProject(sc) })
					}
					ui.Show(a.reloading.Get, func() { spinner("Reloading") })
				})
			})
		})
	})
}

// confirmForgetProject asks before removing a project from lock.json.
func (a *app) confirmForgetProject(sc core.Scope) {
	a.ask(
		"Forget "+placeName(sc)+"?",
		"MySkills will stop tracking this project. Files in "+core.Tilde(sc.Root)+" won't be touched.",
		"Forget",
		func() {
			a.start(op{
				key:  "place:" + sc.Root,
				fail: "Couldn't forget " + placeName(sc),
				run: func(bool) outcome {
					return outcome{err: a.svc.ForgetProject(sc)}
				},
			}, false)
		},
	)
}

// placeSkills lists what a place that could be read has.
func (a *app) placeSkills(place *ui.Memo[place]) {
	rows := derive(func() []placement {
		p := place.Get()
		var rows []placement
		for _, e := range p.status.Enablements {
			if sk, ok := a.data.Get().skill(e.Skill); ok {
				rows = append(rows, placement{skill: sk, scope: p.scope, dirs: p.dirs, how: e})
			}
		}
		return rows
	})
	broken := derive(func() []core.Placement { return place.Get().status.Broken })
	others := derive(func() []core.Placement { return place.Get().status.Others })
	entry := func(p core.Placement) string { return p.Path }

	ui.Show(func() bool { return len(rows.Get())+len(broken.Get())+len(others.Get()) == 0 }, func() {
		emptyState("No skills here yet", "Add skills from your library to use them here.", nil)
	})
	ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
		section("Skills", func() { a.placementCard(rows.Get, a.skillLead, nil) })
	})
	ui.Show(func() bool { return len(broken.Get()) > 0 }, func() {
		section("Broken links", func() {
			card(func() {
				ui.For(broken, entry, func(p core.Placement) { a.brokenLink(place.Peek().scope, p) })
			})
		})
	})
	ui.Show(func() bool { return len(others.Get()) > 0 }, func() {
		section("Not managed by MySkills", func() {
			card(func() {
				ui.For(others, entry, func(p core.Placement) {
					ui.Row().Style(rowStyle).Children(func() { rowText(p.Name, core.Tilde(p.Path), nil) })
				})
			})
		})
	})
}

// skillLead is a placement's lead on Projects: the skill, whose name opens
// it on Skills.
func (a *app) skillLead(row *ui.Store[placement]) {
	type lead struct {
		skill core.Skill
		dir   string
	}
	shown := derive(func() lead {
		sk := row.Get().skill
		return lead{sk, a.data.Get().skillDir(sk)}
	})
	ui.Dynamic(func() {
		sk, dir := shown.Get().skill, shown.Get().dir
		ui.Column().Style(grow, s.Gap(2)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
				ui.ButtonBase().Label(sk.Name).Tooltip("Show in Skills").Style(s.MinWidth(0), s.Hover(s.TextColor(s.Palette.Accent))).
					OnClick(func() { a.show(sk.Path) }).
					Children(func() { ui.RichText(func() { nameAndDir(sk.Name, dir) }).Style(oneLine) })
				stateTags(row)
			})
			if sk.Description != "" {
				ui.Text(sk.Description).Style(small, oneLine)
			}
		})
	})
}

// brokenLink is a link into the library whose skill is gone.
func (a *app) brokenLink(sc core.Scope, p core.Placement) {
	ui.Row().Style(rowStyle).Children(func() {
		glyph(iconWarning, 16).Style(s.TextColor(s.Palette.Danger)).Tooltip("Links to " + p.Skill + ", which the library no longer has")
		rowText(p.Name, core.Tilde(p.Path), nil)
		button("Remove").Style(smallPush).Disabled(a.showsWork("broken:" + p.Path)).OnClick(func() { a.removeBroken(sc, p) })
	})
}

// removeBroken removes a broken link, named by its missing library path,
// never by its entry name, which may belong to another library skill.
func (a *app) removeBroken(sc core.Scope, p core.Placement) {
	a.start(op{key: "broken:" + p.Path, fail: "Couldn't remove the broken link " + p.Name, run: func(force bool) outcome {
		return resultOutcome(a.svc.Disable(sc, p.Skill, core.DisableOptions{Agents: p.Agents, Force: force}))
	}}, false)
}

// refreshable reports whether a place has outdated copies Refresh Copies
// replaces without asking.
func refreshable(p place) bool {
	return slices.ContainsFunc(p.status.Enablements, func(e core.Enablement) bool {
		return slices.ContainsFunc(e.Placements, func(pl core.Placement) bool { return pl.Outdated && !pl.Modified })
	})
}

// addSkills is the Add Skills dialog of a place.
type addSkills struct {
	scope core.Scope
	query *ui.Signal[string]
	picks *ui.Set[string] // library paths checked
	mode  *ui.Signal[int] // of addModes
}

// addModes are the modes the dialog offers, in the order it shows them.
var addModes = []core.Mode{core.Link, core.Copy}

func newAddSkills(sc core.Scope) *addSkills {
	return &addSkills{scope: sc, query: ui.NewSignal(""), picks: ui.NewSet[string](), mode: ui.NewSignal(0)}
}

// addSkillsView is the Add Skills dialog: a searchable checklist of the
// valid library skills the place doesn't have, and the mode to enable them
// in. It closes when the place goes.
func (a *app) addSkillsView(d *addSkills, panel ui.Element) {
	closeDialog := func() { a.projects.adding.Set(nil) }
	ui.Watch(func() bool { return a.data.Get().place(d.scope).scope == d.scope }, func(known, _ bool) {
		if !known {
			closeDialog()
		}
	})
	title := "Add Skills to " + placeName(d.scope)
	panel.Label(title).Style(s.Width(500), s.MaxHeight(s.Fill), s.Gap(14))
	ui.Text(title).Style(headingSize, s.FontWeight(s.Bold))
	searchField(d.query, "Search").Focus()

	missing := derive(func() []core.Skill {
		data := a.data.Get()
		p := data.place(d.scope)
		return slices.DeleteFunc(slices.Clone(data.lib), func(sk core.Skill) bool {
			_, on := p.enablement(sk.Path)
			return on || !sk.Valid()
		})
	})
	// A skill picked may have been enabled or removed elsewhere since.
	picked := derive(func() []core.Skill {
		return slices.DeleteFunc(slices.Clone(missing.Get()), func(sk core.Skill) bool { return !d.picks.Has(sk.Path) })
	})
	rows := derive(func() []core.Skill {
		return slices.DeleteFunc(slices.Clone(missing.Get()), func(sk core.Skill) bool {
			return !matches(d.query.Get(), sk.Path, sk.Name, sk.Description)
		})
	})
	// The list gives way in a small window, so that the buttons stay in it.
	ui.Column().Style(cardStyle, s.Height(320), s.Shrink(1), s.MinHeight(0)).Children(func() {
		ui.Show(func() bool { return len(rows.Get()) > 0 }, func() {
			ui.ScrollView().Style(grow, s.Padding(6)).Children(func() {
				ui.For(rows, func(sk core.Skill) string { return sk.Path }, func(sk core.Skill) {
					on := ui.NewSignal(d.picks.PeekHas(sk.Path))
					dir := ui.Untrack(a.data.Get).skillDir(sk)
					choice(on, sk.Name, sk.Description, func() {
						if dir != "" {
							pathText(dir).Style(muted)
						}
					}).OnChange(func() { d.picks.Set(sk.Path, on.Peek()) })
				})
			})
		}, func() {
			ui.Column().Style(grow, center).Children(func() {
				ui.Text(func() string {
					if len(missing.Get()) == 0 {
						return "Every skill of your library is here"
					}
					return "No skills match"
				}).Style(small)
			})
		})
	})
	ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Segmented(d.mode, "Link", "Copy").Label("Mode").Style(s.BorderWidth(0))
		ui.Text(func() string { return modeHint(d.scope, addModes[d.mode.Get()]) }).Style(small, grow)
	})
	ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
		button("Cancel").OnClick(closeDialog)
		primary(func() string {
			if n := len(picked.Get()); n > 0 {
				return fmt.Sprintf("Enable %d", n)
			}
			return "Enable"
		}).Disabled(func() bool { return len(picked.Get()) == 0 }).OnClick(func() {
			closeDialog()
			a.enableMany(d.scope, picked.Peek(), addModes[d.mode.Peek()])
		})
	})
}

func modeHint(sc core.Scope, mode core.Mode) string {
	switch {
	case sc.IsGlobal() && mode == core.Copy:
		return "Copied from the library; Refresh brings in its later changes."
	case sc.IsGlobal():
		return "Linked to the library."
	case mode == core.Copy:
		return "Copied into the project, to commit with it."
	}
	return "Linked to the library, and kept out of git."
}

// enableMany enables skills in a place, and says which failed.
func (a *app) enableMany(sc core.Scope, skills []core.Skill, mode core.Mode) {
	a.start(op{key: "place:" + sc.Root, fail: "Some skills weren't enabled in " + placeName(sc), run: func(bool) outcome {
		var out outcome
		var errs []error
		for _, sk := range skills {
			res, err := a.svc.Enable(sc, sk, core.EnableOptions{Mode: mode})
			out.warnings = append(out.warnings, warnings(res)...)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", sk.Name, err))
			}
		}
		out.err = errors.Join(errs...)
		return out
	}}, false)
}
