---
created: 2026-12-28
status: implemented
requirements:
  - REQ-UI-CHANGES-ROOTS-001
system_design:
  - ../../specs/ui/system-design/changes-repository-sections.md
legacy_specs: []
---

# Changes panel section spacing and PR placement

## Overview

Keep the last repository section clear of Outside repositories and give each
linked PR one location in the Changes panel. UI owns both display rules across
the task's existing Git and provider data. The active [Changes by repository
requirements](../../specs/ui/requirements/changes-repository-sections.md) cover
both repairs. Workspaces and integrations supply checkout and PR data.

## Scope

### In scope

- Measured spacing below the virtual timeline when a task-wide PR list precedes it.
- Deduplication of header links across checkouts and the task-wide PR list.

### Out of scope

- Git mutations, PR association storage, provider sync, and toolbar redesign.

## Technical approach

1. In `ChangesTimelineViewport`, reserve `getTotalSize() + bottomPadding` in
   normal flow. Continue applying the measured `scrollMargin` to virtual row
   coordinates. A probe using the locked virtualizer and a 52px leading block
   put the next section 40px above the last row's bottom. Using the full total
   size restored the intended 12px space in that probe.
2. In `groupRootPullRequests`, group by provider PR identity across all headings
   before choosing a single placement. Normalize recognized provider PR routes
   by host, repository path and PR number; keep opaque URL shapes distinct.
   Match pending entries with that same identity. Use checkout IDs and a unique
   head-branch match when several checkouts are eligible. Use the existing
   task-wide list for ambiguity. Select the freshest complete status by
   `last_synced_at`, falling back to row `updated_at` when sync timestamps are
   unavailable. Fall back to the full URL as the task-wide label until owner
   and repository metadata arrive. Keep real worktrees and action targets
   distinct.
3. Keep `branchPullRequestUrls` scoped to the current branch and pending
   creation. Use the existing checkout resolution and original associations
   for action decisions before collapsing presentation duplicates.

| Input                  | Display identity                    | Normalization                                                 |
| ---------------------- | ----------------------------------- | ------------------------------------------------------------- |
| Recognized provider PR | Host, repository path and PR number | Lowercase host and repository path; ignore query and fragment |
| Opaque provider link   | Canonical full URL                  | Preserve path, query and fragment                             |

A synthetic confirmed PR passed into the current grouping helper with two
repository IDs produced the same URL in both buckets. An identical pending URL
under another checkout also produced a second badge. The captured screenshot
does not identify the destination URLs of its repeated numbers.

## ASCII UI preview

### UI-01 Changes with a task-wide PR and workspace files

```text
Reported state                       Proposed state
Pull requests                        Pull requests
  other/project #33                    other/project #33
> project              #12 #13       > project              #12 #13
v second checkout      #12           v second checkout
  Commits (2)                          Commits (2)
  [Outside heading overlaps]         v Outside repositories
  reports/                             reports/
```

On desktop open the Changes dock. On phone open Changes from Views. The shared
list order applies to both. The fixed toolbar precedes the existing single
scroll region. Only real checkout rows receive repository actions. On phone,
the existing tap targets, safe-area clearance and counted overflow keep links
and sections reachable. Names and spacing are illustrative. Placement and
section separation are structural checks for AC-UI-CHANGES-ROOTS-001.2 and .5.

## Tests

Add focused coverage in `changes-root-pull-requests.test.ts` for duplicate
provider observations under different repository IDs, pending-to-confirmed
identity, fresh status selection, opaque URL shapes, unique and ambiguous
checkout ownership, pending duplicates, and same-number PRs on different hosts
or repositories. Verify branch-scoped actions use original associations. Keep
the single-root and pending-link fallback cases in
`changes-panel-helpers.test.ts`.

## E2E tests

Exercise the shared scenario `keeps the last repository above outside files`
in `git/workspace-root-files.spec.ts` (chromium) and
`git/mobile-workspace-root-files.spec.ts` (mobile-chrome). Build on the existing
two-checkout fixture, seed an unmatched PR to give the timeline a nonzero
offset, and verify independent commit and workspace-file controls. The work
order has the exact commands and geometry checks. The desktop spec also
rechecks that the badge reflects a merged update to one of two associations
after reload.

## Work orders

- [x] [Task 01 – Correct Changes section spacing and PR placement](task-01-fix-changes-layout.md)

## Verification results

The diagnostic probes reproduced the height calculation and cross-checkout
badge duplication with synthetic inputs. The planning handoff returned `ready`.
The original focused unit suites passed (42 tests). On the review fixup,
three related Vitest files passed (69 tests), targeted ESLint and formatting
checks passed, Chromium passed the status reload and desktop placement cases,
and mobile-chrome passed the phone placement journey. Evidence is recorded in
the work order Results.

## Risks

- A display identity can span registrations of one remote. Checkout identity
  remains authoritative for Git operations and real separate worktrees.
- A fixture with no task-wide PR list contributes a zero offset and misses the
  height bug. The browser check requires a visible unmatched link first.
