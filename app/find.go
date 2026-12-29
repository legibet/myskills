package main

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/legibet/myskills/internal/core"
	"github.com/legibet/myskills/internal/skill"
	"github.com/legibet/myskills/internal/skillssh"
	"github.com/legibet/myskills/internal/source"
)

const (
	searchLimit    = 50
	searchDebounce = 250 * time.Millisecond
)

// findPage is the state of the Find page.
type findPage struct {
	query *ui.Signal[string]
	found *ui.Store[found]
	key   *ui.Signal[string]            // the row chosen
	added *ui.Signal[map[string]string] // row key → library path of a skill added here; replaced, never changed
	width *ui.Signal[float32]

	field *ui.TextInputElement
	list  *ui.ListElement[findRow, string]
	rows  *ui.Memo[[]findRow]

	stop     context.CancelFunc // stops the query's work: the wait, the search or the fetch
	previews map[string]doc     // SKILL.md loaded from skills.sh, by row key

	mu   sync.Mutex
	uses map[*core.Fetched]int // open checkouts and their holders: the page while it shows one, each add from it
}

func newFindPage() findPage {
	return findPage{
		query:    ui.NewSignal(""),
		found:    ui.NewStore(found{}),
		key:      ui.NewSignal(""),
		added:    ui.NewSignalFunc[map[string]string](nil, nil),
		width:    ui.NewSignal[float32](listWidth),
		stop:     func() {},
		previews: map[string]doc{},
		uses:     map[*core.Fetched]int{},
	}
}

// found is what the query gave: the results of a skills.sh search, or the
// skills of a source.
type found struct {
	work findWork
	err  error // why the search or the fetch failed

	results  []skillssh.Result
	searched string // the query the results answer

	source  *source.Spec // the source fetched for the query, also while the fetch runs or once it failed
	fetched *core.Fetched
	docs    map[string]preview // SKILL.md of the candidates, by row key
}

// findWork is what runs for the query.
type findWork int

const (
	idle findWork = iota
	typing
	searching
	fetching
)

// preview is a SKILL.md, or why it couldn't be read.
type preview struct {
	doc
	err error
}

// findRow is a row of the list: a search result, or a candidate of the
// fetched source.
type findRow struct {
	key, name string
	res       skillssh.Result
	cand      core.Candidate // zero for a search result
	state     string         // why it can't be added, "" while it can
	path      string         // the library skill in the way, or the one it is in the library as
}

func (r findRow) remote() bool { return r.cand.Dir == "" }

// The states a row shows in place of Add.
const (
	stateAdded     = "Added"
	stateInLibrary = "In Library"
	stateConflict  = "Conflict"
	stateInvalid   = "Invalid"
)

func stateColor(state string) s.Color {
	if state == stateAdded || state == stateInLibrary {
		return s.Palette.Success
	}
	return s.Palette.Danger
}

func resultKey(res skillssh.Result) string { return "sh:" + res.Source + "/" + res.SkillID }
func candidateKey(c core.Candidate) string { return "cand:" + c.Dir }

// findRows returns what the query gives: the candidates of the source
// fetched, none for a source not fetched yet, or the search results.
func (a *app) findRows() []findRow {
	f := a.find.found.Get()
	var rows []findRow
	switch {
	case f.source != nil:
		if f.fetched != nil {
			for _, c := range f.fetched.Candidates {
				r := findRow{key: candidateKey(c), name: c.Name, cand: c}
				r.state, r.path = a.candidateState(c)
				rows = append(rows, r)
			}
		}
	case !source.IsExplicit(strings.TrimSpace(a.find.query.Get())):
		for _, res := range f.results {
			r := findRow{key: resultKey(res), name: cmp.Or(res.Name, res.SkillID), res: res}
			r.state, r.path = a.resultState(res)
			rows = append(rows, r)
		}
	}
	for i, r := range rows {
		path := a.find.added.Get()[r.key]
		// A conflict means another source's skill took the place of the one
		// added.
		if _, ok := a.data.Get().skill(path); ok && r.state != stateConflict {
			rows[i].state, rows[i].path = stateAdded, path
		}
	}
	return rows
}

