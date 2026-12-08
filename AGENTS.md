# Spruce

Spruce is a Go desktop disk cleaner and system maintenance application for macOS and Windows built on NSGo. Read [ARCHITECTURE.md](ARCHITECTURE.md) before changing code.

## Principles

- Keep `apps/spruce/internal/engine/` free of UI and NSGo view dependencies so the CLI and headless tests share it directly.
- Never weaken safety invariants: background checks remain read-only and never prompt for folder access, items are re-checked right before removal, protected paths are never permanently deleted, and automatic rules only move items to the Trash.
- Keep `apps/spruce/resources/THIRD_PARTY_NOTICES.txt` in sync with linked Go modules (`apps/spruce/scripts/notices.sh --check`).
- Preserve cross-platform builds (`darwin`/`windows`, `arm64`/`amd64`, `CGO_ENABLED=0`) and platform-specific guardrails.
- Use Conventional Commits so the release workflow calculates versions accurately (`site` scope does not trigger an app release).

## Working with the user

- Ask before breaking CLI JSON contracts, changing public behavior across platforms, modifying dependencies or publishing a release.
- Do not commit, push, tag or publish unless explicitly asked. An explicit request to publish a named version covers the release commit, tag and pushes; preparing a release or editing documents does not.
- Keep changes scoped to this repository; do not modify external repositories from this workspace.

## Verification

Run the build, test and acceptance commands in [README.md](README.md#development) and review the verification boundaries in [ARCHITECTURE.md](ARCHITECTURE.md#verification). Every code change must pass `make check` before handoff.

## Documentation

- Update a document only when a fact its reader needs changes.
- Avoid secondary labels and descriptions that restate a heading or value; let the layout explain.
- Write only what code and comments cannot show: purpose, boundaries and reasons, not names, fields, defaults or step-by-step behavior.
- Keep each document within its budget (`README*.md` 16 KiB, `ARCHITECTURE.md` 12 KiB, `AGENTS.md` 4 KiB); trim over-budget documents before handoff.
- Record user-visible outcomes as one-clause bullets with author credits (`(#12 by @alice)`) in kebab-case fragments under `changelog.d/` (`### Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`), never in root `CHANGELOG.md`.
- Preserve `apps/spruce/CHANGELOG.md` for the automated release workflow.
- Do not write or maintain roadmap files in the repository; track planned work and gaps in GitHub Issues.
- Repair documents you touch instead of only appending to them.
- Keep `README.md`, `README.zh-CN.md`, `README.zh-TW.md`, `README.ja.md` and `README.ko.md` equivalent; everything else, including code comments, is English.
- Keep documentation on the code branch and reconcile it during merges.
