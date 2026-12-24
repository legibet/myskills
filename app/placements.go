package main

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/legibet/myskills/internal/core"
)

// placement is a skill in a place: a row of the skill's places on Skills,
// and of the place's skills on Projects.
type placement struct {
	skill core.Skill
	scope core.Scope
	dirs  []core.AgentDir
	how   core.Enablement // zero while the skill isn't enabled there
}

func (p placement) enabled() bool { return p.how.Skill != "" }

// placementCard is a card of placements. lead makes what a row is about:
// the place on Skills, the skill on Projects; more, if not nil, makes the
// rows after them. A row stays while its placement changes, so that its
// agents popover stays open as the user checks agents.
func (a *app) placementCard(rows func() []placement, lead func(*ui.Store[placement]), more func()) {
	card(func() {
		ui.ForStore(rows, func(p placement) string { return p.scope.Root + "\x00" + p.skill.Path }, func(row *ui.Store[placement]) {
			// The controls move under the lead when the pane is narrow.
			ui.Row().Style(rowStyle, s.Wrap(true), s.Justify(s.End), s.GapY(4)).Children(func() {
				ui.Row().Style(s.Gap(12), s.Align(s.Center), s.Grow(1), s.Basis(160), s.MinWidth(0)).Children(func() { lead(row) })
				ui.Show(row.Select(func(p *placement) bool { return p.enabled() }), func() {
					ui.Row().Style(s.Gap(4), s.Align(s.Center), s.MinWidth(0)).Children(func() { a.placementControls(row) })
				}, func() {
					button("Enable").Style(smallPush).Disabled(a.showsWork(row.Peek().skill.Path)).OnClick(func() {
						p := row.Peek()
						a.enable(p.scope, p.skill, core.EnableOptions{Mode: core.Link})
					})
				})
			})
		})
		if more != nil {
			more()
		}
	})
}

// stateTags say what is off with the copies of a placement, after the title
// of its lead.
func stateTags(row *ui.Store[placement]) {
	ui.Show(row.Select(func(p *placement) bool { return p.how.Outdated() }), func() {
		tag("Outdated", s.Palette.Warning).Tooltip("The library changed since these files were copied")
	})
	ui.Show(row.Select(func(p *placement) bool { return p.how.Modified() }), func() {
		tag("Modified", s.Palette.Warning).Tooltip("The copied files were edited in place")
	})
}

// placementControls change how a skill is enabled in a place: refreshing
// its copies, the mode, the agents, and disabling.
func (a *app) placementControls(row *ui.Store[placement]) {
	key := row.Peek().skill.Path
	busy := a.showsWork(key)
	ui.Show(row.Select(func(p *placement) bool { return p.how.Outdated() }), func() {
		button("Refresh").Style(smallPush, s.Margin(0, 4)).Disabled(busy).OnClick(func() {
			p := row.Peek()
			a.start(a.refresh(p.scope, []string{key}, key, "Couldn't refresh the copies of "+p.skill.Name), false)
		})
	})
	a.modeMenu(row, busy)
	a.agentsPopover(row, busy)
	ui.Show(busy, func() { toolSpinner("Working") }, func() {
		toolButton(iconDisable, "Disable in "+placeName(row.Peek().scope)).OnClick(func() { a.disable(row.Peek(), nil) })
	})
}

// showsWork reports whether the controls of key show the work on it.
func (a *app) showsWork(key string) func() bool {
	return func() bool { return a.working.Has(key) }
}

// placeLead is a placement's lead on Skills: the place.
func placeLead(row *ui.Store[placement]) {
	sc := row.Peek().scope
	icon, detail := iconFolder, core.Tilde(sc.Root)
	if sc.IsGlobal() {
		icon, detail = iconGlobal, "Every project"
	}
	glyph(icon, 16).Style(muted)
	rowText(placeName(sc), detail, func() { stateTags(row) })
}