func (a *app) resultState(res skillssh.Result) (state, path string) {
	d := a.data.Get()
	if sk, ok := core.Installed(d.lib, res.Spec().URL, res.SkillID); ok {
		return stateInLibrary, sk.Path
	}
	// The library keeps a skill under its name: one from another source has
	// it already (docs/library.md).
	if _, ok := d.skill(res.SkillID); ok {
		return stateConflict, res.SkillID
	}
	return "", ""
}

// candidateState is the state of a candidate. What it says about the
// library was true when it was fetched; it holds while the library still
// has those skills.
func (a *app) candidateState(c core.Candidate) (state, path string) {
	d := a.data.Get()
	if _, ok := d.skill(c.Installed); ok {
		return stateInLibrary, c.Installed
	}
	for _, sk := range d.lib {
		if sk.Linked && filepath.Join(sk.LinkTarget, strings.TrimPrefix(sk.Path, sk.Entry)) == c.Dir {
			return stateInLibrary, sk.Path
		}
	}
	if _, ok := d.skill(c.Conflict); ok {
		return stateConflict, c.Conflict
	}
	if c.Issue != "" {
		return stateInvalid, ""
	}
	return "", ""
}

// stale reports whether the results answer an earlier query: they show
// until the new ones arrive, and can't be added meanwhile.
func (a *app) stale() bool {
	f := a.find.found.Get()
	return f.source == nil && f.searched != strings.TrimSpace(a.find.query.Get())
}

func (a *app) findView() {
	p := &a.find
	p.rows = derive(a.findRows)
	rows := p.rows
	index := func(key string) int {
		return slices.IndexFunc(rows.Get(), func(r findRow) bool { return r.key == key })
	}
	// The first row stands in for a row chosen that went.
	ui.WatchFunc(rows.Get, func(rows, _ []findRow) {
		if len(rows) > 0 && index(p.key.Peek()) < 0 {
			p.key.Set(rows[0].key)
		}
	}, nil)
	columns(p.width, func() {
		bar().Children(func() {
			paneTitle("Find", func() string { return a.findSummary(len(rows.Get())) })
			ui.Show(func() bool { return p.found.Get().work == searching }, func() { toolSpinner("Searching") })
			toolButton(iconReveal, "Choose Folder…").OnClick(a.chooseSource)
		})
		ui.Column().Style(s.Padding(0, 12, 10, 12), s.Gap(8)).Children(func() {
			p.field = searchField(p.query, "Search or enter a source").OnChange(a.queryChanged).OnSubmit(a.submitQuery)
			p.field.Label("Search skills.sh, or enter owner/repo, a git URL or a folder")
			a.sourceBar()
		})
		p.list = ui.List(rows, func(r findRow) string { return r.key }, a.findRowView).
			Select(p.key).RowLabel(func(r findRow) string { return r.name })
		pageList(p.list, "Skills found").Style(s.When(a.stale, s.Opacity(0.5)))
	}, func() {
		ui.DynamicOn(func() findPane { return a.findPane(rows.Get()) }, func(pane findPane) {
			if pane.key == "" {
				a.findEmpty(pane)
				return
			}
			a.findDetail(pane.key, func() findRow {
				if i := index(pane.key); i >= 0 {
					return rows.Get()[i]
				}
				return findRow{}
			})
		})
	})
}

// findSummary is the line under the Find title: how many results skills.sh
// has, or what can be searched. The source bar tells about a source.
func (a *app) findSummary(rows int) string {
	if rows > 0 && a.find.found.Get().source == nil {
		return plural(rows, "result", "results") + " on skills.sh"
	}
	return "skills.sh, git or a folder"
}

// findRowView is a row of the list: the name, where it comes from (what it
// does, for a candidate, whose source the bar names), and Add or its state.
func (a *app) findRowView(row findRow, r ui.ListRow) {
	text := func() {
		ui.Text(row.name).Style(strong, oneLine)
		switch c := row.cand; {
		case row.remote():
			rowDetail(row.res.Source + " · " + installs(row.res.Installs)).TruncateMiddle()
		case c.Description != "":
			rowDetail(c.Description)
		default:
			rowDetail(cmp.Or(c.RelPath, filepath.Base(c.Dir))).TruncateMiddle()
		}
	}
	listRow(r, func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(grow, s.Gap(3)).Children(text)
			ui.Show(a.showsWork(row.key), func() { toolSpinner("Adding") }, func() {
				if row.state != "" {
					tag(row.state, stateColor(row.state))
					return
				}
				button("Add").Label("Add " + row.name).Style(smallPush).
					Disabled(func() bool { return a.stale() || a.busy.Has(row.key) }).OnClick(func() { a.add(row) })
			})
		})
	})
}

