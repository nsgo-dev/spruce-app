<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/banner/en-dark.webp">
    <source media="(prefers-color-scheme: light)" srcset=".github/banner/en-light.webp">
    <img alt="Spruce — Know what you can delete, before you delete it." src=".github/banner/en-light.webp" width="100%">
  </picture>
</p>

<p align="center">
  <strong>English</strong> |
  <a href="docs/readme/README.zh-CN.md">简体中文</a> |
  <a href="docs/readme/README.zh-TW.md">繁體中文</a> |
  <a href="docs/readme/README.ja.md">日本語</a> |
  <a href="docs/readme/README.ko.md">한국어</a>
</p>

<p align="center">
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml"><img alt="Release" src="https://github.com/nsgo-dev/spruce-app/actions/workflows/release.yml/badge.svg"></a>
  <a href="https://github.com/nsgo-dev/spruce-app/releases"><img alt="Latest release" src="https://img.shields.io/github/v/release/nsgo-dev/spruce-app?sort=semver"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/nsgo-dev/spruce-app"></a>
  <a href="#platforms"><img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows-lightgrey"></a>
</p>

<p align="center">
  A desktop disk cleaner and system maintenance app for macOS and Windows, written in Go on <a href="https://github.com/nsgo-dev/nsgo">NSGo</a>. Website: <a href="https://spruce.yldm.ai">spruce.yldm.ai</a>.
</p>

<p align="center">
  <img src="docs/assets/overview-ready.png" alt="Spruce overview showing reclaimable space and recommendation cards">
</p>

The app and its command line are in English, Simplified Chinese, Traditional Chinese, Japanese and Korean. They follow the system language unless you choose one in Settings → General.

## Features

