package main

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/legibet/myskills/internal/core"
)

// desktop is what the app asks of the system, faked in tests.
type desktop struct {
	chooseFolder func(title string) string // blocks; "" when canceled
	reveal       func(path string)         // shows the item in the file manager
	open         func(path string)         // opens the file in its default app
}

// loadState is the lifecycle of the library read.
type loadState int

const (
	loadLoading loadState = iota
	loadReady
	loadFailed
)

const readFailTitle = "Couldn't read the library"

func sameErr(a, b error) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Error() == b.Error()
}

// app is the window's model: the last read of the library and the places,
// the state of each page, and the work in flight. Its signals and plain
// fields are read and written on the main thread only.
type app struct {
	svc  *core.Service
	desk desktop
	c    *ui.Context // the window's, set as its view is made

	ctx    context.Context // canceled on quit: network work stops
	cancel context.CancelFunc
	work   sync.WaitGroup // changes in flight, which quitting waits for

	data      *ui.Signal[*data]
	loadState *ui.Signal[loadState]
	loadErr   *ui.Signal[error]
	reloading *ui.Signal[bool]
	reading   bool
	again     bool     // read again once the read in flight completes
	waiting   []func() // to run once the next read completes

	busy    *ui.Set[string] // what changes work on, by op.key
	working *ui.Set[string] // the busy keys whose controls show it (busyDelay)

	alert  *ui.Signal[*alert] // the alert shown
	alerts []*alert           // those waiting for it to close

	page     *ui.Signal[string]
	skills   skillsPage
	updates  updates
	projects projectsPage
	find     findPage
	agents   agentsPage
}

func newApp(svc *core.Service, desk desktop) *app {
	a := &app{
		svc: svc, desk: desk,
		data:      ui.NewSignal(&data{}),
		loadState: ui.NewSignal(loadLoading),
		loadErr:   ui.NewSignalFunc[error](nil, sameErr),
		reloading: ui.NewSignal(false),
		busy:      ui.NewSet[string](),
		working:   ui.NewSet[string](),
		alert:     ui.NewSignal[*alert](nil),
		page:      ui.NewSignal(pageSkills),
		skills:    newSkillsPage(),
		updates:   newUpdates(),
		projects:  newProjectsPage(),
		find:      newFindPage(),
		agents:    newAgentsPage(),
	}
	a.ctx, a.cancel = context.WithCancel(context.Background())
	return a
}

// close stops network work, waits for the changes in flight and removes the
// temporary checkouts: the app is quitting.
func (a *app) close() {
	a.cancel()
	a.work.Wait()
	a.find.closeAll()
	a.updates.keep(nil)
}

// derive is a memo of what fn makes of the model, which wakes what reads it
// only when that differs by value. The rows and the sections of the pages
// are derived this way, so a read that changed nothing remakes nothing.
func derive[T any](fn func() T) *ui.Memo[T] {
	return ui.NewMemoFunc(fn, func(x, y T) bool { return reflect.DeepEqual(x, y) })
}

// reload reads everything again in the background; the pages show the last
// read meanwhile. A reload asked for while one runs follows it. then runs
// once a read started after the call completes.
func (a *app) reload(then ...func()) {
	a.waiting = append(a.waiting, then...)
	if a.reading {
		a.again = true
		return
	}
	a.reading = true
	a.reloading.Set(true)
	done := a.waiting
	a.waiting = nil
	go func() {
		d, err := read(a.svc)
		a.c.Post(func() {
			a.reading = false
			if err != nil {
				a.loadErr.Set(err)
				if a.loadState.Peek() == loadReady {
					a.failRead(err)
				} else {
					a.loadState.Set(loadFailed)
				}
			} else {
				a.data.Set(d)
				a.loadErr.Set(nil)
				a.loadState.Set(loadReady)
			}
			for _, fn := range done {
				fn()
			}
			if a.again {
				a.again = false
				a.reload()
			} else {
				a.reloading.Set(false)
			}
		})
	}()
}

// failRead reports a background read failure while keeping the last valid
// snapshot visible, avoiding duplicate stacked alerts.
func (a *app) failRead(err error) {
	if cur := a.alert.Peek(); cur != nil && cur.title == readFailTitle {
		return
	}
	if slices.ContainsFunc(a.alerts, func(al *alert) bool { return al.title == readFailTitle }) {
		return
	}
	a.showAlert(&alert{
		title:   readFailTitle,
		message: err.Error(),
		buttons: []ui.AlertButton{{Label: "OK"}, {Label: "Retry", OnClick: func() { a.reload() }}},
	})
}

