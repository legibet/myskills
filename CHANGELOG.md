# Changelog

## Unreleased

- Desktop app: update all skills in one click; skills with local edits are skipped and any failures are reported together.
- Desktop app, TUI and CLI: show when each skill was added or last updated.
- Desktop app: on Linux and Windows, the sidebar shows the app's name and has a menu at the bottom for Check for Updates, About and Quit; on all platforms, the sidebar offers an app update when one is ready.
- Desktop app: on Linux, the app now works on GTK 4.6 and later, including Ubuntu 22.04 and Debian 12.
- Desktop app: Enable in Project… opens the folder chooser directly when every known project already has the skill.
- Skills with `allowed-tools` as a YAML list are now accepted.

## 0.5.0

- Desktop app: updates itself. It checks once a day, shows what is new and installs the update when you agree; `Check for Updates…` in the menu checks at once. 0.4.1 and earlier can't, so install this version once with the command in the README.
- Desktop app: one command installs it on macOS, Linux and Windows.
- Desktop app: rewritten on mygo 1.0, with a cleaner look. On Linux it now needs GTK 4.14 or later, as in Ubuntu 24.04 and Debian 13.
- Desktop app: disabling a skill removes only the copies that the confirmation lists.
- Desktop app: updating a skill works when its repository got unrelated commits since the check.
- Antigravity is no longer a separate built-in agent; it reads `.agents/skills`, the Universal agent's folder.

## 0.4.1

- Desktop app: ⌘F selects the search field's query, so typing replaces it.
- Desktop app: paths too long for their line are cut in the middle, so the folder at their end still shows.
- Desktop app: built with mygo 0.10.

## 0.4.0

- The TUI takes its colors from the terminal's color scheme, and its layout drops the cursor bar, the rules and the marks on rows that are off.
- Adding a skill by name from a repository that keeps a copy of it in each agent's folder now works, and such a repository lists each skill once, so `add --all` works too.
- A skill added from a local folder can no longer link to files outside its folder; add a collection whose skills share files with `--link`.
- Forgetting a project no longer drops the copy records of projects inside it.
- A relative symlink into the library now shows as not managed by MySkills.
- Find ignores skills.sh results that don't name a GitHub repository, and the TUI marks a result as a conflict when the library has its name from another source.
- TUI: removing a skill shows its warnings, such as a git exclude file that couldn't be updated, and lower markdown headings in a preview are no longer black.
- Desktop app: the Update button shows only for a skill that has a source to update from or copies behind the library.
- Desktop app: the confirmation before deleting copies lists every copy and marks the ones whose local changes will be lost.
- Desktop app: a failed read leaves the pages as they were, a removed skill no longer counts toward the Update badge, and the Add Skills dialog describes Global correctly.

## 0.3.0

- Adding a skill from a large repository is much faster: MySkills now downloads only the file list and the skills you add, not the whole repository (vercel/next.js: about 4 s instead of 12+ s and 55 MB).
- `check` and `update` download only the skills being checked.
- A network transfer that stalls now fails with an error instead of hanging.

## 0.2.1

- Desktop app: the chosen skill or place in a list shows in the accent color while the list has the keyboard.
- Desktop app: in an inactive window the accent fades to gray, as in native apps.
- Desktop app: SKILL.md alerts such as `> [!NOTE]` show as GitHub shows them.

## 0.2.0

- Adding a skill by name, from skills.sh or with `-s`, finds it at any depth in the repository.
- Skills with nested or non-string `metadata` entries are accepted.
- An invalid root SKILL.md reports its real error.
