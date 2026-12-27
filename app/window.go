package main

import (
	"math"
	"runtime"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The pages of the sidebar.
const (
	pageSkills   = "skills"
	pageProjects = "projects"
	pageFind     = "find"
	pageAgents   = "agents"
)

const (
	sidebarWidth = 208
	listWidth    = 300 // the list column of a page, at first
)

// revealLabel is what showing a file in the file manager is called.
var revealLabel = map[bool]string{true: "Reveal in Finder", false: "Show in Folder"}[runtime.GOOS == "darwin"]

// view is the window: the sidebar beside the page. The pages are all made
// once and stay, hidden while another shows, so that each keeps its scroll
// offsets and its focus.
func (a *app) view() {
	a.c = ui.Current()
	followDesktop(a.c)
	vibrant := a.c.Vibrancy()
	a.c.Root().Style(s.When(vibrant.Get, s.Background(s.Transparent)))

	for i, page := range []string{pageSkills, pageProjects, pageFind, pageAgents} {
		ui.Shortcut(ui.Cmd, ui.Key1+ui.Key(i), func() { a.open(page) })
	}
	ui.Shortcut(ui.Cmd, ui.KeyF, a.focusSearch)
	ui.Shortcut(ui.Cmd, ui.KeyR, func() { a.reload() })

	ui.Row().Style(fill, s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Width(sidebarWidth), s.NoShrink(true), s.Background(sidebarFill), s.When(vibrant.Get, s.Background(s.Transparent))).
			Children(a.sidebar)
		ui.Box().Style(s.Width(1), s.NoShrink(true), s.Background(s.Palette.Border))
		ui.Box().Style(grow, s.Background(s.Palette.Background)).Children(func() {
			page := func(id string, view func()) {
				ui.Column().Style(fill).Hidden(func() bool { return a.page.Get() != id }).Children(view)
			}
			page(pageSkills, a.skillsView)
			page(pageProjects, a.projectsView)
			page(pageFind, a.findView)
			page(pageAgents, a.agentsView)
		})
	})
	a.alertView()
	a.skills.list.Focus()
	a.c.Post(func() { a.reload() })
}

// open shows a page, with the keyboard in what it is used with: its list,
// or Find's field.
func (a *app) open(page string) {
	a.page.Set(page)
	ui.Flush() // the page shows, and takes the focus
	switch page {
	case pageSkills:
		a.skills.list.Focus()
	case pageProjects:
		a.projects.list.Focus()
	case pageFind:
		a.find.field.Focus()
	default:
		a.c.Blur()
	}
}

// focusSearch is ⌘F: it puts the keyboard in the page's search field, its
// query selected, so that typing replaces it.
func (a *app) focusSearch() {
	field := map[string]*ui.TextInputElement{pageSkills: a.skills.field, pageFind: a.find.field}[a.page.Peek()]
	if field != nil {
		field.Focus()
		field.SetTextSelection(0, math.MaxInt)
	}
}

// sidebar is the pages, under the window controls: Skills counts the
// updates found, Projects the places that need attention.
//
// A page opens as the pointer goes down, and the press leaves the keyboard to
// the page: a sidebar with the keyboard shows its choice in the accent, which
// would flash on the page being left until the release.
func (a *app) sidebar() {
	ui.Box().Style(s.Height(barHeight), s.NoShrink(true)).DragWindow()
	ui.Sidebar(a.page, func() {
		item := func(id string, icon *ui.SVG, label string, count func() int, color s.Color) {
			it := ui.SidebarItem(id, icon, label).OnClick(func() { a.open(id) }).OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress && ev.Button == 0 {
					a.open(id)
				}
			})
			it.Style(s.When(func() bool { return a.page.Get() != id }, rowHover)).Children(func() {
				ui.Show(func() bool { return count() > 0 }, func() {
					ui.Text(func() string { return strconv.Itoa(count()) }).Style(captionSize, strong, s.TextColor(color), s.FontFeatures("tnum"))
				})
			})
		}
		none := func() int { return 0 }
		item(pageSkills, iconSkills, "Skills", a.updates.available, s.Palette.Accent)
		item(pageProjects, iconFolder, "Projects", a.attention, s.Palette.Warning)
		item(pageFind, iconFind, "Find", none, s.Color{})
		item(pageAgents, iconAgents, "Agents", none, s.Color{})
	}).Label("Pages").KeepFocus().FocusRing(false).Style(s.Background(s.Transparent), s.Padding(0, 10))
	ui.Box().Style(s.Grow(1)).DragWindow()
}

// attention counts the places that need it.
func (a *app) attention() int {
	n := 0
	for _, p := range a.data.Get().places {
		if p.attention() > 0 {
			n++
		}
	}
	return n
}

// columns is a page's list beside its detail.
func columns(width *ui.Signal[float32], list, detail func()) {
	column := func(content func()) func() {
		return func() { ui.Column().Style(fill).Children(content) }
	}
	ui.Split(width, column(list), column(detail)).
		Limits(ui.SplitLimits{FirstMin: 240, FirstMax: 420, SecondMin: 380}).Reset(listWidth).Style(fill)
}

// detailBar is the bar over a detail pane, with the actions on what it
// shows at its end.
func detailBar(actions func()) {
	bar(clearOfControls()).Children(func() {
		ui.Spacer()
		actions()
	})
}

// detailPane is the scrolling content of a detail pane, under its bar.
func detailPane(content func()) {
	ui.ScrollView().Style(grow).Children(func() {
		ui.Column().Style(s.Padding(0, 32, 40, 32), s.Gap(26), s.MaxWidth(780), s.Width(s.Fill)).Children(content)
	})
}

// detailHeader is the top of a detail pane: the title, the line about it
// that meta makes, and the description.
func detailHeader(title, description string, meta func()) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(title).Style(titleSize, s.FontWeight(s.Bold), s.LetterSpacing(-0.3)).Selectable()
		if meta != nil {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), small).Children(meta)
		}
		if description != "" {
			ui.Text(description).Style(muted, s.LineHeight(1.35), s.Padding(4, 0, 0, 0)).Selectable()
		}
	})
}

// webLink is a link to a page in the browser, in a detail's meta line.
func webLink(label, url string) {
	ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Link(label, url).Tooltip(url)
		glyph(iconExternal, 11)
	})
}

// dot separates the parts of a meta line.
func dot() { ui.Text("·").Style(s.TextColor(faint)) }

// loadErrorView renders the inline recovery view when the initial library read
// fails, with a Retry button disabled while a reload is in flight.
func (a *app) loadErrorView() {
	detail := func() string {
		if err := a.loadErr.Get(); err != nil {
			return err.Error()
		}
		return ""
	}
	emptyState(readFailTitle, detail, func() {
		button("Retry").Disabled(a.reloading.Get).OnClick(func() { a.reload() })
		ui.Show(a.reloading.Get, func() { spinner("Reloading") })
	})
}

func (a *app) alertView() {
	ui.DynamicOn(a.alert.Get, func(al *alert) {
		if al == nil {
			return
		}
		open := ui.NewSignal(true)
		ui.AlertDialog(open, al.title, al.message, al.buttons...)
		ui.Watch(open.Get, func(on, _ bool) {
			if !on {
				a.nextAlert()
			}
		})
	})
}
