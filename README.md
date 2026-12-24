# MySkills

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/myskills)

MySkills is a command line tool and desktop app that manages agent skills in a private library and enables them per project or globally.

- **Library**: Skills are stored in `~/.myskills/skills` and can be added from GitHub, any git remote, a local folder or [skills.sh](https://skills.sh).
- **Link** (default): Linking a skill creates a personal symlink into the library. In a git project, MySkills excludes the link via `.git/info/exclude`.
- **Copy**: Copying a skill writes the skill files into the project to be committed. MySkills records each copy, so it can tell when the library has changed (`outdated`) or the copy was edited (`modified`).
- **Agents**: Built-in agents are Universal (`.agents/skills`, read by Codex, Cursor, Gemini CLI, Antigravity and others) and Claude Code (`.claude/skills`). You can also add custom agents.

![The MySkills desktop app](docs/screenshot.png)

The desktop app is built with [MyGo](https://github.com/egoist/mygo).

## Install

### Desktop app

**macOS and Linux**:

```sh
curl -fsSL https://github.com/legibet/myskills/releases/latest/download/install.sh | sh
```

**Windows** (PowerShell):

```powershell
irm https://github.com/legibet/myskills/releases/latest/download/install.ps1 | iex
```

This installs the latest version for your user, without root or administrator rights. The app then checks for updates once a day and installs them when you agree. On Linux it needs GTK 4.14 or later, as in Ubuntu 24.04 and Debian 13.

<details>
<summary>Install by hand</summary>

Download the file for your system from the [latest release](https://github.com/legibet/myskills/releases/latest).

- **macOS**: Open `myskills-<version>.dmg` and drag MySkills to Applications. The app is not notarized, so clear the quarantine attribute before opening it:

  ```sh
  xattr -dr com.apple.quarantine /Applications/MySkills.app
  ```

- **Windows**: Run `myskills-setup-<version>-<arch>.exe`. The installer is not signed, so if SmartScreen blocks it, click **More info**, then **Run anyway**.
- **Debian and Ubuntu**: Run `sudo apt install ./myskills_<version>_<arch>.deb`. The app doesn't update itself when installed this way; install the next version's package instead.

</details>

### Command line

The `myskills` command is separate from the desktop app. Download the archive for your platform and put `myskills` on your `PATH`:

```sh
curl -fsSL https://github.com/legibet/myskills/releases/latest/download/myskills_darwin_arm64.tar.gz | tar -xz myskills
sudo mv myskills /usr/local/bin/
```

On Windows, download `myskills_windows_<arch>.zip` and put `myskills.exe` on your `PATH`.

Or install from source with Go 1.27 or later:

```sh
go install github.com/legibet/myskills@latest
```

## CLI usage

```sh
myskills                      # interactive terminal app: browse, enable, find and add skills
myskills find pdf             # search skills.sh
myskills add anthropics/skills -s pdf
myskills enable pdf           # link into the current project
myskills enable pdf --copy    # or copy to commit with the project
myskills enable -g pdf        # or enable globally
myskills status               # show what is enabled here and globally
myskills update               # update library skills and refresh their copies
```

`myskills --help` and `myskills <command> --help` describe every command and flag. In the interactive terminal app, `?` shows all keys.

## Files

| Path                      | Contents                                          |
| ------------------------- | ------------------------------------------------- |
| `~/.myskills/skills/`     | the skill library                                 |
| `~/.myskills/config.json` | default agents and custom agents                  |
| `~/.myskills/lock.json`   | skill sources, recorded copies and known projects |

Set `MYSKILLS_HOME` to use another location.

## Development

```sh
make build                 # ./myskills
make app                   # the desktop app in dist/app
make test                  # go test -race ./...
make lint                  # go vet, mygo vet, golangci-lint
make release VERSION=x.y.z # tag a release; GitHub Actions builds and publishes it
```

## License

[MIT](LICENSE)
