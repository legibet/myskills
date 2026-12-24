# Release

Releases are semver tags `vX.Y.Z`. `.github/workflows/release.yml` builds every pushed tag, the CLI with goreleaser (`.goreleaser.yaml`) and the desktop app with mygo (`app/mygo.json`), and publishes the GitHub release once all assets are built.

## Steps

1. Pick the version from the commits since the last tag: while 0.x, a minor bump for new features or changed behavior, a patch bump for fixes only.
2. Have the `## Unreleased` section of `CHANGELOG.md` say what changed for users since the last release: a short list in their terms, not the commit log. It becomes the release's notes on GitHub and in the app's update window. Push it to `main`.
3. Run `make release VERSION=x.y.z`. It refuses unless HEAD is a clean, pushed `main` whose Test run passed. It gives the section and `app/mygo.json` the version, commits them, tags the commit with the section as the message, and pushes.
4. The release is done when the Release run of the tag passed and `gh release view vX.Y.Z` lists its assets.

## Desktop app assets

The app's assets have mygo's names, with the version, which its updates and install scripts look for. The CLI's archives have names without it (`myskills_<os>_<arch>`), so `releases/latest/download/<name>` links to them keep working.

- `install.sh` (macOS and Linux) and `install.ps1` (Windows) install the latest version for the user. They are the README's way to install: `curl` sets no quarantine attribute, so macOS opens the app although it is signed ad hoc and not notarized, and on Linux the app can update itself, which it can't from a package.
- macOS: `myskills-<version>.dmg`, a universal build.
- Linux: `myskills_<version>_<arch>.deb`.
- Windows: `myskills-setup-<version>-<arch>.exe`, an unsigned installer that installs the app for the user. `install.ps1` runs it, checked against `SHA256SUMS`.
- Updates: a `.tar.gz` for each target, `.delta` files from the last versions, and the signed manifest `update-<target>.json`.

The icon is `app/icon`: the Icon Composer `AppIcon.icon` on macOS, `icon.png` elsewhere and in the update window.

## Updates of the desktop app

- mygo's updater plugin checks the latest GitHub release's manifest once a day and from `Check for Updates…`, and shows the notes of every version since the running one. The app installs only what is signed with the key of `updates.publicKey` in `app/mygo.json`.
- The private key is the repository's secret `MYGO_UPDATER_PRIVATE_KEY`. Keep a copy elsewhere: without it, installed apps can never be updated again. The release fails without the secret.
- Every release must have the app's manifests, since apps only look at the latest one.
- Keep the app's `slug` and `identifier`: updates replace files by the one and are signed for the other.
