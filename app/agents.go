package main

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/legibet/myskills/internal/agent"
	"github.com/legibet/myskills/internal/core"
)

// agentsPage is the state of the Agents page.
type agentsPage struct {
	adding *ui.Signal[*addAgent] // the Add Agent dialog, nil while it is closed
}

func newAgentsPage() agentsPage { return agentsPage{adding: ui.NewSignal[*addAgent](nil)} }

// agentsKey is the op.key of every change to the agents.
const agentsKey = "agents:"

func (a *app) agentsView() {
	ready := func() bool { return a.loadState.Get() == loadReady }
	bar(clearOfControls()).Children(func() {
		paneTitle("Agents", func() string {
			if a.loadState.Get() != loadReady {
				return ""
			}
			d := a.data.Get()
			return plural(len(d.agents), "agent", "agents") + " · " + plural(len(d.defaults), "default", "defaults")
		})
		ui.Show(a.showsWork(agentsKey), func() { toolSpinner("Working") })
		button("Add Agent…").Disabled(func() bool { return !ready() }).OnClick(func() { a.agents.adding.Set(newAddAgent()) })
	})
	ui.DynamicOn(a.loadState.Get, func(st loadState) {
		switch st {
		case loadLoading:
			waiting("Loading…")
		case loadFailed:
			a.loadErrorView()
		case loadReady:
			ui.ScrollView().Style(grow).Children(func() {
				ui.Column().Style(s.Padding(6, 24, 40, 18), s.Gap(12), s.MaxWidth(780), s.Width(s.Fill)).Children(func() {
					ui.Text("Skills are placed in these agents' directories. Enabling a skill uses the defaults.").Style(small)
					agents := derive(func() []agent.Agent { return a.data.Get().agents })
					card(func() { ui.For(agents, func(ag agent.Agent) string { return ag.ID }, a.agentRow) })
				})
			})
		}
	})
	ui.DialogFor(a.agents.adding, a.addAgentView)
}

// agentRow is an agent: its directories, whether it is a default, and
// removing it when it is custom.
func (a *app) agentRow(ag agent.Agent) {
	busy := a.showsWork(agentsKey)
	isDefault := func() bool { return slices.Contains(a.data.Get().defaults, ag.ID) }
	last := func() bool { return isDefault() && len(a.data.Get().defaults) == 1 }
	ui.Row().Style(rowStyle, s.Padding(12, 14), s.Gap(16)).Children(func() {
		ui.Column().Style(grow, s.Gap(6)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Baseline)).Children(func() {
				ui.Text(ag.Name).Style(strong, oneLine)
				if ag.Name != ag.ID {
					ui.Text(ag.ID).Style(small, oneLine)
				}
			})
			global := ""
			if dir, ok := ag.GlobalDir(); ok {
				global = core.Tilde(dir)
			}
			ui.Box().Style(s.Columns(s.Tracks(s.FitContent(), s.Fr(1))), s.GapX(12), s.GapY(3), s.Align(s.Center)).Children(func() {
				for _, dir := range [][2]string{{"Project", ag.Project}, {"Global", global}} {
					ui.Text(dir[0]).Style(small)
					if dir[1] == "" {
						ui.Text("None").Style(smallSize, s.TextColor(faint))
					} else {
						pathText(dir[1]).Style(smallSize, s.Font("monospace")).Selectable()
					}
				}
			})
		})
		if _, builtin := agent.Find(agent.Builtins, ag.ID); !builtin {
			toolButton(iconTrash, "Remove "+ag.Name+"…").Disabled(busy).OnClick(func() { a.confirmRemoveAgent(ag) })
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text("Default").Style(small)
			on := a.toggle(agentsKey, isDefault)
			ui.Switch(on, "").Label("Default for " + ag.Name).
				Disabled(func() bool { return last() || busy() }).
				Tooltip(func() string {
					if last() {
						return "Enabling a skill needs at least one agent"
					}
					return ""
				}).
				OnChange(func() { a.setDefault(ag.ID, on.Peek()) })
		})
	})
}

