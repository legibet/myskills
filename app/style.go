package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The app's look: its themes, its type scale, and the controls the pages
// are made of. Mygo's widgets take their colors from the themes; the
// controls here are flatter and denser than their defaults.

// lightTheme and darkTheme draw fills and lines as the text's color at an
// opacity, as macOS does, so that they sit on any background.
var lightTheme, darkTheme = func() (light, dark *ui.Theme) {
	light = ui.LightTheme()
	light.Background = s.Hex("#ffffff")
	light.Text = s.RGBA(0, 0, 0, 0.86)
	light.TextMuted = s.RGBA(0, 0, 0, 0.54)
	light.Surface = s.RGBA(0, 0, 0, 0.055)
	light.SurfaceHover = s.RGBA(0, 0, 0, 0.08)
	light.SurfacePressed = s.RGBA(0, 0, 0, 0.1)
	light.Border = s.RGBA(0, 0, 0, 0.09)
	light.BorderStrong = s.RGBA(0, 0, 0, 0.26)
	light.Danger, light.Warning, light.Success = s.Hex("#d92d2f"), s.Hex("#c26a00"), s.Hex("#1f8f3a")
	light.Inverse, light.InverseText = s.Hex("#2c2c2e"), s.Hex("#ffffff")

	dark = ui.DarkTheme()
	dark.Background = s.Hex("#1e1e20")
	dark.Text = s.RGBA(255, 255, 255, 0.88)
	dark.TextMuted = s.RGBA(255, 255, 255, 0.56)
	dark.Surface = s.RGBA(255, 255, 255, 0.08)
	dark.SurfaceHover = s.RGBA(255, 255, 255, 0.11)
	dark.SurfacePressed = s.RGBA(255, 255, 255, 0.15)
	dark.Border = s.RGBA(255, 255, 255, 0.1)
	dark.BorderStrong = s.RGBA(255, 255, 255, 0.28)
	dark.Danger, dark.Warning, dark.Success = s.Hex("#ff5a50"), s.Hex("#ff9f0a"), s.Hex("#32d74b")
	dark.Inverse, dark.InverseText = s.Hex("#3a3a3d"), s.Hex("#ffffff")
	return light, dark
}()

// The colors the themes have no token for.
var (
	sidebarFill = s.LightDark(s.Hex("#f3f3f4"), s.Hex("#252527")) // where the window has no sidebar material
	faint       = s.LightDark(s.RGBA(0, 0, 0, 0.3), s.RGBA(255, 255, 255, 0.3))
)

// followDesktop shows the themes in the desktop's accent, contrast and text
// size, which a theme of the app's own doesn't follow by itself.
func followDesktop(c *ui.Context) {
	ui.Effect(func() {
		p := c.Preferences()
		c.SetThemes(lightTheme.WithPreferences(p), darkTheme.WithPreferences(p))
	})
}

// step is a text size n DIPs from the body's, which is the system's times
// the desktop's text scale, so that all text follows both.
func step(n float32) s.Attr {
	return s.FontSize(func() float32 { return ui.Current().Theme().FontSize + n })
}

// The type scale.
var (
	titleSize   = step(9) // an item's title in a detail pane
	headingSize = step(2) // a dialog's or an empty pane's title
	smallSize   = step(-1)
	captionSize = step(-2)

	muted   = s.TextColor(s.Palette.TextMuted)
	small   = s.Of(smallSize, muted) // secondary text
	caption = s.Of(captionSize, muted)
	strong  = s.FontWeight(600)
	oneLine = s.Of(s.SingleLine(true), s.MinWidth(0))
	fill    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	grow    = s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(0))
	center  = s.Of(s.Align(s.Center), s.Justify(s.Center))
	inLine  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center))
)

// barHeight is the height of the bars at the top of the panes, which the
// window controls sit in.
const barHeight = 52

// bar is the top of a pane: it drags the window and holds the pane's title
// and actions, centered on the window controls.
func bar(attrs ...s.Attr) ui.Element {
	return ui.Row().Style(s.Height(barHeight), s.NoShrink(true), s.Align(s.Center), s.Gap(4), s.Padding(0, 10, 0, 18)).Style(attrs...).DragWindow()
}

// clearOfControls keeps a bar at the window's end clear of the window
// controls that Windows and Linux have there.
func clearOfControls() s.Attr {
	bar := ui.Current().TitleBar()
	return s.PaddingRight(func() float32 { return max(12, bar.Get().Right+10) })
}

