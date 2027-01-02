// Command app is the myskills desktop app (docs/app.md).
package main

import (
	"fmt"
	"os"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"

	"github.com/legibet/myskills/internal/core"
)

func main() {
	svc, err := core.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, "myskills:", err)
		os.Exit(1)
	}
	// The updates of the app itself; those of the skills are core's.
	mygo.Use(updater.New(updater.Options{Language: "en", Icon: appIcon}))
	var win *mygo.Window
	a := newApp(svc, desktop{
		chooseFolder: func(title string) string {
			paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: title, Directory: true, CreateDirectories: true})
			if err != nil || len(paths) == 0 {
				return ""
			}
			return paths[0]
		},
		reveal:          mygo.Shell.ShowItemInFolder,
		open:            func(path string) { _ = mygo.Shell.OpenPath(path) },
		checkForUpdates: updater.CheckForUpdates,
		quit:            mygo.App.Quit,
		version:         mygo.App.Version(),
		hasAppMenu:      runtime.GOOS == "darwin",
	})
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(menu(func() { win.Update(func() { a.about.Set(true) }) }))
		opts := mygo.WindowOptions{
			Title:           "MySkills",
			Width:           1120,
			Height:          720,
			MinWidth:        840,
			MinHeight:       520,
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			TitleBarHeight:  barHeight,
			Vibrancy:        mygo.VibrancySidebar,
			BackgroundColor: "light-dark(#ffffff, #1e1e20)",
			StateKey:        "main",
			Content:         ui.View(a.view),
		}
		if runtime.GOOS == "darwin" {
			// Centered in the bars at the top of the panes.
			opts.TrafficLightPosition = &mygo.Point{X: 19, Y: 19}
		}
		win = mygo.NewWindow(opts)
		offChange := updater.OnChange(func() {
			win.Update(func() { a.updateAvailable.Set(updater.AvailableVersion()) })
		})
		offInstalled := updater.OnInstalled(func() {
			win.Update(func() { a.updateReady.Set(true) })
		})
		win.OnClosed(func() {
			offChange()
			offInstalled()
		})
		mygo.App.OnDidBecomeActive(func() { win.Update(func() { a.reload() }) })
	})
	err = mygo.App.Run()
	a.close()
	if err != nil {
		fmt.Fprintln(os.Stderr, "myskills:", err)
		os.Exit(1)
	}
}

// menu is the menu bar. Windows and Linux have no app menu, so Help holds
// Check for Updates and About there (revealed by Alt/F10 alongside the
// sidebar footer menu).
func menu(onAbout func()) *mygo.Menu {
	items := []*mygo.MenuItem{
		{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			updater.MenuItem(),
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide},
			{Role: mygo.RoleHideOthers},
			{Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleFileMenu}, // Close on macOS, Quit elsewhere
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleWindowMenu},
	}
	if runtime.GOOS != "darwin" {
		items = append(items, &mygo.MenuItem{Label: "Help", Submenu: []*mygo.MenuItem{
			updater.MenuItem(),
			mygo.Separator(),
			{Label: "About MySkills", Click: func(*mygo.MenuItem, *mygo.Window) { onAbout() }},
		}})
	}
	return mygo.NewMenu(items)
}