// setDefault makes an agent a default, or not, keeping the agent order.
func (a *app) setDefault(id string, on bool) {
	d := a.data.Peek()
	var ids []string
	for _, ag := range d.agents {
		if ag.ID == id && on || ag.ID != id && slices.Contains(d.defaults, ag.ID) {
			ids = append(ids, ag.ID)
		}
	}
	a.start(op{key: agentsKey, fail: "Couldn't change the default agents", run: func(bool) outcome {
		return outcome{err: a.svc.SetDefaultAgents(ids)}
	}}, false)
}

// confirmRemoveAgent asks before removing a custom agent (docs/enabling.md).
func (a *app) confirmRemoveAgent(ag agent.Agent) {
	a.ask("Remove "+ag.Name+"?", "Its links are removed globally and in every known project; its copies stay as unmanaged files.", "Remove", func() {
		a.start(op{key: agentsKey, fail: "Couldn't remove " + ag.Name, run: func(bool) outcome {
			_, err := a.svc.RemoveAgent(ag.ID)
			return outcome{err: err}
		}}, false)
	})
}

// addAgent is the Add Agent dialog.
type addAgent struct {
	id, name, project, global *ui.Signal[string]
	saving                    *ui.Signal[bool]
	refused                   *ui.Signal[string] // why core refused the agent
}

func newAddAgent() *addAgent {
	text := func() *ui.Signal[string] { return ui.NewSignal("") }
	return &addAgent{id: text(), name: text(), project: text(), global: text(), saving: ui.NewSignal(false), refused: text()}
}

// ready reports whether the agent can be added.
func (d *addAgent) ready() bool { return !d.saving.Get() && strings.TrimSpace(d.id.Get()) != "" }

// addAgentView is the Add Agent dialog. Core validates the agent; what it
// refuses shows in the dialog, which stays open.
func (a *app) addAgentView(d *addAgent, panel ui.Element) {
	panel.Label("Add Agent").Style(s.Width(460), s.Gap(16))
	ui.Column().Style(s.Gap(4)).Children(func() {
		ui.Text("Add Agent").Style(headingSize, s.FontWeight(s.Bold))
		ui.Text("An agent MySkills doesn't know: where it reads skills in a project, globally, or both.").Style(small, s.LineHeight(1.35))
	})
	ui.Form(func() {
		field := func(label string, value *ui.Signal[string], placeholder string) (*ui.FieldElement, *ui.TextInputElement) {
			var input *ui.TextInputElement
			f := ui.Field(label, func() {
				input = ui.TextInput(value).Placeholder(placeholder).OnSubmit(func() { a.addAgent(d) })
				input.Style(s.BorderWidth(0))
			})
			return f, input
		}
		id, input := field("ID", d.id, "grok")
		id.Description("Lowercase letters, digits and hyphens.")
		input.Focus()
		field("Name", d.name, "Grok")
		project, _ := field("Project directory", d.project, ".grok/skills")
		project.Description("Relative to a project's root.")
		field("Global directory", d.global, "~/.grok/skills")
	})
	ui.Show(func() bool { return d.refused.Get() != "" }, func() {
		ui.Text(d.refused).Style(smallSize, s.TextColor(s.Palette.Danger)).Role(ui.RoleAlert).Selectable()
	})
	ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Align(s.Center)).Children(func() {
		ui.Show(d.saving, func() { spinner("Adding") })
		button("Cancel").OnClick(func() { a.agents.adding.Set(nil) })
		primary("Add").Disabled(func() bool { return !d.ready() }).OnClick(func() { a.addAgent(d) })
	})
}

func (a *app) addAgent(d *addAgent) {
	if !d.ready() {
		return
	}
	ag := agent.Agent{
		ID:      strings.TrimSpace(d.id.Peek()),
		Name:    strings.TrimSpace(d.name.Peek()),
		Project: strings.TrimSpace(d.project.Peek()),
		Global:  strings.TrimSpace(d.global.Peek()),
	}
	d.saving.Set(true)
	d.refused.Set("")
	a.work.Go(func() {
		err := a.svc.AddAgent(ag)
		a.c.Post(func() {
			d.saving.Set(false)
			if err != nil {
				d.refused.Set(err.Error())
				return
			}
			if a.agents.adding.Peek() == d {
				a.agents.adding.Set(nil)
			}
			a.reload()
		})
	})
}