// modeMenu shows the mode of a placement, and switches it.
func (a *app) modeMenu(row *ui.Store[placement], busy func() bool) {
	labels := map[core.Mode]string{core.Link: "Link", core.Copy: "Copy", core.Mixed: "Mixed"}
	mode := row.Select(func(p *placement) core.Mode { return p.how.Mode })
	popUp("Mode", func() string { return labels[mode.Get()] }).Style(s.NoShrink(true)).Disabled(busy).Menu(func(m *ui.Menu) {
		for _, to := range []core.Mode{core.Link, core.Copy} {
			on := row.Peek().how.Mode == to
			m.Item(labels[to]).Checked(on).OnClick(func() {
				if !on {
					a.convert(row.Peek(), to)
				}
			})
		}
	})
}

// agentsPopover shows the agents a skill is placed for, and opens a check
// box per agent skill directory: agents sharing a directory share its
// placement, so they are one item.
func (a *app) agentsPopover(row *ui.Store[placement], busy func() bool) {
	open := ui.NewSignal(false)
	agents := func() []string { return row.Get().how.Agents() }
	anchor := popUp("Agents", func() string { return a.agentsSummary(agents()) }).
		Tooltip(func() string { return a.data.Get().agentNames(agents()) }).
		Style(s.MaxWidth(200), s.MinWidth(0)).Disabled(busy).OnClick(func() { open.Set(!open.Peek()) })
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Label("Agents").Style(s.Padding(6), s.Gap(0), s.MinWidth(240), s.MaxWidth(420), s.Overflow(s.Scroll))
		dirs := row.SelectFunc(func(p *placement) []core.AgentDir { return p.dirs }, func(x, y []core.AgentDir) bool { return reflect.DeepEqual(x, y) })
		ui.For(dirs, func(d core.AgentDir) string { return d.Path }, func(d core.AgentDir) {
			on := a.toggle(row.Peek().skill.Path, func() bool {
				return slices.ContainsFunc(agents(), func(id string) bool { return slices.Contains(d.Agents, id) })
			})
			names := ui.Untrack(a.data.Get).agentNames(d.Agents)
			choice(on, names, core.Tilde(d.Path), nil).Disabled(busy).OnChange(func() {
				if p := row.Peek(); on.Peek() {
					a.enable(p.scope, p.skill, core.EnableOptions{Agents: d.Agents})
				} else {
					a.disable(p, d.Agents)
				}
			})
		})
	}, ui.Placement{Align: s.End})
}

// choice is a check box as a row: its label over a detail, both of which
// check it. aside, if not nil, makes what follows the label.
func choice(on *ui.Signal[bool], label, detail string, aside func()) ui.Element {
	return ui.Checkbox(on, "").Label(label).Style(s.Gap(10), s.Padding(6, 8), s.Radius(6), s.MinWidth(0), s.Hover(s.Background(s.Palette.Surface))).Children(func() {
		ui.Column().Style(grow, s.Gap(1)).Children(func() {
			ui.Row().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
				ui.Text(label).Style(oneLine)
				if aside != nil {
					aside()
				}
			})
			if detail != "" {
				ui.Text(detail).Style(caption, oneLine).TooltipTruncated()
			}
		})
	})
}

// agentsSummary names agents briefly: the first, and how many more.
func (a *app) agentsSummary(ids []string) string {
	switch len(ids) {
	case 0:
		return "No agents"
	case 1, 2:
		return a.data.Get().agentNames(ids)
	}
	return fmt.Sprintf("%s +%d", a.data.Get().agentName(ids[0]), len(ids)-1)
}

// enable enables a skill in a place: as a link for the default agents when
// it is new, else for the agents and in the mode opts says.
func (a *app) enable(sc core.Scope, sk core.Skill, opts core.EnableOptions) {
	a.start(op{key: sk.Path, fail: "Couldn't enable " + sk.Name + " in " + placeName(sc), run: func(force bool) outcome {
		opts.Force = force
		return resultOutcome(a.svc.Enable(sc, sk, opts))
	}}, false)
}

