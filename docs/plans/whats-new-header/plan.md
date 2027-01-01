---
created: 2026-12-15
status: implemented
requirements:
  - REQ-RELEASE-PR-CHANGELOG-002
system_design:
  - ../../specs/release/system-design/pr-changelog.md
legacy_specs: []
---

# What's New header

## Overview

Give readers one place to switch versions without scrolling back up.
One independent work order covers the control and both viewport checks.

## Scope

Apply the [release requirements](../../specs/release/requirements/pr-changelog.md)
to the dialog. Preserve the settings timeline, release data, plugin content,
last-seen rules and existing entry points.

## Technical approach

Extend the existing shared browser journey first. Then move the picker to
the dialog header, reuse the responsive radio menu and remove the article
picker slot. Keep selection local. See the [design](../../specs/release/system-design/pr-changelog.md).

## ASCII UI preview

UI-01. Open What's New with three unseen releases. Current desktop layout
has the picker inside the scroller. The single-release layout moves it
beside the article title.

```text
What's New                                x
3 new releases
-------------------------------------------
[Recent Kandev releases v]
Kandev v0.109.0
```

UI-02. Proposed desktop header and expanded menu. Selecting a version
changes the trigger to that version. The first menu row restores the group.

```text
What's New          [ 3 new releases  v ]   x
--------------------+-------------------+----
Kandev v0.109.0     | 3 new releases  * |
2026-12-14          |-------------------|
                    | v0.109.0          |
                    | v0.108.0          |
                    +-------------------+
```

UI-03. Proposed phone header. Tap the full row to open the same choices
in the shared phone sheet.

```text
What's New                  x
[ 3 new releases          v ]
-----------------------------
Kandev v0.109.0
View commits   View on GitHub
...scrolling notes...
-----------------------------
Changelog
```

Keep title, selector and close fixed above the notes and Changelog fixed
below. The star represents a checkmark. Values and spacing are illustrative.
UI-01 is the comparison baseline. UI-02 and UI-03 cover AC-RELEASE-PR-CHANGELOG-002.2,
AC-RELEASE-PR-CHANGELOG-002.4 and AC-RELEASE-PR-CHANGELOG-002.5 through
the layout and switch scenarios.

## Tests

Check TypeScript after removing the slot. The existing browser fixture
provides real release history and plugin notes without new test data.

## Verification

Run from the repository root; each command is independently rooted so it can
be rerun in any order in a fresh worktree. The [work order](task-01-header.md#verification)
defines evidence and recovery.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/system/changelog-redirect.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/system/mobile-plugin-changelog.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/plan.py validate docs/plans/whats-new-header
python3 scripts/plan.py next docs/plans/whats-new-header --json
git diff --check
```

`scripts/plan.py validate` and `next --json` check requirement and
system-design cross-references, acceptance-criterion ownership, input digests,
evidence gaps and completed status. The browser checks cover layout and switch
on desktop and phone, then keyboard on desktop.

## Work orders

- [x] [01. Move version selection into the fixed header](task-01-header.md)

## Verification results

Implemented on base `337bbf63f0ec` with a dirty worktree.

- `(cd apps && pnpm install --frozen-lockfile)`: passed (already up to date).
- `(cd apps/web && pnpm run typecheck)`: passed.
- Desktop Chromium E2E: 1 passed, 0 failed (`layout`, `switch`, `keyboard`).
- Mobile Chrome E2E: 1 passed, 0 failed (`layout`, `switch`).
- `python3 scripts/list-docs.py validate`: validated 498 decisions and 2305
  specifications.
- `python3 scripts/lint-spec-files.py --all`: all specification files passed.
- `python3 scripts/plan.py validate docs/plans/whats-new-header`: validated 1
  work orders.
- `python3 scripts/plan.py next docs/plans/whats-new-header --json`:
  `action=complete`, `evidence_gaps=[]`, `can_finish=true`.
- `git diff --check`: passed.
- Limitation: the phone shell has no What's New entry. The touch project opened
  the dialog at desktop width and resized to 390 px before interaction, as the
  work order allows.

See [task-01-header.md](task-01-header.md#results) for evidence, captures,
counts and separate simplicity and visual verdicts.

## Risks

A portalled menu can steal focus or close its parent. The existing mobile
suite skips the dialog journey. Require phone evidence for this change.