// paneTitle is a page's name in its bar, over a line about it.
func paneTitle(title string, detail func() string) {
	ui.Column().Style(grow, s.Gap(1)).Children(func() {
		ui.Text(title).Style(s.FontWeight(s.Bold), oneLine)
		ui.Text(detail).Style(caption, oneLine, s.FontFeatures("tnum"))
	})
}

var (
	pushStyle = s.Of(s.Padding(5, 12), s.BorderWidth(0), s.FontWeight(500))
	// smallPush is a push button in a row.
	smallPush = s.Of(s.Padding(3, 10), smallSize)

	toolStyle = s.Of(center, s.Size(28), s.NoShrink(true), s.Radius(6), muted,
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))

	actionStyle = s.Of(inLine, s.Gap(6), s.Radius(4), s.FontWeight(500), s.TextColor(s.Palette.Accent),
		s.Hover(s.TextColor(s.Palette.AccentHover)), s.Pressed(s.TextColor(s.Palette.AccentPressed)))

	popUpStyle = s.Of(inLine, s.Gap(5), s.Padding(4, 6, 4, 8), s.Radius(6), smallSize,
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)))

	tagStyle = s.Of(s.Padding(1, 6), s.Radius(4), captionSize, strong, s.SingleLine(true), s.NoShrink(true))
)

// button is a push button, and primary the main action of a pane.
func button[V s.StringValue](label V) ui.Element { return ui.Button(label).Style(pushStyle) }

func primary[V s.StringValue](label V) ui.Element { return ui.PrimaryButton(label).Style(pushStyle) }

// toolButton is a borderless icon button, named for assistive technology
// and in its tooltip.
func toolButton(icon *ui.SVG, label string) ui.Element {
	return ui.ButtonBase().Style(toolStyle).Label(label).Tooltip(label).Children(func() { glyph(icon, 16) })
}

// action is a button written in the accent color, as in a row.
func action(icon *ui.SVG, label string) ui.Element {
	return ui.ButtonBase().Style(actionStyle).Label(label).Children(func() {
		glyph(icon, 14)
		ui.Text(label).Style(oneLine)
	})
}

// popUp is a button showing a value, which opens a menu or a popover to
// change it. label names what it chooses.
func popUp(label string, value func() string) ui.Element {
	return ui.ButtonBase().Style(popUpStyle).Role(ui.RolePopUpButton).Label(label).Value(value).Children(func() {
		ui.Text(value).Style(oneLine)
		glyph(iconChevrons, 11).Style(muted)
	})
}

// glyph is an icon in the color of the text around it.
func glyph(icon *ui.SVG, size float32) ui.Element {
	return ui.Icon(icon).Style(s.Size(s.Length(size)), s.NoShrink(true))
}

// tint colors a tag: its text, on the same color thinned.
func tint(color s.Color) s.Attr {
	return s.Of(s.TextColor(color), s.Background(color.Alpha(0.12)))
}

// tag is a small colored label for a state, as "Outdated".
func tag(text string, color s.Color) ui.Element {
	return ui.Text(text).Style(tagStyle, tint(color))
}

// searchField is a field for a query, which Escape and its button clear.
func searchField(query *ui.Signal[string], placeholder string) *ui.TextInputElement {
	field := ui.SearchField(query).Placeholder(placeholder)
	field.Label(placeholder).Style(s.BorderWidth(0), s.MinHeight(28), s.NoShrink(true), s.Width(s.Fill))
	return field
}

// chips is one choice of a few over a list: the labels as text, the chosen
// one filled.
func chips(selected *ui.Signal[int], label string, labels ...string) {
	parts := ui.SegmentedBase(selected)
	parts.Group.Label(label).Style(s.Direction(s.Horizontal), s.Gap(2)).Children(func() {
		for _, text := range labels {
			parts.Segment().Label(text).Style(center, s.Padding(4, 10), s.Radius(6), small, s.FontWeight(500),
				s.Hover(s.Background(s.Palette.Surface)),
				s.Checked(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
			).Children(func() { ui.Text(text) })
		}
	})
}

var (
	cardStyle = s.Of(s.Radius(10), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip))
	hairline  = s.Rule{Width: 1, Color: s.Palette.Border}
	rowStyle  = s.Of(inLine, s.MinHeight(50), s.Padding(8, 14), s.Gap(12), s.MinWidth(0))
)

