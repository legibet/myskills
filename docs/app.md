# Desktop app

`app/` is a native app built with [mygo](https://github.com/egoist/mygo): native UI drawn by mygo (package `ui`), no webview. It gives what the TUI, bound to one project, can't: the overview and management of every place skills are enabled. It calls `core` only, and follows the same rules as the CLI and the TUI.

## Code

- mygo is pinned at the version in `go.mod`. Read its docs and source in the module cache (`docs/ui`, `ui`, `style`) rather than guessing an API.
- The view is retained: a view function runs once, and what it makes follows the signals its bindings read. State lives in signals of the model (`app` in `app.go`, and a struct per page), which only handlers and work posted to the main thread write.
- A read of the library and the places (`data.go`) is a value that never changes; the next read replaces it. Rows and sections are memos derived from it and compared by value (`derive`), so a read that changed nothing remakes nothing, and one that did remakes only what shows the change. Placement rows stay while their placement changes (`ui.ForStore`), so an open agents popover does too.
- The four pages are made once and stay, hidden while another shows, so each keeps its scroll offsets and its selection. A router would make them anew.
- Work runs in goroutines and comes back to the main thread through `a.c.Post`. A change goes through `start`, which marks what it works on busy until the read after it.
- `window.go` is the window around the pages and `app.go` the model and its work; then one file per page, and `placements.go` for the placement rows that Skills and Projects both show. The look (themes, type scale, controls) is defined once in `style.go`.
- Tests drive the window headless with `ui.Tester` over the real core in a temp home (clicks, menus, alerts, typing); skills.sh is an `httptest` server. Each also fails on what the tester reports of misused signals (read outside a binding, written by one, effects that follow none). `go tool mygo vet ./app` checks the same statically.

## Window

- One window: a sidebar with Skills, Projects, Find and Agents beside the page; `⌘1`–`⌘4` (`Ctrl+1`–`Ctrl+4` off macOS) choose a page and `⌘F` (`Ctrl+F`) focuses its search field and selects its query, so typing replaces it. A page opens as the pointer goes down on it, and opening it gives the keyboard to its list, or to Find's field. The title bar is hidden on every platform; the sidebar shows the window material where available and leaves its top clear for left-side window controls (`TitleBar.Left > 0`), showing the app icon and name whenever none sit there (Windows, Linux without left controls, and full screen).
- At the bottom of the sidebar, a clickable prompt appears while an app update is available or waiting for a relaunch. Off macOS, where a hidden title bar hides the native menu bar, a footer row shows the app version and opens the app menu (`Check for Updates…`, `About MySkills`, `Quit`).
- The Projects badge counts the places that need attention (outdated or modified copies, broken links).
- A page is a list beside a detail, with a divider that drags; Agents is one column. The list's bar, as tall as the title bar, names the page with a count line and holds the page's actions. The detail's bar holds the actions on what it shows: icon buttons with tooltips, then the primary action. Groups of rows are cards with hairline separators, and menus are native.
- The page chosen in the sidebar and the row chosen in a list are the same gray, with or without the keyboard, and what the pointer is over is a lighter one. Focus shows only when Tab moves it: a ring on the list, the accent on the sidebar's page. In an inactive window every accent fades to gray, as in native apps.
- Light and dark mode, and the accent, follow the system. Text sizes are steps from the system's body size times the desktop's text scale (GNOME's and Windows's text size), and controls and rows grow with their text.
- A path too long for its line is cut in the middle, so that its start and its end, which name the folder, both show. Descriptions are cut at their end.

## Data

The pages show what is read in the background: the library, the places (global, and every known project that still exists), the status of each, and the agents. It is read again when the app becomes active and after each change, and the pages keep showing the last read meanwhile. A project left with nothing enabled leaves the list, as in the CLI (`projects` in `storage.md`).

## Skills

- The list holds every library skill, filtered by a search field (name, description, source) and by `All`, `Enabled` (anywhere) or `Unused` (nowhere). A row shows the name (with its folder when names repeat, `library.md`), badges (`Invalid`, `Outdated`, `Modified`), the source label and where the skill is enabled (`Global, 2 projects`, `Not enabled`).
- The refresh icon in the list's bar updates the whole library in one click, regardless of the search or filter. The line under Skills shows progress, then the number of skills updated or that all are up to date. The result stays until the next batch or the app closes.
- The detail shows the name, description, source (a link to the repository page for git sources), library path and date added or last updated (`library.md`). Its bar has Reveal in Finder, Open SKILL.md and Remove from Library… as icon buttons, then `Update` for a skill with a source or `Refresh Copies` for a skill with outdated copies and no update source. Notes flag invalid skills and local edits.
- `Enabled in` has a row for Global, always, and one per project that has the skill, then `Enable in Project…`: a menu of the known projects that don't have it, and `Choose Folder…`, resolved as a project scope (`enabling.md`).
- Then SKILL.md: the optional frontmatter fields that are set and the rendered body, which is selectable and whose links open in the browser.
- `Update` is the TUI's `u`: check, update the library, then refresh the skill's outdated copies in every place, each step asking before it discards local changes. The button briefly shows the result, or a toast does if the button is no longer in view.
- `Update All Skills` checks and installs in one pass, then refreshes the outdated copies of the updated skills. It skips local edits and reports skips and failures together. Only individual updates offer to discard edits.

## Placement rows

A skill's `Enabled in` and a place's skill list on Projects share one row:

- The place (or, on Projects, the skill) with its state (`Outdated`, `Modified`) after the name, then `Refresh` for outdated copies, a mode menu (`Link`, `Copy`; `Mixed` shows as is), an agents popover with a check box per agent skill directory (agents sharing one are one item), and `Disable in <place>`. The controls wrap under the place when the pane is narrow.
- Global without the skill shows `Enable`, which links it for the default agents.
- An action that deletes copies (disabling, switching to links, unchecking an agent) asks first, naming them; for modified copies it says their changes are lost.

## Projects

- The list holds Global and the known projects, each with its name, path, number of skills, and a badge when one needs attention.
- The detail shows the place's name and path, Reveal in Finder (Show in Folder off macOS), `Add Skills…` (a searchable checklist of the library skills it doesn't have, a mode, and `Enable`), and `Refresh Copies` while some copies are outdated and unmodified.
- Then its skills as placement rows (the name opens the skill on Skills), its broken links with `Remove`, and the entries MySkills doesn't manage, listed and never touched.

