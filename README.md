# Phelow

A ready-to-run macOS desktop for [Pi Roam](https://github.com/earendil-works/pi): it carries its own runtime, a calmer interface, and one settings window — no developer setup.

English | [简体中文](README.zh-CN.md)

[![Release](https://img.shields.io/github/v/release/phelow-works/phelow)](https://github.com/phelow-works/phelow/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Platform: macOS · Apple Silicon](https://img.shields.io/badge/platform-macOS%20%C2%B7%20Apple%20Silicon-lightgrey)

Phelow is a desktop distribution of Pi Roam, the open-source "one Pi per person" agent platform by Earendil Works. It is for people who want Pi Roam on their Mac without the developer setup: the app bundles its own complete runtime, so there is nothing to install on the machine and no terminal steps — open it and the service starts. On top of the unmodified upstream core, Phelow ships three things of its own: a calmer interface (Phelow Skin), a single settings window (Phelow Settings), and a first-run home page that walks through picking a model provider (Phelow Home). The shell is a small Go program built with [mygo](https://github.com/egoist/mygo); it never patches Pi Roam's source.

## Highlights

- **Self-contained runtime** — the app carries the official Node.js 26 binary, the upstream Pi Roam core, and the pi-env daemon inside `Phelow.app`. The service runs from the bundle, in place; nothing on your machine is used or required.
- **A calmer interface** — Phelow Skin drops the native title bar, lays content edge to edge, and keeps the persistent sidebar. It ships inside the app and is always on.
- **One settings window** — Phelow Settings gathers settings that upstream spreads across several places into a single dialog, grouped by task; the gear at the bottom left is the only entry.
- **A first run that ends at a working model** — Phelow Home's first-run screen walks through picking a model provider and session defaults; afterwards the same page is your home page.
- **Tray-resident** — closing the window only hides it. The menu-bar icon shows whether the background service is running, can relaunch it, and offers "launch at login".
- **Automatic updates** — releases are Ed25519-signed and served from GitHub Releases, with delta downloads when possible; an update that fails to start rolls back automatically.
- **Upstream untouched** — Pi Roam ships with zero source patches. Following a new upstream release is a repackage, not a merge.

## Screenshots

![Phelow's first run: picking a model provider](docs/screenshots/en-first-run.png)

| The coding start screen | The settings window |
|---|---|
| ![The coding start screen](docs/screenshots/en-start.png) | ![The settings window](docs/screenshots/en-settings.png) |

Captured from the app's runtime in a browser at 1440 × 900. In the app itself there is no native title bar: content fills the window and the traffic lights float on the page.

## Install

You need a Mac with Apple Silicon, on macOS 26.2 or later (the interface uses WebKit APIs that shipped in that release — the same constraint as upstream's own macOS shell).

1. Download the DMG (named `phelow-<version>-arm64.dmg`) from the [Releases](https://github.com/phelow-works/phelow/releases/latest) page.
2. Open the DMG and drag **Phelow** into **Applications**.
3. Launch Phelow from Applications.

The app is ad-hoc signed and not notarized yet, so macOS blocks the first launch. Approve it once: after the blocked launch, open **System Settings → Privacy & Security** and click **Open Anyway** (on older macOS versions, right-clicking Phelow in Finder and choosing **Open** also works). After that it opens normally.

Do not run it from the mounted DMG: the app runs its bundled runtime in place and checks where it lives — from a read-only volume it stops and asks to be moved into Applications first.

## Getting started

- The first launch starts the bundled service and shows the first run: pick a model provider, review the session defaults, and you land in the coding app. From then on, that same page is the home page.
- The app lives in the menu bar. Left-click the tray icon to show the window (and start the service if it is stopped); right-click for the menu: show the window, sign in again, start/stop the service, launch at login, check for updates, quit.
- Closing the window (⌘W or the red button) only hides it; the service keeps running.
- Quitting (⌘Q or the tray menu) asks whether to stop the background service too, and remembers your answer for next time.

## How it works

Phelow.app is a small Go shell (built with [mygo](https://github.com/egoist/mygo), rendered by the system WKWebView) around a bundled runtime. At launch the shell finds the runtime inside the app bundle, warms the bundled Node binary once, and starts the Pi Roam server under it — `node .../pi-roam.js --pi phelow start`, run from your home directory in your login shell's environment. It runs in its own process group and Pi Roam forks a supervisor, so the service outlives the shell. The shell then opens a one-time owner sign-in link into the server's web UI; the same webview shows the shell's own splash pages while the service boots, and a failure screen if a step fails — a one-line reason with **Retry** and **Open Log** buttons. The shell log is at `~/Library/Application Support/Phelow/logs/phelow-shell-mygo.log`.

The shell manages the Pi named `phelow` and probes its port every 10 seconds; the tray icon reflects the result (filled dot = running, hollow = stopped), and an external `stop` is picked up the same way. The web pages get almost nothing from the shell: the only bound capability is the native folder picker (a read-only `NSOpenPanel`); shell control such as quit or stop is never exposed to the page.

**Built-in plugins.** Three Phelow plugins ship inside the runtime: `phelow.skin` (the interface), `phelow.home` (first run and home page), and `phelow.settings` (the settings dialog). Upstream treats each folder under its built-in plugins directory as a plugin; the copy happens at payload assembly time. At that same step, upstream's own `home` and `onboarding` plugin sources are left out and replaced by `phelow.home` — their compiled contracts stay, because upstream's translations plugin imports them. `phelow.home` keeps upstream home's identity: its manifest name is `pi.home`, its app is `pi.home.app`, and it takes the `plugins/home` folder, so third-party plugins that require `pi.home`, import its contract, or contribute `homePart` tiles keep working unchanged. That is the only content-level substitution; no upstream source file is patched. The skin is locked on: before each start the shell writes `plugins.on: ["phelow.skin"]` into the Pi's own `pi.json` — upstream's file lock — so its switch is greyed out on the plugins page. None of the built-ins has an uninstall entry, because uninstalling only exists for installable plugin sources.

**What's bundled**, assembled by `scripts/assemble-payload.sh` into `Phelow.app/Contents/Resources/runtime/`:

| Content | What it is |
|---|---|
| `node/bin/node` | The official Node.js 26 binary (the version upstream pins for Pi Roam), checksum-verified at assembly |
| `pi-roam/node_modules/` | The Pi Roam core (`@earendil-works/pi-roam`) and its dependencies |
| `pi-roam/node_modules/@earendil-works/pi-env/bin/` | The pi-env daemon for Apple Silicon: the helper Pi Roam runs on a machine it works on — this Mac, or another Mac of the same kind over SSH. Other platforms' daemons are left out of the bundle on purpose |
| `pi-roam/node_modules/@earendil-works/pi-roam/plugins/` | Upstream's built-in plugins plus Phelow Skin, Phelow Home, Phelow Settings |
| `build.json`, `manifest.json` | Which upstream build this payload was assembled from |

**Where data lives** — Phelow follows Pi Roam's own layout; the shell keeps almost nothing of its own:

| Path | What |
|---|---|
| `~/Library/Application Support/Pi/pis/phelow/` | This Pi's data: sessions, projects. The app menu can open this folder in Finder |
| `~/.config/pi/server/phelow/pi.json` | The Pi's own config; the shell's plugin lock writes here |
| `~/Library/Application Support/Phelow/` | The shell's own files: `logs/phelow-shell-mygo.log`, the quit-behavior memory |

Code map:

| File | Role |
|---|---|
| `mygo/main.go` | The shell: window and tray, the boot state machine, quit flow, login item |
| `mygo/runtime.go` | Finds the runtime, checks its location, warms Node, runs the start/stop/status/link contract |
| `mygo/parse.go` | Parses Pi Roam's output: port, one-time owner link, log paths |
| `mygo/pluginlock.go` | Writes the plugin lock (`plugins.on`) before every start |
| `mygo/shellbridge.go` | The single bound method: the native folder picker |
| `mygo/updates.go` | Update checks and the in-app install flow |
| `mygo/traystate.go` | Tray state machine: running / stopped / probing |
| `mygo/shell/` | Splash, failure and standby pages shown in the shell's own window |
| `mygo/icons/` | App and tray icons (`make.sh` regenerates them) |
| `mygo/mygo.config.ts` | Packaging config: app name, identifier, version, update feed |

## Development

Prerequisites — what the scripts actually check:

| Requirement | Notes |
|---|---|
| Node.js v26.15.1 | Pinned; the scripts put it first on the PATH and refuse any other version |
| Go ≥ 1.27.3 | For the shell (see `mygo/go.mod`) |
| jq and rsync | Payload assembly and plugin copying |
| mygo CLI | `go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.17`; the version in `mygo/go.mod` is the reference |
| Upstream checkout | `git clone https://github.com/earendil-works/pi` (default `~/code/projects/pi-roam`, override with `PHELOW_UPSTREAM`). It is a build input only and is never modified |
| pi-env daemons | The checkout needs the daemons in its `packages/env/bin/`, built the upstream way |
| Plugin repositories | The three built-ins, default `~/code/projects/pi-roam-plugins/<name>` (`PHELOW_SKIN`, `PHELOW_HOME`, `PHELOW_SETTINGS` override) |

Build the app in one command:

```sh
scripts/build-mac.sh              # assembles payload/ if missing, builds Phelow.app + DMG
scripts/build-mac.sh --scratch    # required when the app in mygo/build/ is currently running
```

The `.app` and a `Phelow-<version>.dmg` land on the Desktop by default (`--out` changes that). The version comes only from `mygo/mygo.config.ts`.

Lower-level steps, if you want them separately:

```sh
scripts/build-pieces.sh                     # upstream packaging → pieces/<date>/
PHELOW_FORCE=1 scripts/build-pieces.sh      # rebuild into an existing pieces/<date>/
scripts/assemble-payload.sh pieces/<date>   # verify + assemble payload/, install the built-ins
```

Run the shell in development, and test it:

```sh
cd mygo
go run .              # uses the repo's payload/, attaches to the Pi named phelow
go test ./...
go vet ./... && gofmt -l .
```

`go run` picks up the environment overrides documented in [LAUNCH.md](LAUNCH.md): `PI_NAME` (attach to a different Pi — use `test-…` in tests), `PHELOW_PAYLOAD` (runtime source), `HOME` (data and log root).

During plugin development, sync a built-in's workspace into the payload:

```sh
scripts/sync-plugin.sh phelow.skin    # or phelow.home, phelow.settings, or --all
```

Manage the service without the shell:

```sh
PI_NAME=<name> HOME=<home> scripts/phelow.sh start|stop|status|link
```

`start` is idempotent; `link` prints a fresh one-time owner sign-in link. Without `PI_NAME` and `HOME`, `stop` stops the real `phelow` Pi — always set them explicitly.

The release flow, in one paragraph: bump the version in `mygo/mygo.config.ts` (minor for shell features, patch for a pure upstream follow) and add a matching `## [x.y.z] - date` section to `CHANGELOG.md` — the updater reads it as release notes. `scripts/release.sh` syncs the built-in plugins, builds, and produces the signed archive, deltas, and update manifest into `feed/` (`--from-upstream` starts from an upstream pull; `--scratch` builds in a clone when the built app is running). `scripts/publish-release.sh` publishes the GitHub Release the app updates from. Update signing keys come from `mygo keygen` and never enter the repository.

Project layout:

| Path | What |
|---|---|
| `mygo/` | The shell (Go) |
| `scripts/` | The release pipeline and helpers |
| `payload/` | The assembled runtime (build output, not in git) |
| `pieces/` | Per-day upstream packaging output (build input, not in git) |
| `feed/` | Staged update archives and manifests (not in git) |
| `docs/plan.md` | Architecture and decision records |
| `LAUNCH.md` | Build and run manual |
| `CHANGELOG.md` | Version history |

## Design notes

[docs/plan.md](docs/plan.md) is the project's source of truth: the architecture, every numbered decision with its reasoning, and the findings from actually running each milestone. [LAUNCH.md](LAUNCH.md) is the operating manual for building and running on a machine, and [CHANGELOG.md](CHANGELOG.md) records what changed and why. This README deliberately does not duplicate them.

## Status

- Works today: the full app on macOS (Apple Silicon) — bundled runtime, tray residency, first run, settings window, and automatic Ed25519-signed updates with deltas from GitHub Releases.
- Not done yet: Developer ID signing and notarization — that is why macOS asks you to approve the first launch.
- Windows and Linux: the shell is plain Go and the assembly pipeline is parameterized by platform, but nothing is built, shipped, or tested for them. "Planned" is the most we claim.

## FAQ

**macOS refuses to open Phelow. Is it broken?**
No. The app is ad-hoc signed and not notarized, so Gatekeeper blocks the first launch of any app Apple has not vetted. Approve it once in System Settings → Privacy & Security ("Open Anyway"), then open it again.

**Phelow is already in Applications, but it still says "Please drag Phelow into the Applications folder"?**
That was a bug in 0.15.7 and earlier: the shell mistook macOS's download quarantine flag for a bad install. 0.15.8 fixes it. Wait for "Restart to finish updating to v0.15.8" in the tray menu and click it, or run `xattr -dr com.apple.quarantine /Applications/Phelow.app` in Terminal and open Phelow again.

**Do I need to install Node.js?**
No — that is the point of the bundled runtime. The app carries the exact Node version Pi Roam requires and never uses one from your PATH.

**Does Phelow modify Pi Roam?**
Not its source. The payload is built from a pristine upstream checkout; the only content-level substitution happens at assembly, where upstream's `home` and `onboarding` plugin sources are left out and `phelow.home` takes their place under upstream home's `pi.home` identity (their compiled contracts are kept, because upstream imports them).

**Can I disable or uninstall the built-in plugins?**
No. They ship inside the runtime, and the shell re-locks the skin on at every start by writing `plugins.on` in the Pi's `pi.json` — upstream's own lock mechanism. If you want stock Pi Roam, run upstream's own distribution.

**Where is my data, and how do I start over?**
Sessions and projects live in `~/Library/Application Support/Pi/pis/phelow/`, Pi Roam's own layout. To reset: stop the service from the tray menu, delete that folder (and `~/.config/pi/server/phelow/` if you want the config gone too), then start Phelow again.

## Contributing

Issues and pull requests in English, please — find us on GitHub at [phelow-works](https://github.com/phelow-works). Bug reports that attach the shell log (`~/Library/Application Support/Phelow/logs/phelow-shell-mygo.log`) are the most useful ones.

## License

MIT — see [LICENSE](LICENSE). Bundles Pi Roam (MIT, © Earendil Inc.), its pi-env daemon, and Node.js (MIT). The Phelow name and branding belong to this project.

## Acknowledgements

- [Pi](https://github.com/earendil-works/pi) and Pi Roam, by Earendil Works — the platform Phelow distributes.
- [mygo](https://github.com/egoist/mygo) — the Go desktop shell Phelow is built with.
- Phelow Skin, Phelow Home, Phelow Settings — the sibling plugins that provide the interface, the first run and home page, and the settings window.