// installs writes a skills.sh install count as the TUI does: "12.3K
// installs".
func installs(n int) string {
	switch {
	case n < 1000:
		return plural(n, "install", "installs")
	case n < 1_000_000:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1000), ".0") + "K installs"
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1_000_000), ".0") + "M installs"
}

// sourceName names a source: owner/repo for GitHub, the URL for other
// remotes, the folder's name for a local source.
func sourceName(spec source.Spec) string {
	if spec.Kind == source.Local {
		return filepath.Base(spec.Path)
	}
	name := source.Label(spec.URL)
	if spec.Subdir != "" {
		name += "/" + spec.Subdir
	}
	return name
}

// sourceView is what the source bar shows.
type sourceView struct {
	name, detail string
	folder       string // the folder of a local source
	action       sourceAction
}

// sourceAction is what the source bar offers.
type sourceAction int

const (
	sourceNone sourceAction = iota // a git source that was fetched
	sourceFetch
	sourceBusy
	sourceLink
	sourceLinked
)

// sourceBar names the source the query gives, under the field: Fetch before
// it is fetched; its skills after, and Link Folder for a folder.
func (a *app) sourceBar() {
	ui.DynamicOn(a.sourceView, func(v sourceView) {
		if v.name == "" {
			return
		}
		ui.Row().Style(cardStyle, inLine, s.Radius(8), s.Gap(10), s.Padding(8, 8, 8, 12), s.MinHeight(46)).Children(func() {
			icon := iconGlobal
			if v.folder != "" {
				icon = iconFolder
			}
			glyph(icon, 15).Style(muted)
			ui.Column().Style(grow, s.Gap(1)).Children(func() {
				ui.Text(v.name).Style(smallSize, strong, oneLine)
				pathText(v.detail).Style(caption)
			})
			switch v.action {
			case sourceFetch:
				primary("Fetch").Style(smallPush).OnClick(a.submitQuery)
			case sourceBusy:
				toolSpinner("Working")
			case sourceLink:
				button("Link Folder").Style(smallPush).
					Disabled(a.isBusy(linkKey(v.folder))).
					Tooltip("Add the folder to the library as a link: its skills stay where they are").
					OnClick(func() { a.linkFolder(v.folder) })
			case sourceLinked:
				tag("Linked", s.Palette.Success)
			}
		})
	})
}

func (a *app) sourceView() sourceView {
	f := a.find.found.Get()
	var spec source.Spec
	v := sourceView{action: sourceFetch}
	if f.source != nil {
		spec, v.action = *f.source, sourceNone
	} else {
		q := strings.TrimSpace(a.find.query.Get())
		if !source.IsExplicit(q) {
			return sourceView{}
		}
		spec, _ = source.Parse(q)
	}
	v.name, v.detail = sourceName(spec), spec.URL
	if spec.Kind == source.Local {
		v.folder, v.detail = spec.Path, core.Tilde(spec.Path)
	}
	switch {
	case f.work == fetching, a.working.Has(linkKey(spec.Path)):
		v.action = sourceBusy
	case f.source != nil && f.err != nil:
		v.detail = "Couldn't fetch"
	case f.fetched != nil:
		skills := plural(len(f.fetched.Candidates), "skill", "skills")
		if v.folder == "" {
			v.detail = skills
			break
		}
		v.detail = skills + " · " + v.detail
		v.action = sourceLink
		if slices.ContainsFunc(a.data.Get().lib, func(sk core.Skill) bool { return sk.Linked && sk.LinkTarget == spec.Path }) {
			v.action = sourceLinked
		}
	}
	return v
}

