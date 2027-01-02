package main

import (
	"embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Icons from Lucide (icons/LICENSE).
//
//go:embed icons/*.svg
var iconFiles embed.FS

//go:embed icon/icon.png
var appIcon []byte

// appImage is the app's icon at the sizes the window shows it, decoded when
// it first does.
var appImage = sync.OnceValue(func() *ui.Bitmap {
	b, err := ui.DecodeBitmapScaled(appIcon, 128)
	if err != nil {
		panic(err)
	}
	return b
})

func icon(name string) *ui.SVG {
	data, err := iconFiles.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return ui.MustParseSVG(data)
}

var (
	iconSkills   = icon("book-open")
	iconFind     = icon("search")
	iconAgents   = icon("bot")
	iconGlobal   = icon("globe")
	iconFile     = icon("file-text")
	iconTrash    = icon("trash-2")
	iconDisable  = icon("x")
	iconAdd      = icon("plus")
	iconRefresh  = icon("refresh-cw")
	iconExternal = icon("external-link")
	iconWarning  = icon("triangle-alert")
	iconFolder   = icon("folder")
	iconReveal   = icon("folder-open")
	iconChevrons = icon("chevrons-up-down")
	iconMore     = icon("ellipsis")
	iconUpdate   = icon("circle-arrow-up")
)