- **Overview and recommendations.** Checks system junk, developer files and installers automatically on launch and in the background, presenting actionable cards with reasons and consequences instead of raw checkboxes.
- **Undo and history (macOS).** Trash moves can be undone immediately from the toast or put back from History, a whole run or single items, within 30 days without overwriting existing files.
- **Space Lens and growth tracking.** Visualizes any folder as a treemap with a largest-files list, and records daily size snapshots for 90 days to show 24-hour, 7-day and 30-day growth. With [Claude Code](https://claude.com/claude-code), [Codex](https://github.com/openai/codex) or Antigravity CLI installed, ask it what an unfamiliar folder is. The path, type, size and date shown are sent when you press the button, never what is inside files.
- **Developer cleanup.** Detects idle project build outputs (Node, Rust, Maven, Gradle, Python, .NET, SwiftPM, Flutter and more) with Git state checks, and runs native cleanup commands for tool caches such as Xcode, Homebrew, npm and Cargo.
- **System junk and uninstall.** Cleans app/browser caches, logs and crash reports without touching cookies or logins. Uninstalls apps with selectable leftovers, and on macOS asks a running app to quit first (Trash on macOS; native uninstaller plus Recycle Bin leftovers on Windows).
- **Maintenance and health.** Runs platform maintenance tasks (DNS flush, icon/thumbnail caches, Spotlight or Windows Search checks) and monitors CPU, memory, GPU, disk, network, battery, temperatures and running processes. Search and group processes, inspect their history and connections, or confirm a quit or force quit for one of your own processes.
- **Menu bar (macOS).** CPU shows as a live chart and memory as a ring; click one for the last four minutes and its busiest apps. Add GPU, disk, network, temperature or battery, or turn on the Spruce icon for an overview of all of them, free space, checks and automatic cleanup.
- **Automatic rules (macOS).** Four opt-in rules move aged caches, installed installers, idle Git-clean build outputs and stale incomplete downloads to the Trash.
- **Command line.** Run scans, recommendations, dry-run or confirmed cleans, history and restore from the same executable; see [Command line](#command-line).

## Safety

- **Read-only background checks.** Background scans never delete, run commands or prompt for permissions; they run under power, thermal and CPU guards and can be disabled in Settings.
- **Explicit consequences.** Permanent deletion, tool commands and emptying the Trash always ask for confirmation and are clearly labeled on each card.
- **Last-moment verification.** Every item is re-checked right before removal; changed, in-use or newly modified Git projects are skipped.
- **Strict scope and protected paths.** Spruce never follows symlinks out of scope, honors exclusions, and never permanently deletes inside system folders, keychains, cloud drives, Mail, Messages, `~/.ssh`, Desktop, Documents or Pictures.
- **Local-only data.** No account is required; all settings, history and snapshots stay on your computer in user-only files (see [ARCHITECTURE.md](ARCHITECTURE.md#data-and-state)).

## Platforms

Spruce supports macOS (Apple silicon and Intel) and Windows (x64 and arm64). Linux x64 and arm64 provide the monitor only, built from source with `make build TARGET=linux_x64` or `linux_arm64`. Hardware counters depend on drivers and permissions. Per-app energy and network rates, connection traffic and latency are available on supported Macs. Only an explicit hostname lookup sends an address to the system DNS resolver.

Windows currently omits features that rely on unattended or reversible macOS flows:

- closing the window quits Spruce, and with it background checks and low-space alerts, unless you turn on staying in the notification area in Settings;
- Recycle Bin moves require confirmation and have no in-app undo or `spruce restore`;
- no automatic cleaning rules or weekly summary.

## Install

Download packages from [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) or [spruce.yldm.ai](https://spruce.yldm.ai):

- **macOS:** `spruce-<version>-macos-arm64.dmg` (Apple silicon) or `spruce-<version>-macos-x64.dmg` (Intel), signed with a Developer ID and notarized by Apple. Drag Spruce to Applications.
- **Windows:** `spruce-<version>-windows-x64-setup.exe` or `spruce-<version>-windows-arm64-setup.exe` (per-user installer, code-signed; SmartScreen may still ask about a new version, then choose More info -> Run anyway).
- **Linux** The monitor is available for x64 and arm64 on [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases) as an AppImage, Debian package (`.deb`) or Arch package (`.pkg.tar.gz`).

Or install via the release script, which verifies `.sha256` before installing. On macOS:

```sh
curl -fsSL https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.sh | sh
```

On Windows (PowerShell):

```powershell
irm https://github.com/nsgo-dev/spruce-app/releases/latest/download/install.ps1 | iex
```

Each release includes `checksums.txt`. Spruce checks for updates once a day, which Settings → About turns off, and installs one only when you ask; you can also re-run the installer or download the new release. A check asks GitHub for the latest release and sends nothing about your disk. Full Disk Access on macOS is optional and only needed for Safari/Mail/Messages database optimization, reading the Trash, some app leftovers and container size snapshots.

## Command line

Invoke the same executable: `Spruce.app/Contents/MacOS/Spruce <command>` on macOS, or `Spruce.com <command>` on Windows, which waits in the console for `Spruce.exe`. Only `clean --yes` and `restore --yes` modify files.

| Command | Description |
| --- | --- |
| `scan [--source system-junk\|dev-junk\|installers]... [--json]` | Check sources and list categories with sizes and item counts |
| `recommendations [--json]` (or `list`) | List recommendation cards with ID, title, size, action and reason |
| `clean [<id>...] [--category <src:cat>]... [--source <id>]... [--older-than 12h\|30d\|2w] [--yes \| --dry-run] [--json]` | Print the clean plan; remove items only with `--yes` |
| `projects [--json]` | List scanned developer projects with build output size and Git state |
| `history [--limit 20] [--json]` | List recent runs and whether they can be restored |
| `restore <run-id> [--yes] [--json]` | macOS only: inspect or restore items moved to the Trash (`--yes` applies) |
| `help [<command>]`, `version` | Show help or version |

Pass `--json` (all commands except `help`) for a single JSON object on stdout with logs on stderr. Exit codes: `0` success, `1` failure, `2` usage error, `3` partial completion, `4` busy (another clean is running), `130` interrupted.

The CLI shares a clean lock with the app, stops cleanly on Ctrl+C/SIGTERM/SIGHUP, and refuses to run as root on macOS. On macOS, grant Full Disk Access to your terminal for complete scans; on Windows, set UTF-8 output encoding in PowerShell before piping.

## Development

Requires Go 1.27.5 or later (`nsgo` is managed as a Go tool dependency in `apps/spruce/go.mod`).

```sh
git clone https://github.com/nsgo-dev/spruce-app.git
cd spruce-app
make dev    # run the app and rebuild on changes
make test   # go test ./apps/spruce/...
make build  # build for this platform (set TARGET=windows_x64 etc. to cross-build)
make check  # run the full CI acceptance suite (apps/spruce/scripts/check.sh)
```

On Windows without `make`, run `go tool nsgo build -target windows_x64 apps/spruce` from the repository root. Read [ARCHITECTURE.md](ARCHITECTURE.md) for the code map, invariants and verification details, and [AGENTS.md](AGENTS.md) for contributor and Agent rules. Release history is published on [GitHub Releases](https://github.com/nsgo-dev/spruce-app/releases).

## License

[MIT](LICENSE). Bundled Inter fonts are licensed under the SIL Open Font License 1.1 ([Inter-LICENSE.txt](apps/spruce/resources/fonts/Inter-LICENSE.txt)). Third-party library licenses and notices are listed in-app under Settings → About → Open source licenses and ship in `THIRD_PARTY_NOTICES.txt` inside each package.