// findDetail is the row chosen: what it is, where it comes from, Add or its
// state, and its SKILL.md.
func (a *app) findDetail(key string, get func() findRow) {
	first := ui.Untrack(get)
	row := derive(get)
	detailBar(func() {
		ui.Show(a.showsWork(key), func() { toolSpinner("Adding") }, func() {
			ui.Dynamic(func() {
				switch r := row.Get(); r.state {
				case "":
					primary("Add to Library").Disabled(func() bool { return a.stale() || a.busy.Has(key) }).OnClick(func() { a.add(row.Peek()) })
				case stateAdded, stateInLibrary:
					tag(r.state, stateColor(r.state))
					button("Show in Skills").Style(s.Margin(0, 0, 0, 6)).OnClick(func() { a.show(r.path) })
				}
			})
		})
	})
	content := a.previewOf(first)
	detailPane(func() {
		// Shown once the preview is here, for a search result: skills.sh
		// gives the description with SKILL.md only.
		description := func() string {
			if !first.remote() {
				return first.cand.Description
			}
			if content.Err() != nil {
				return ""
			}
			return content.Get().meta.Description
		}
		ui.Column().Style(s.Gap(10)).Children(func() {
			ui.Dynamic(func() {
				if r := row.Get(); r.key != "" {
					detailHeader(r.name, "", func() { a.origin(r) })
				}
			})
			ui.Show(func() bool { return description() != "" }, func() {
				ui.Text(description).Style(muted, s.LineHeight(1.35)).Selectable()
			})
		})
		ui.Dynamic(func() {
			switch r := row.Get(); r.state {
			case stateConflict:
				note("The library already has " + r.path + " from another source under this name.")
			case stateInvalid:
				note("This skill can't be added: " + r.cand.Issue)
			}
		})
		ui.Errored(func(err error, retry func()) {
			note("Couldn't load SKILL.md: " + err.Error())
			if first.remote() {
				ui.Row().Children(func() { button("Retry").OnClick(retry) })
			}
		}, func() {
			ui.Loading(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					spinner("Loading")
					ui.Text("Loading SKILL.md…").Style(small)
				})
			}, func() {
				ui.Dynamic(func() { docView(content.Get()) })
			})
		})
	})
}

// previewOf is the SKILL.md of a row: read as the source was fetched, or
// loaded from skills.sh, for as long as the row stays chosen.
func (a *app) previewOf(r findRow) *ui.Async[doc] {
	content, reply := ui.NewAsyncSource[doc]()
	if !r.remote() {
		if pv := a.find.found.Peek().docs[r.key]; pv.err != nil {
			reply.Reject(pv.err)
		} else {
			reply.Resolve(pv.doc)
		}
		return content
	}
	if d, ok := a.find.previews[r.key]; ok {
		reply.Resolve(d)
		return content
	}
	ctx, cancel := context.WithCancel(a.ctx)
	ui.OnCleanup(cancel)
	load := func() {
		go func() {
			md, err := a.svc.SkillsSH.SkillMarkdown(ctx, r.res.Source, r.res.SkillID)
			a.c.Post(func() {
				switch {
				case ctx.Err() != nil:
				case err != nil:
					reply.Reject(err)
				default:
					meta, _ := skill.Parse([]byte(md))
					d := doc{meta: meta, body: skill.StripFrontmatter(md)}
					a.find.previews[r.key] = d
					reply.Resolve(d)
				}
			})
		}()
	}
	reply.OnRetry(load)
	load()
	return content
}

// origin is where a row's skill comes from: its repository, a link to its
// page when there is one, or its folder.
func (a *app) origin(r findRow) {
	var label, url, extra string
	if r.remote() {
		label, extra = r.res.Source, installs(r.res.Installs)
		url = source.WebURL(r.res.Spec().URL, "", "")
	} else {
		label = core.Tilde(r.cand.Dir)
		if spec := a.find.found.Peek().source; spec.Kind == source.Git {
			label, extra = sourceName(*spec), r.cand.RelPath
			url = source.WebURL(spec.URL, spec.Ref, r.cand.RelPath)
		}
	}
	if url != "" {
		webLink(label, url)
	} else {
		pathText(label).Selectable()
	}
	if extra != "" {
		dot()
		pathText(extra).Style(s.NoShrink(true)).Selectable()
	}
}

// findPane is what the detail shows: the row chosen, or, with an empty
// list, the work that runs, why it failed, or what to type.
type findPane struct {
	key           string
	working       string
	title, detail string
	retry         bool
}