// section is a titled part of a detail pane.
func section(title string, content func()) {
	ui.Column().Style(s.Gap(8), s.MinWidth(0)).Label(title).Children(func() {
		ui.Text(title).Style(small, strong)
		content()
	})
}

// card is a bordered group of rows, which rows makes, with hairlines
// between them.
func card(rows func()) { ui.Column().Style(cardStyle).Dividers(hairline).Children(rows) }

// rowText is a row's title over its detail, which take the room left. The
// detail is cut in the middle, so that both ends of a path show. tags, if
// not nil, makes what follows the title.
func rowText[V s.StringValue](title string, detail V, tags func()) {
	ui.Column().Style(grow, s.Gap(2)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(strong, oneLine)
			if tags != nil {
				tags()
			}
		})
		pathText(detail).Style(small)
	})
}

// pathText is a line cut in the middle when the room is too narrow, so that the
// start and the end of a path both show.
func pathText[V s.StringValue](text V) ui.Element {
	return ui.Text(text).Style(oneLine).TruncateMiddle()
}

// note is a callout in a detail pane: what needs attention.
func note(text string) {
	ui.Row().Style(s.Gap(10), s.Padding(9, 12), s.Radius(8), s.Align(s.Start), s.Background(s.Palette.Warning.Alpha(0.1))).Children(func() {
		glyph(iconWarning, 15).Style(s.TextColor(s.Palette.Warning), s.Margin(1, 0, 0, 0))
		ui.Text(text).Style(smallSize, grow).Selectable()
	})
}

// emptyState fills a pane that has nothing to show, and says why. actions
// may be nil.
func emptyState(title, detail string, actions func()) {
	ui.Column().Style(grow, center, s.Gap(6), s.Padding(24, 24, barHeight, 24)).Children(func() {
		ui.Text(title).Style(headingSize, strong)
		ui.Text(detail).Style(small, s.TextAlign(s.Center), s.MaxWidth(340), s.LineHeight(1.35))
		if actions != nil {
			ui.Row().Style(s.Gap(8), s.Padding(10, 0, 0, 0)).Children(actions)
		}
	})
}

// spinner is a small spinner for work in a row or a bar.
func spinner(label string) {
	ui.Spinner().Style(s.Size(14)).Label(label)
}

// toolSpinner is a spinner in the place of a toolButton.
func toolSpinner(label string) {
	ui.Box().Style(center, s.Size(28), s.NoShrink(true)).Children(func() { spinner(label) })
}

// waiting fills a pane while what it shows loads.
func waiting(label string) {
	ui.Column().Style(grow, center, s.Gap(10), s.Padding(0, 0, barHeight, 0)).Children(func() {
		spinner(label)
		ui.Text(label).Style(small)
	})
}

var (
	listStyle    = s.Of(grow, s.Padding(0, 10, 10, 10), s.Gap(1))
	listRowStyle = s.Of(s.MinHeight(48), s.Justify(s.Center), s.Padding(6, 10), s.Gap(3), s.Radius(7))
)

// pageList is the look of a page's list: listRow draws the row chosen, whose
// color shows the focus in place of a ring.
func pageList[T any, K comparable](l *ui.ListElement[T, K], label string) *ui.ListElement[T, K] {
	l.SelectionColor(s.Transparent).Label(label).Style(listStyle).FocusRing(false)
	return l
}

// listRow is a row of a page's list. The one chosen is in the accent while
// the list has the keyboard in the active window, and gray otherwise: the
// list's own color for it would be a dark gray in an inactive window.
func listRow(r ui.ListRow, content func()) {
	ui.Column().Style(listRowStyle, s.When(r.Selected, s.Background(s.Palette.SurfacePressed)),
		onAccent(r, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))).Children(content)
}

// rowDetail is the second line of a list's row, in the first's color
// thinned on the accent.
func rowDetail(text string, r ui.ListRow) ui.Element {
	return ui.Text(text).Style(small, oneLine, onAccent(r, s.TextColor(s.Palette.AccentText.Alpha(0.8))))
}

// rowTag is a tag in a list's row.
func rowTag(text string, color s.Color, r ui.ListRow) ui.Element {
	return tag(text, color).Style(onAccent(r, tint(s.Palette.AccentText)))
}

// onAccent is attrs while a list's row shows on the accent.
func onAccent(r ui.ListRow, attrs ...s.Attr) s.Attr {
	active := ui.Current().WindowActive()
	return s.When(func() bool { return r.Focused() && active.Get() }, attrs...)
}
