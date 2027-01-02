# Spruce architecture

Spruce is a Go desktop disk cleaner and system maintenance application for macOS and Windows built on [NSGo](https://github.com/nsgo-dev/nsgo). On these platforms one executable serves three modes, the GUI app, the CLI, and an elevated child process for admin maintenance tasks. The Linux executable shares the monitor pages and samplers only. It excludes cleaners, the CLI and elevation. The repository also contains the static product site under `apps/site/`.

## Code map

| Path | Responsibility |
| --- | --- |
| `apps/spruce/main.go`, `wire.go` | Startup mode dispatch, single-instance lock, and dependency wiring between engine, controllers and UI |
| `apps/spruce/internal/engine/` | Headless scanning, cleaning, uninstall, maintenance, health, space analysis, growth snapshots, undo ledger, history and settings |
| `apps/spruce/internal/app/` | Application controllers coordinating engine operations, activity locking, read gates and history recording |
| `apps/spruce/internal/cli/` | Command-line interface, JSON output and exit codes over the shared engine |
| `apps/spruce/internal/host/` | OS integration: data directory, single-instance lock/socket, login item, Full Disk Access check, folder read gate and log file |
| `apps/spruce/internal/engmsg/` | Words of the messages the engine and the controllers return, in every language |
| `apps/spruce/internal/ui/` | NSGo window shell, menus, menu bar and notification area, notifications, update checks, pages, shared design system (`kit`) and app stores |
| `apps/spruce/scripts/` | Local acceptance check (`check.sh`) |
| `apps/site/` | Product website source and build configuration |
| `docs/assets/` | Shared app icon and screenshots referenced by READMEs and the website |
| `docs/readme/` | README translations |
| `design/` | Scenra designs of the app window and menu bar |
| `.github/` | CI, packaging, site deploy and release automation workflows and scripts |

## Boundaries

- **Engine stays UI-free.** `internal/engine/` never imports `internal/ui/` or NSGo view packages, so both the CLI and headless tests run directly against it.
- **Engine and controllers return messages, not sentences.** They name a message and its arguments (`internal/engine/msg`); the window and the CLI write it in the language in use, so text already shown follows a language change. `--json` stays in Simplified Chinese because scripts read it. History keeps each message with its Simplified Chinese text, so older versions and later changes of wording can still read it.
- **Each package owns its words.** A `locales/` folder beside the package holds one file per language, and `nsgo i18n` generates typed functions from it; a test fails when a language lacks a message, which would otherwise show in English. Text about permanent deletion must never read weaker in one language than in another; the confirmations of every card are kept per language in `ui/pages/overview/testdata/`.
- **Single binary, three launch modes.** `main.go` routes `os.Args[1:]` in strict order: elevated maintenance child first, CLI subcommands (or command-like typos) second, GUI app last.
- **AI explains, never decides.** Space Lens can ask a command line tool the user installed what an item is (`internal/engine/askai`): only on a click, with the details the dialog shows, the system and the language, and never the item's content; Codex adds the user's own global `AGENTS.md`. A folder name can carry instructions or the mention of a file, so the tool runs without means to run commands or read files and gets the name escaped. Its answer never reaches selection, rules or removal checks.
- **Separate scanner instances per consumer.** Each cleaner scanner caches its last scan for a subsequent clean, so foreground Overview, background Overview and individual pages each hold their own scanner instance.
- **Read-only background checks with a read gate.** Background scans never delete, run external cleanup commands or trigger macOS folder permission prompts; they only enter prompting folders after a user-initiated scan has entered them or Full Disk Access is granted.
- **Cross-process clean serialization.** The GUI app and CLI share `clean.lock` through `schedule.Activity`; if the lock cannot be opened, cleaning is refused rather than running unlocked.
- **Re-check before deletion and protected roots.** Items are re-validated right before removal (changed, in-use or newly dirty Git projects are skipped), symlinks are never followed out of scope, and protected user/system paths may only move to the Trash.
- **No root CLI execution.** On macOS, the CLI refuses to run as root (`sudo`) so it never writes root-owned files into the user's data folder or bypasses the user's Trash.
- **Existing release changelog stream.** `.github/workflows/release.yml` generates release notes into `apps/spruce/CHANGELOG.md` from Conventional Commits; keep that file and its heading format intact unless the release workflow changes.

## Core flows

**Monitoring.** All monitor pages share a bounded, in-memory history: two minutes of full samples and an hour of chart figures. Each consumer states which details it needs (processes, sensors, the GPU), and a sample reads only what someone asked for, so the figures beside every page stay cheap. Sampling stops while the window is out of sight, apart from what the menu bar and the CPU alert need. Connection details and sleep requests are queried on demand. Address lookups require an explicit click. The inspector targets one process by PID, start time and executable. Only a confirmed foreground request can reach `procaction`, which checks ownership and identity again without elevation. Background alerts remain passive.

**Startup and mode dispatch.** `main.go` inspects arguments before initializing NSGo. An elevated child executes only allowlisted admin maintenance task IDs and exits. A CLI invocation skips the single-instance lock, wires only the engine via `wireEngine`, and runs against `clean.lock`. A GUI launch acquires the single-instance lock (signaling an existing instance to focus if present; on Windows NSGo itself hands a second launch to the first), wires controllers and UI via `wire`, and starts background goroutines for crash recovery, health monitoring, settings propagation and scheduled Overview checks.

**Overview checks and automatic rules.** On launch, Overview renders `overview-cache.json` for display only while running a fresh check. Scheduled background checks run under power, thermal and CPU guards. On macOS, enabled automatic rules execute after a background check, only move items to the Trash, skip items previously restored by the user, and record every run in history.

**Cleaning, undo and crash recovery.** Every clean acquires `schedule.Activity`, journals progress into `undo/`, re-checks each target and appends a run record to `history.jsonl`. On macOS, Trash moves support immediate undo and 30-day restore without overwriting existing paths. If a clean is interrupted by quit, crash or signal, `RecoverInterrupted` reconciles the journal into history on the next start.

**Leaving.** The window's close button, the menus, the system and an update all pass one quit gate in `internal/ui/shell`, which asks during a clean and leaves only after its current item is done or a time limit passes. Closing the window keeps the app running when it has a menu bar or notification area icon and the user chose so.

**Updates.** Releases carry a manifest signed with the organization's key; the app checks it with the public key in `nsgo.yaml` through NSGo's updater. The app asks for it once a day until the user turns that off, except the Linux monitor, which has no settings; nothing is downloaded or installed until the user asks or turns it on. The manifest keeps earlier releases with their notes, so a user several versions behind reads each. An update waits for a running clean, including one from the command line.

**Troubleshooting.** The log goes to the system's log folder, never into the data folder. After an unexpected exit the next start offers the crash report. Crash reports and the diagnostics export stay on the computer until the user sends them, and the export writes the home folder as `~`.

**Elevated maintenance.** Admin tasks relaunch the same executable with the elevation flag via `elevate.ProcessElevator`. The parent passes only allowlisted task IDs and collects structured results, asking for administrator rights at most once per run.

## Data and state

Persistent state lives in `~/Library/Application Support/Spruce` on macOS and `%AppData%\Spruce` on Windows. Directories use mode `0700` and files use `0600`; writes replace files atomically or append JSON lines so crashes leave no partial files, and corrupt or incompatible files are ignored and replaced on next save. Settings hold the exclusions, so a corrupt settings file is copied beside itself first and the user is told, and one that cannot be read is never replaced.

| Path | Purpose | Primary writer |
| --- | --- | --- |
| `settings.json` | User settings and exclusions | `internal/engine/settings` |
| `history.jsonl` | Append-only operation log (capped) | `internal/engine/history` |
| `overview-cache.json` | Last Overview check for startup display only | `internal/engine/scancache` |
| `undo/` | Trash move records, active clean journal and restored-item list | `internal/engine/undo` |
| `growth/` | Daily folder size snapshots | `internal/engine/growth` |
| `background.json` | Last rule runs, weekly summary and low-space alert state | `internal/engine/schedule` |
| `folder-access.json` | Prompting folders previously read by user-started checks | `internal/host/folderaccess` |
| `clean.lock` | Cross-process lock shared by app and CLI | `internal/host/instance` via `schedule.Activity` |
| `instance.lock`, `instance.sock` | Single-instance lock and window-focus IPC socket | `internal/host/instance` |
| `window.json`, `app-icons/` | Saved window frame and cached app icons | `internal/ui/shell`, `internal/engine/uninstall` |

Clearing history in the app also removes undo records (preserving the restored-item list), the overview cache and growth snapshots.

## Verification

- **Automated suite (`make check`).** Runs `apps/spruce/scripts/check.sh`: `gofmt`, `CGO_ENABLED=0` `go vet`/`go build` (darwin/windows and the Linux monitor, arm64/amd64), `go test -race`, `golangci-lint`, headless `nsgo test` and `nsgo check`. It takes the parts to run as arguments; CI runs them side by side, the static ones on Linux, the tests with the race detector on Apple silicon and every test without it on Intel.
- **Window screenshot tests.** `go tool nsgo test -target macos apps/spruce` renders each page from fixture data in a real macOS window and writes screenshots under `apps/spruce/.nsgo/test/screenshots/<target>`.
- **Manual bundle checks.** `nsgo dev` and `nsgo test` sign ad hoc and run from the terminal, so identity-dependent behaviors (Full Disk Access, login item, elevated maintenance) must be verified in a bundle produced by `make build`.