func (a *app) findPane(rows []findRow) findPane {
	f := a.find.found.Get()
	q := strings.TrimSpace(a.find.query.Get())
	switch {
	case len(rows) > 0:
		key := a.find.key.Get()
		if !slices.ContainsFunc(rows, func(r findRow) bool { return r.key == key }) {
			key = rows[0].key
		}
		return findPane{key: key}
	case f.work == fetching:
		return findPane{working: "Fetching " + sourceName(*f.source) + "…"}
	case f.work != idle:
		return findPane{working: "Searching skills.sh…"}
	case f.err != nil && f.source != nil:
		return findPane{title: "Couldn't fetch " + sourceName(*f.source), detail: f.err.Error(), retry: true}
	case f.err != nil:
		return findPane{title: "Search failed", detail: f.err.Error(), retry: true}
	case source.IsExplicit(q):
		return findPane{title: "Fetch to see its skills", detail: "Nothing is added to your library until you choose."}
	case utf8.RuneCountInString(q) < 2:
		return findPane{title: "Find skills", detail: "Search skills.sh by name or topic, or enter owner/repo, a git URL or a folder path to see the skills it has."}
	}
	return findPane{title: "No skills found", detail: "Nothing on skills.sh matches “" + q + "”."}
}

func (a *app) findEmpty(pane findPane) {
	bar()
	if pane.working != "" {
		waiting(pane.working)
		return
	}
	var actions func()
	if pane.retry {
		actions = func() { button("Retry").OnClick(a.submitQuery) }
	}
	emptyState(pane.title, pane.detail, actions)
}

// begin stops the work of the query for work, and returns the context that
// the next stop cancels.
func (a *app) begin(work findWork) context.Context {
	p := &a.find
	p.stop()
	ctx, cancel := context.WithCancel(a.ctx)
	p.stop = cancel
	p.found.Update(func(f *found) { f.work, f.err = work, nil })
	return ctx
}

// queryChanged leaves what the last query showed, and searches for a search
// term once typing pauses: an explicit source waits for Fetch, a clone.
func (a *app) queryChanged() {
	p := &a.find
	a.leaveQuery()
	q := strings.TrimSpace(p.query.Peek())
	switch {
	case source.IsExplicit(q):
	case utf8.RuneCountInString(q) < 2:
		p.found.Update(func(f *found) { f.results, f.searched = nil, q })
	default:
		ctx := a.begin(typing)
		a.c.After(searchDebounce, func() {
			if ctx.Err() == nil {
				a.search()
			}
		})
	}
}

// leaveQuery stops the work of the query and releases the checkout shown.
// The results stay, dimmed, until the next ones arrive.
func (a *app) leaveQuery() {
	a.begin(idle)
	a.find.found.Update(func(f *found) {
		if f.fetched != nil {
			a.drop(f.fetched)
		}
		f.source, f.fetched, f.docs = nil, nil, nil
	})
}

// submitQuery is Return in the field: it fetches the source typed, retries
// a failed fetch, or searches without waiting.
func (a *app) submitQuery() {
	f := a.find.found.Peek()
	q := strings.TrimSpace(a.find.query.Peek())
	switch {
	case f.source != nil:
		if f.err != nil {
			a.fetch(*f.source)
		}
	case source.IsExplicit(q):
		if spec, err := source.Parse(q); err == nil {
			a.fetch(spec)
		}
	case utf8.RuneCountInString(q) >= 2 && f.work != searching && (a.stale() || f.err != nil):
		a.search()
	}
}

// search searches skills.sh for the query.
func (a *app) search() {
	ctx := a.begin(searching)
	q := strings.TrimSpace(a.find.query.Peek())
	a.work.Go(func() {
		results, err := a.svc.SkillsSH.Search(ctx, q, searchLimit)
		a.c.Post(func() {
			if ctx.Err() != nil {
				return // for an earlier query
			}
			a.find.found.Update(func(f *found) { f.work, f.err, f.results, f.searched = idle, err, results, q })
			a.showFirst()
		})
	})
}

