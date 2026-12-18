# Changelog fragments

Add one kebab-case `.md` file here per pull request or task with a user-visible change (for example, `keep-window-position.md`). Never edit root `CHANGELOG.md` directly for unreleased changes.

## Format

Use only Keep a Changelog `###` headings (`Added`, `Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`) and single-line `- ` bullets:

```markdown
### Fixed

- Keep the caret position after switching tabs. (#12 by @alice)
```

- Write one short sentence per bullet starting with a verb (at most 120 characters before references), with no root causes or internals.
- Record only user-visible outcomes; omit refactors, tests, CI, tooling, docs and internal changes.
- Prefix breaking changes with `Breaking:` under `### Changed` or `### Removed`.
- End each bullet with its issue/PR numbers and author credit when available, such as `(#41 by @alice)`.

At release time, fold fragments into release notes and delete the consumed files while keeping this `README.md`. The existing automated release workflow continues to maintain [apps/spruce/CHANGELOG.md](../apps/spruce/CHANGELOG.md).