// disable removes a skill from a place, for the agents given (all when nil),
// after asking when that deletes copies. It is limited to the agents the
// question was about: other placements may have come since.
func (a *app) disable(p placement, agents []string) {
	if agents == nil {
		agents = p.how.Agents()
	}
	copies := copiesOf(p.how, agents)
	where := p.skill.Name + " in " + placeName(p.scope)
	a.confirmCopies(copies, "Disable "+where+"?", "Disable", func(force bool) {
		a.start(op{key: p.skill.Path, fail: "Couldn't disable " + where, run: func(f bool) outcome {
			return resultOutcome(a.svc.Disable(p.scope, p.skill.Path, core.DisableOptions{Agents: agents, Force: f}))
		}}, force)
	})
}

// convert switches a placement to links or to copies, for the agents it is
// for. Switching to links deletes the copies, after asking.
func (a *app) convert(p placement, mode core.Mode) {
	var copies []core.Placement
	if mode == core.Link {
		copies = copiesOf(p.how, nil)
	}
	a.confirmCopies(copies, "Replace the copies of "+p.skill.Name+" with links?", "Replace", func(force bool) {
		a.start(op{key: p.skill.Path, fail: "Couldn't switch " + p.skill.Name + " in " + placeName(p.scope), run: func(f bool) outcome {
			return resultOutcome(a.svc.Enable(p.scope, p.skill, core.EnableOptions{Mode: mode, Agents: p.how.Agents(), Force: f}))
		}}, force)
	})
}

// copiesOf returns the copies of an enablement for the agents given (all
// when nil).
func copiesOf(e core.Enablement, agents []string) []core.Placement {
	var out []core.Placement
	for _, p := range e.Placements {
		if p.Kind == core.KindCopy && (agents == nil || slices.ContainsFunc(p.Agents, func(id string) bool { return slices.Contains(agents, id) })) {
			out = append(out, p)
		}
	}
	return out
}

// confirmCopies runs fn at once when no copies would be deleted, else after
// asking, naming them; deleting modified copies is forced once confirmed.
func (a *app) confirmCopies(copies []core.Placement, title, action string, fn func(force bool)) {
	if len(copies) == 0 {
		fn(false)
		return
	}
	var lines []string
	modified := false
	for _, p := range copies {
		line := core.Tilde(p.Path)
		if p.Modified {
			line += " (local changes will be lost)"
			modified = true
		}
		lines = append(lines, line)
	}
	a.ask(title, "This deletes the copied files:\n"+strings.Join(lines, "\n"), action, func() { fn(modified) })
}

// refresh is the change copying the library's content again into the
// outdated copies of the skills at paths in a place (every skill when nil).
// Modified copies are refreshed only after asking.
func (a *app) refresh(sc core.Scope, paths []string, key, fail string) op {
	var lost []string
	for _, e := range a.data.Peek().place(sc).status.Enablements {
		if paths != nil && !slices.Contains(paths, e.Skill) {
			continue
		}
		for _, pl := range e.Placements {
			if pl.Outdated && pl.Modified {
				lost = append(lost, core.Tilde(pl.Path))
			}
		}
	}
	discard := ""
	if len(lost) > 0 {
		discard = "These copies have local changes that will be lost:\n" + strings.Join(lost, "\n")
	}
	return op{key: key, fail: fail, discard: discard, run: func(force bool) outcome {
		results, err := a.svc.RefreshCopies(sc, paths, force)
		out := outcome{err: err}
		for _, r := range results {
			out.warnings = append(out.warnings, warnings(r)...)
		}
		return out
	}}
}

// resultOutcome is the outcome of enabling or disabling.
func resultOutcome(res core.Result, err error) outcome {
	return outcome{err: err, warnings: warnings(res)}
}

// warnings returns what a result warns about.
func warnings(res core.Result) []string {
	out := slices.Clone(res.Warnings)
	for _, ch := range res.Changes {
		if ch.Warning != "" {
			out = append(out, core.Tilde(ch.Path)+": "+ch.Warning)
		}
	}
	return out
}