// fetch clones a git source or reads a folder, to list its skills.
func (a *app) fetch(spec source.Spec) {
	ctx := a.begin(fetching)
	a.find.found.Update(func(f *found) { f.source = &spec })
	a.work.Go(func() {
		fetched, err := a.svc.Fetch(ctx, spec)
		docs := map[string]preview{}
		if err == nil {
			a.find.hold(fetched) // the page's, until the query changes
			for _, c := range fetched.Candidates {
				var pv preview
				pv.meta, _ = skill.ReadFile(filepath.Join(c.Dir, skill.FileName))
				pv.body, pv.err = skill.Body(c.Dir)
				docs[candidateKey(c)] = pv
			}
		}
		a.c.Post(func() {
			if ctx.Err() != nil {
				if err == nil {
					a.drop(fetched)
				}
				return
			}
			a.find.found.Update(func(f *found) { f.work, f.err, f.fetched, f.docs = idle, err, fetched, docs })
			a.showFirst()
		})
	})
}

// showFirst chooses the first row of a list that was replaced.
func (a *app) showFirst() {
	if rows := a.find.rows.Peek(); len(rows) > 0 {
		a.find.key.Set(rows[0].key)
	}
	a.find.list.ScrollTo(0, s.Start)
}

// chooseSource asks for a folder and fetches it. The path names a source
// even when it has spaces, which a typed query doesn't (source.IsExplicit).
func (a *app) chooseSource() {
	a.chooseFolder("Choose a skill, or a folder of skills", func(dir string) {
		spec, err := source.Parse(dir)
		if err != nil {
			a.fail("Can't read "+core.Tilde(dir), err)
			return
		}
		a.find.query.Set(dir)
		a.leaveQuery()
		a.fetch(spec)
	})
}

// add adds a row's skill to the library. It asks nothing and never enables.
func (a *app) add(r findRow) {
	if a.busy.PeekHas(r.key) {
		return
	}
	install := a.installResult
	if !r.remote() {
		// The add holds the checkout, which outlives the query until the add
		// is done.
		fetched := a.find.found.Peek().fetched
		a.find.hold(fetched)
		install = func(r findRow) core.InstallResult {
			defer a.find.release(fetched)
			return a.svc.Install(a.ctx, fetched, []core.Candidate{r.cand})[0]
		}
	}
	var res core.InstallResult
	a.start(op{key: r.key, fail: "Couldn't add " + r.name, run: func(bool) outcome {
		// What the row says about the library may be old, so core decides
		// whether the skill is in the library already or conflicts.
		switch res = install(r); {
		case res.Err != nil:
			return outcome{err: res.Err}
		case res.Already:
			return outcome{note: r.name + " is already in your library as " + res.Path}
		}
		return outcome{}
	}, then: func() {
		if !res.Already {
			a.find.added.Update(func(added map[string]string) map[string]string {
				added = maps.Clone(added)
				if added == nil {
					added = map[string]string{}
				}
				added[r.key] = res.Path
				return added
			})
		}
	}}, false)
}

// installResult adds a skills.sh result through git, as `add
// owner/repo@skill` does (docs/library.md).
func (a *app) installResult(r findRow) core.InstallResult {
	fetched, err := a.svc.Fetch(a.ctx, r.res.Spec())
	if err != nil {
		return core.InstallResult{Err: err}
	}
	defer func() { _ = fetched.Close() }()
	return a.svc.Install(a.ctx, fetched, fetched.Candidates)[0]
}

func linkKey(dir string) string { return "link:" + dir }

// linkFolder adds the fetched folder to the library as a link (docs/library.md).
func (a *app) linkFolder(dir string) {
	a.start(op{key: linkKey(dir), fail: "Couldn't link " + core.Tilde(dir), run: func(bool) outcome {
		_, err := a.svc.LinkLocal(dir)
		return outcome{err: err}
	}}, false)
}

// hold takes a hold on a checkout; it is closed when the last is released.
func (p *findPage) hold(f *core.Fetched) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.uses[f]++
}

func (p *findPage) release(f *core.Fetched) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.uses[f]--; p.uses[f] <= 0 {
		delete(p.uses, f)
		_ = f.Close()
	}
}

// closeAll closes every checkout left open: the app is quitting, and the
// work that held them is done.
func (p *findPage) closeAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	for f := range p.uses {
		_ = f.Close()
	}
	clear(p.uses)
}

// drop releases the page's hold on a checkout off the main thread, since
// closing it deletes its files.
func (a *app) drop(f *core.Fetched) {
	a.work.Go(func() { a.find.release(f) })
}
