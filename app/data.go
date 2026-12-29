package main

import (
	"cmp"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/legibet/myskills/internal/agent"
	"github.com/legibet/myskills/internal/core"
	"github.com/legibet/myskills/internal/skill"
)

// data is one read of everything the pages show. It never changes once
// read: the next read replaces it. Before the first read it is zero.
type data struct {
	lib      []core.Skill
	dup      map[string]bool // names several skills share
	places   []place         // global first, then the projects by name
	agents   []agent.Agent
	defaults []string // default agent ids
}

// place is where skills are enabled: global or a known project.
type place struct {
	scope  core.Scope
	status core.Status
	dirs   []core.AgentDir
	err    error // why the place couldn't be read
}

// doc is a skill's SKILL.md: its frontmatter and its body.
type doc struct {
	meta skill.Metadata
	body string
}

// read reads everything the pages show.
func read(svc *core.Service) (*data, error) {
	snap, err := svc.Snapshot()
	if err != nil {
		return nil, err
	}
	d := &data{
		lib:      snap.Library,
		dup:      core.DuplicateNames(snap.Library),
		places:   make([]place, len(snap.Scopes)),
		agents:   snap.Agents,
		defaults: snap.Defaults,
	}
	for i, sc := range snap.Scopes {
		d.places[i] = place{
			scope:  sc.Scope,
			status: sc.Status,
			dirs:   sc.Dirs,
			err:    sc.Err,
		}
	}
	if len(d.places) > 1 {
		slices.SortStableFunc(d.places[1:], func(x, y place) int {
			return cmp.Or(strings.Compare(placeName(x.scope), placeName(y.scope)), strings.Compare(x.scope.Root, y.scope.Root))
		})
	}
	return d, nil
}

// loaded reports whether the data was read: every read has Global.
func (d *data) loaded() bool { return len(d.places) > 0 }

// skill returns the library skill at path.
func (d *data) skill(path string) (core.Skill, bool) {
	i := slices.IndexFunc(d.lib, func(sk core.Skill) bool { return sk.Path == path })
	if i < 0 {
		return core.Skill{}, false
	}
	return d.lib[i], true
}

// place returns the place of a scope, a zero one when it isn't known.
func (d *data) place(sc core.Scope) place {
	i := slices.IndexFunc(d.places, func(p place) bool { return p.scope == sc })
	if i < 0 {
		return place{}
	}
	return d.places[i]
}

// enablement returns the enablement of a library skill in a place.
func (p place) enablement(path string) (core.Enablement, bool) {
	i := slices.IndexFunc(p.status.Enablements, func(e core.Enablement) bool { return e.Skill == path })
	if i < 0 {
		return core.Enablement{}, false
	}
	return p.status.Enablements[i], true
}

// attention counts what needs attention in a place: outdated and modified
// copies, and broken links.
func (p place) attention() int {
	n := len(p.status.Broken)
	for _, e := range p.status.Enablements {
		if e.Outdated() || e.Modified() {
			n++
		}
	}
	return n
}

// use is where and how a library skill is enabled.
type use struct {
	place place
	core.Enablement
}

// uses returns the places where a library skill is enabled.
func (d *data) uses(path string) []use {
	var out []use
	for _, p := range d.places {
		if e, ok := p.enablement(path); ok {
			out = append(out, use{p, e})
		}
	}
	return out
}

// outdated reports whether a library skill has an outdated copy in a place.
func (d *data) outdated(path string) bool {
	return slices.ContainsFunc(d.uses(path), func(u use) bool { return u.Outdated() })
}

// agentName returns the display name of an agent id.
func (d *data) agentName(id string) string {
	if a, ok := agent.Find(d.agents, id); ok {
		return a.Name
	}
	return id
}

// agentNames joins the display names of agent ids.
func (d *data) agentNames(ids []string) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = d.agentName(id)
	}
	return strings.Join(names, ", ")
}

// skillDir is the folder shown after a skill's name when other skills share
// the name (docs/library.md).
func (d *data) skillDir(sk core.Skill) string {
	if dir := path.Dir(sk.Path); dir != "." && d.dup[sk.Name] {
		return dir
	}
	return ""
}

// placeName is what a place is called: Global, or the project folder's name.
func placeName(sc core.Scope) string {
	if sc.IsGlobal() {
		return "Global"
	}
	return filepath.Base(sc.Root)
}

// matches reports whether one of the texts contains the query, ignoring case
// and the spaces around it.
func matches(query string, texts ...string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	return q == "" || slices.ContainsFunc(texts, func(s string) bool { return strings.Contains(strings.ToLower(s), q) })
}

// plural writes a count with its noun: "1 skill", "2 skills".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