## Find

- The search field takes a skills.sh query, `owner/repo`, a git URL or a folder path, beside `Choose Folder…`. It follows the TUI's Find rules: a search term is searched as it is typed; an explicit source is named under the field with `Fetch`, and is never fetched while typing; its skills replace the results. `Choose Folder…` fetches the chosen folder at once, which also covers paths with spaces that a typed source can't express.
- The results sit beside the preview of the selected one: SKILL.md from skills.sh for a search result, from the files for a fetched source. A row shows the name, source and installs (the description, for a fetched source), and `Add` or its state: `In Library`, `Added`, `Conflict` (the library has a skill of that name from another source), `Invalid`.
- Adding asks nothing, since the button says what it does and the preview where from, and it never enables. The preview of a skill in the library offers `Show in Skills`, where it can be enabled. A fetched folder also offers `Link Folder` (`--link` in `library.md`), which shows `Linked` once the library has it.
- While a new search runs, the last results stay, dimmed, and can't be added.
- A fetched checkout is removed when the query changes (once the adds from it are done) and on quit.

## Agents

Every agent with its project and global directories. A switch makes an agent a default; the last default stays on. `Add Agent…` adds a custom agent; core validates it, and what core refuses shows in the dialog, which stays open. A custom agent's `Remove…` asks first: its link placements are removed and its copies stay.

## Feedback and work

- A change shows in place. Errors open an alert naming what failed. Warnings (such as a failure to update the git exclude) show in a toast.
- A skill or a place takes one change at a time, and the change holds until the read after it completes, so no control ever shows the state from before the change; a switch or check box shows what it was set to meanwhile. Work running past 300 ms disables those controls with a spinner; sooner, the spinner would only flicker.
- Quitting cancels network work and waits for the changes in flight.
- The app's own updates are mygo's updater plugin, with a window of its own (`release.md`). `Check for Updates…` is in the app menu on macOS and in both the sidebar footer menu and Help (`Alt`/`F10`) elsewhere; off macOS, `About MySkills` opens an in-window dialog with the version and repository link. Background update findings and ready-to-relaunch installs surface in the sidebar footer on every platform.