// outcome is what a piece of work did, beyond the changes the next read
// shows.
type outcome struct {
	err      error
	warnings []string
	note     string // said when the work changed nothing
}

// op is a change made off the main thread.
type op struct {
	key     string // what it works on: busy meanwhile, and taking no other op. A library path, or a kind and a colon
	fail    string // the title of the alert when it fails
	discard string // what discarding local changes loses, when it is known
	run     func(force bool) outcome
	then    func() // on the main thread, once it succeeded and the read after it completed
}

// busyDelay is how long work runs before its controls show it: most changes
// are done sooner, and showing them only flickers.
const busyDelay = 300 * time.Millisecond

// start runs o in the background, then reads everything again. The key
// stays busy until that read completes, so that the controls never go back
// to the state before the change. When core refuses to discard local
// changes, it asks whether to, and runs o again forced.
func (a *app) start(o op, force bool) {
	if a.busy.PeekHas(o.key) {
		return
	}
	a.busy.Add(o.key)
	cancelDelay := a.c.After(busyDelay, func() { a.working.Add(o.key) })
	idle := func() {
		cancelDelay()
		a.busy.Delete(o.key)
		a.working.Delete(o.key)
	}
	a.work.Go(func() {
		out := o.run(force)
		a.c.Post(func() {
			for _, w := range out.warnings {
				a.toast(w)
			}
			if out.note != "" {
				a.toast(out.note)
			}
			if errors.Is(out.err, core.ErrModified) && !force {
				idle()
				a.ask("Discard local changes?", cmp.Or(o.discard, out.err.Error()), "Discard", func() { a.start(o, true) })
				a.reload()
				return
			}
			if out.err != nil {
				a.fail(o.fail, out.err)
			}
			a.reload(func() {
				idle()
				if out.err == nil && o.then != nil {
					o.then()
				}
			})
		})
	})
}

// toggle is the signal of a switch or a check box showing on. What the user
// sets it to stays while the change that starts on key runs or waits to be
// confirmed; then it shows on again, which a change refused or failed left
// as it was.
func (a *app) toggle(key string, on func() bool) *ui.Signal[bool] {
	type state struct{ on, settled bool }
	sig := ui.NewSignal(ui.Untrack(on))
	ui.Watch(func() state {
		return state{on: on(), settled: !a.busy.Has(key) && a.alert.Get() == nil}
	}, func(st, _ state) {
		if st.settled {
			sig.Set(st.on)
		}
	})
	return sig
}

// chooseFolder asks for a folder, one dialog at a time, and gives fn the
// folder chosen.
func (a *app) chooseFolder(title string, fn func(dir string)) {
	const key = "folder:"
	if a.busy.PeekHas(key) {
		return
	}
	a.busy.Add(key)
	go func() {
		dir := a.desk.chooseFolder(title)
		a.c.Post(func() {
			a.busy.Delete(key)
			if dir != "" {
				fn(dir)
			}
		})
	}()
}

// alert is a question or an error over the window. The last button is the
// default.
type alert struct {
	title, message string
	buttons        []ui.AlertButton
}

func (a *app) showAlert(al *alert) {
	if a.alert.Peek() == nil {
		a.alert.Set(al)
		return
	}
	a.alerts = append(a.alerts, al)
}

// nextAlert shows the alert waiting next, once the one shown closed.
func (a *app) nextAlert() {
	if len(a.alerts) == 0 {
		a.alert.Set(nil)
		return
	}
	a.alert.Set(a.alerts[0])
	a.alerts = a.alerts[1:]
}

// ask asks before an action that can't be undone.
func (a *app) ask(title, message, action string, fn func()) {
	a.showAlert(&alert{title, message, []ui.AlertButton{{Label: "Cancel"}, {Label: action, OnClick: fn}}})
}

// fail says what failed and why.
func (a *app) fail(title string, err error) {
	a.showAlert(&alert{title, err.Error(), []ui.AlertButton{{Label: "OK"}}})
}

// toast shows a text for a moment; the same text again only stays longer.
func (a *app) toast(text string) {
	a.c.AddToast(ui.Toast{ID: text, Title: text})
}
