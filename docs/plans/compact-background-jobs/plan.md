---
created: 2026-12-17
status: implemented
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-005
  - REQ-AGENTS-BACKGROUND-WORK-004
system_design:
  - ../../specs/agents/system-design/background-work.md
legacy_specs: []
---

# Implementation Plan: Compact background jobs

## Overview

Keep neighboring workbench tabs accessible and give shell output more room.
First deliver compact job labels, tabs, and running rows. Then tighten the
desktop output viewer and expose the original command for expansion and copy.
Each work order can be verified through existing inspection routes.

The agents system owns this change because Background Work owns workload
identity, inspection, and the same job journey on desktop and phone.
[Requirements](../../specs/agents/requirements/background-work.md#req-agents-background-work-005-desktop-and-phone-experience)
and the
[system design](../../specs/agents/system-design/background-work.md#shared-client-and-responsive-ui)
are the authoritative pair.

## Scope

### In scope

- Job-only dock tab cap, readable labels, existing overflow, and restoration
  of sessions with long titles already saved.
- One full-row action per running workload, with the shared status in the
  summary heading and quick access to the full overview.
- One desktop output toolbar where controls fit. A compact shell command
  preview with expand and copy, plus copy beside the full command on phones.
- Keyboard, narrow dock, phone, localization, and focused public help coverage.

### Out of scope

- Provider lifecycle, job actions or capability policy, prompt admission, the
  overview layout, new saved settings, and changes to other kinds of dock tabs.
  The optional exact command projection required for verbatim copy is in scope;
  it does not change provider capability behavior.
- A general shell parser or a new way to group, rename, or stop jobs.

## Technical approach

1. Use the existing display helpers in `presentation.ts` to derive a compact
   label from normalized workload data. Recognize the simple timeout prefix
   illustrated in the previews and use the reported title as the fallback.
   The desktop default tab renderer applies the cap before hydration, then
   synchronizes the compact title through Dockview's existing title API. The
   chip uses the same label in its full-row button and keeps the current
   session/work identity and focus targets.
2. Move the desktop status and existing output controls into the same toolbar.
   The command disclosure uses the existing detail scroller, and a shared
   copy action uses the optional normalized shell command verbatim. Keep action
   eligibility and the search, local-clear, and auto-scroll behavior in their
   current owners. Update [Inspect background work](../../public/tasks-and-workflows.md#inspect-background-work)
   when the disclosure ships.

## ASCII UI preview

The control hierarchy and entry routes are structural. Spacing and example
labels are illustrative. Use the current workbench and drawer primitives.

**UI-01: Desktop dock and running summary.** Open from the composer chip.
AC-005.1, AC-005.3, AC-005.8.

```text
Current
[Chat] [Plan] [timeout 35 sprite exec -- bash -lc '... long title ...' x]
Running work (2)    [truncated title] [Running] [Open]

Planned
[Chat] [Plan] [sprite exec (35s limit) x] [sprite exec (65s limit)] [...]

Running work (2)
  [shell] sprite exec (35s limit)                         >
  [shell] sprite exec (65s limit)                         >
  View all work
                         [2 Background Jobs]
                         [Message composer]
```

The dock strip stays in place. The anchored summary scrolls its job list when
needed. Each row opens the job and the footer opens the overview.

**UI-02: Desktop job detail.** Select a shell row from the summary or overview.
AC-005.7, AC-005.11, AC-004.2, AC-004.5.

```text
Current                         Planned
Shell | Running                 Running | Read-only | Search | Follow | Clear
Search | Follow | Clear         Command preview...       [Show command] [Copy]
Full command wraps here         Log output
Log output                      ...

Expanded
Running | Read-only | Search | Follow | Clear
Command                                  [Hide command] [Copy]
Full wrapped command, followed by logs in the same scroll region
```

The toolbar and disclosure action stay reachable. At narrow widths the control
groups can wrap, and supported job controls remain visible.

**UI-03: Phone running summary and detail.** Tap the composer chip for the inset
summary. Tap a row for full-height detail in the existing surface.
AC-005.1, AC-005.3, AC-005.4, AC-005.11.

```text
Inset summary                    Full-height shell detail
Running work (2)       [Close]   [Back]   Job details       [Close]
[shell] sprite exec (35s)    >   Running
[shell] sprite exec (65s)    >   Command                  [Copy]
[View all work]                  Full wrapped command
                                 Log output
                                 ...
                                 Safe area
```

Use the shipped `BackgroundWorkMobileSurface` and the inset picker anatomy
of `mobile-picker-sheet.tsx`. The quick choice uses the summary drawer. Logs
and long commands use the full-height detail body with a fixed navigation
header, one vertical scroll owner, dynamic viewport height, safe-area
clearance, and 44px touch targets. Back restores row focus. The existing
fallback handles a job leaving the summary. View all work and
**Views > Background Work** open the full overview. Phone and desktop share
workload labels, list membership, and capability checks.

## Tests

| Criteria         | Focused evidence                                                                                                                                                                                          |
| ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| AC-005.1, .3, .8 | `presentation.test.ts` verifies timeout labels and fallback. Extend `background-work.test.tsx` for row semantics and reuse `dockview-background-work-panel.test.ts` for identity and repeated activation. |
| AC-005.5         | Locale parity, translated labels and feedback, and retained raw command text.                                                                                                                             |
| AC-005.7, .11    | Extend the existing full-command rendered test for expand and exact copy. Check missing output and capability-gated actions.                                                                              |
| AC-004.2, .5     | `background-work-clear-window.test.tsx` covers search, auto-scroll and new output after clearing, including the bounded window rollover.                                                                  |

## E2E tests

| Project and existing spec                                           | Proof                                                                                                                                                |
| ------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `chromium`, `tests/task/background-work-viewer.spec.ts`             | Job labels and row activation, restored and narrow tabs, cap and close/overflow, toolbar geometry, expansion and command copy. AC-005.1, .3, .7, .11 |
| `chromium`, `tests/layout/narrow-tab-strip.spec.ts`                 | Shared dock shrink and scrolling regression coverage. AC-005.3                                                                                       |
| `mobile-chrome`, `tests/task/mobile-background-work-viewer.spec.ts` | Touchable row and copy action, contained command, detail Back and focus, and last-running-job dismissal. AC-005.1, .3, .4, .8, .11                   |
| `chromium` and `mobile-chrome`, Claude Monitor lifecycle specs      | Preserve the named Monitor row and running membership. AC-005.1                                                                                      |

Use the managed host runner and existing workload seed API. Record captures
for the declared layouts and inspect them for clipping, hierarchy, and control
reachability. Both work orders specify the exact commands.

## Work orders

- [x] [Task 01: Compact job tabs and the running list](task-01-compact-job-navigation.md)
- [x] [Task 02: Compact the job output viewer](task-02-compact-job-output.md)

Run in this order to deliver the largest width improvement first. The desktop
overview can open detail independently for the second order's verification.

## Decisions

- 2026-12-17. The user accepted the desktop previews. Their changes apply to
  AC-005.1, .3, .7, and .11. The work orders verify the job picker, tab width,
  output toolbar, and command disclosure on their respective entry paths.
- 2026-12-17. Independent review follow-up (session `55669e91-a367-43d7-9312-eed6a5c2d86f`) requested output and command action wrapping at a pt-PT 200 CSS px right dock, including post-copy feedback hit targets. `AC-AGENTS-BACKGROUND-WORK-005.7` and `.11` keep their existing expectations; no criterion was replaced. The `localized-minimum-toolbar` work-order scenario records the boundary and physical interaction proof.
- 2026-12-17. The same independent review session requested that the localized toolbar also remain contained and physically reachable at the supported 180 CSS px minimum, with both Portuguese auto-scroll labels and Clear covered. `AC-AGENTS-BACKGROUND-WORK-005.7` and `.11` remain unchanged; no criterion was replaced. The `localized-minimum-toolbar` scenario now records both label states and the clear interaction.
- 2026-12-17. CodeRabbit review on PR #5978 at implementation head `11f1b6c011a0c8b8b8a42f98add329363ba3ebe2` found shell descriptions could be copied as commands because the title field represented both display metadata and executable text. The correction carries an optional exact `command` field through provider observations, persistence, APIs, and the web viewer. `AC-AGENTS-BACKGROUND-WORK-005.11` remains unchanged; no criterion was replaced.
- This review correction narrows the earlier provider-change exclusion to lifecycle, actions, and capability policy; the optional exact command field is necessary to meet `AC-AGENTS-BACKGROUND-WORK-005.11` without copying display descriptions. No acceptance criterion was replaced.
- 2026-12-17. Claude review on PR #5978 at implementation head `11f1b6c011a0c8b8b8a42f98add329363ba3ebe2` found that a leading shell flag such as `-C` could become a timed tab's short subcommand label. The label now skips that leading flag while retaining the following command context. `AC-AGENTS-BACKGROUND-WORK-005.3` remains unchanged; no criterion was replaced.
- 2026-12-18. Independent review session `55669e91-a367-43d7-9312-eed6a5c2d86f` found that a new run under a reused workload ID could inherit an earlier run's command. `AC-AGENTS-BACKGROUND-WORK-005.11` now states that command evidence belongs to its establishing invocation; the implementation retains commands across same-run metadata refreshes, clears them for command-less replacement runs, and prevents delayed older runs from restoring them. No approved criterion is replaced.
- 2026-12-18. The independent recheck confirmed the same-run metadata refresh and legacy title-only cases, and reproduced stale command copy after API reload for a replacement `run_id`. The correction now covers the replacement path end to end and adds the `command` column to the previous-stable upgrade manifest. `AC-AGENTS-BACKGROUND-WORK-005.11` remains the governing criterion; no criterion was replaced.
- 2026-12-18 delivery recheck. `origin/main` advanced from `a6c2b6791ab5` to `5c7be37b6617` after the reviewed candidate. The feature branch was rebased locally onto the current tip, and the uncommitted review correction reapplied without conflicts. The current-base candidate is being returned for renewed independent review before any push or PR update.
- 2026-12-18. Independent recheck of implementation identity `1e9e5acf` on `origin/main` `5c7be37b66178ccabd1a47f7455308feb98ef9f6` found two remaining gaps under `AC-AGENTS-BACKGROUND-WORK-005.11`: a concurrent detail/list read could pair one run ID with another run's command, and command disclosure/copy feedback could carry over to a successor command. The correction projects run ID with the workload in one SQL statement and scopes viewer state to its run and command. It adds SQLite interleaving and delayed-copy successor coverage. The criterion remains unchanged; no expectation was replaced.
- 2026-12-18. The independent recheck of identity `bc658e7aa2cd6db7874a106f2d7f0bc92615283696ee71856a4afadccdb20c50` on `origin/main` `5c7be37b66178ccabd1a47f7455308feb98ef9f6` found a delayed command write could still pass compare-and-swap when a successor reused the workload with provider revision zero. The workload version now advances when run identity changes, and a channel-gated SQLite service regression covers that schedule. `AC-AGENTS-BACKGROUND-WORK-005.11` is unchanged; no expected behavior was replaced.
- Use a cap of 180 CSS px at standard text size and preserve useful timeout
  limits in supported shell names. Copy is also available from the full
  phone command. Deliberately keep label handling limited to simple prefixes
  and existing provider titles.

## Verification results

2026-12-17 design handoff. The planning check returned `action=ready` for
both orders. Plan validation, the specification catalog and lint suite, and
the documentation coverage preflight for the planned web paths passed.
Implementation verification is pending in the work orders.

2026-12-17 initial implementation complete. Task 01 and Task 02 are done.
Their Results sections record focused unit tests, localization parity, web
typecheck, backend testharness verification, public documentation validation,
desktop and phone browser results, inspected captures with hashes, and
preserved failed attempts. The original implementation handoff returned
`action=complete` against base `ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66`.

2026-12-17 independent review recheck. The follow-up from review session
`55669e91-a367-43d7-9312-eed6a5c2d86f` added a pt-PT 200 CSS px right-dock
scenario covering both output and command action groups, including pointer
reachability after copy feedback. `AC-AGENTS-BACKGROUND-WORK-005.7` and `.11`
remain unchanged. The refreshed implementation handoff against the fetched
`origin/main` tip is recorded at
`.kandev/runs/compact-background-jobs/attempt-37-review-recheck/handoff.json`.

2026-12-17 delivery baseline recheck. The feature branch was rebased cleanly
onto the same `origin/main` SHA reviewed by the independent reviewer. Three
unrelated pseudo-locale copy edits were excluded from delivery; no approved
background-work behavior changed. The refreshed work-order results and final
handoff are under
`.kandev/runs/compact-background-jobs/attempt-44-main-rebase/`. Current checks
passed 57 React tests, 17 desktop Chromium tests, 6 mobile Chromium tests,
scoped Oxlint, typecheck, production build, i18n parity, backend testharness,
public documentation validation, and full specification validation.

2026-12-18 review correction recheck. The detail/list read interleaving and
successor command-control state are covered by a SQLite service regression and
desktop, mobile, and rendered-control tests. The current run passed the focused
Go packages, previous-stable upgrade checks, 66 React tests, 17 desktop
Chromium tests, 6 mobile Chromium tests, scoped Oxlint, typecheck, i18n parity,
and a race-enabled interleaving test. The first mobile attempt hit another
workspace's listener on port 18108; the retry used a free port and passed.
Proof and screenshots are under
`.kandev/runs/compact-background-jobs/attempt-50-consistent-provenance/`.
The implementation handoff validator completed against the fetched base; its
full output is saved at
`.kandev/runs/compact-background-jobs/attempt-50-consistent-provenance/handoff.json`.
The working tree has not been pushed or used to update the PR because this
correction is awaiting the existing independent reviewer.

## Risks

- A saved tab can hydrate before the workload list. A raw title, or a width
  cap applied only to its inner label, could still squeeze sibling tabs and
  hide close or overflow. Restore a pre-change layout and exercise the real
  narrow dock in the rendered check.
- A disclosure placed outside the detail scroller can crowd out logs. Use a
  command taller than the viewport and reach both its end and the retained
  output with the same scroller.

2026-12-18 review correction recheck — provider revision reset fence. The
independent review found that a delayed command write from run A could race a
command-less run B with provider revision zero. The service now increments the
durable workload revision when run identity changes, forcing stale writes to
retry against the current run. A gated SQLite service regression passes along
with the consistent detail/list read test, desktop and mobile command-provenance
suites, 48 focused React tests, scoped Oxlint with warnings denied, web
typecheck, i18n parity, docs catalog validation, and full specification lint.
The 180px and 200px Portuguese toolbar checks also pass. Red reproductions and
current logs/captures are preserved under
`.kandev/runs/compact-background-jobs/attempt-51-successor-consistency/`. The
work-order digest is `b2c60c63597e05c6f3b1bb2ada7106f59311a40e3b999245b71859331d4d1ac9`;
the final implementation handoff is pending validation. The change remains
unpushed and the pull request has not been updated while renewed review is
pending.
