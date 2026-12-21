---
created: 2026-12-20
status: implemented
requirements:
  - REQ-UI-COMPACT-ACTIVITY-002
  - REQ-UI-COMPACT-ACTIVITY-003
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
legacy_specs: []
---

# Live activity in compact chat

## Overview

Readers should see what is happening now and find a failed command in one expansion. First establish which records describe one execution. Then consume the same ordered operations for live labels, totals, inspection and outcomes.

## Scope

Extend [compact chat requirements](../../specs/ui/requirements/compact-chat-activity.md) for Task Chat and Quick Chat on desktop and phone. Preserve standalone Thinking, separate jobs, permissions, lazy output, reading position and replay. No new settings, transcript writes, private reasoning extraction or provider protocol changes.

## Decisions

UI owns the shared transcript presentation. Provider evidence determines what can be shown. The seven-call trace ended with ten Thinking entries before an edit. The silent interval had newer prose and no exposed live call. The six-call trace had two exit-1 diagnostics followed by a successful edit. Use sanitized deterministic fixtures, never copy session logs into the repository.

## Decisions

2026-12-20. The user reported seeing only two of six entries after opening a group. For AC-UI-COMPACT-ACTIVITY-002.2 replace fixed header anchoring on foreground expansion with a one-time reveal of that group’s bottom. Keep collapse and nested inspection anchored. Add reveal-group-end to Task 02 and repeat live-replay and failure-inspection on desktop and phone with the revised geometry check. No implementation evidence exists yet.

2026-12-20. The user identified a low spinner beside Compacting context. Add AC-UI-COMPACT-ACTIVITY-003.6 and compaction-alignment to Task 02. Replace baseline spacing with local centering. Verify both active and settled states on desktop and phone.

## Technical approach

Follow the [design](../../specs/ui/system-design/compact-chat-activity.md). In chat-activity.ts resolve identities before describeActivity and compact history rendering. In TurnGroupMessage separate the action, live indicator and earlier outcomes. Use AgentStatus for a gap and keep the existing timer. No changes to stored IDs.

| Provider and transport     | Evidence                                     | Expected handling and check                                                             |
| -------------------------- | -------------------------------------------- | --------------------------------------------------------------------------------------- |
| Codex ACP v2               | Verified execution and terminal association  | Replay both orders, compare normalized events with saved rows and inspect one operation |
| Codex ACP with Thinking    | Visible thought summaries                    | Replay consecutive updates then edit, check counts and action                           |
| Other or unknown providers | Ordinary IDs, no reliable pairing or preview | Preserve independent calls and use generic Working during silence                       |

## ASCII UI preview

Task Chat and Quick Chat share inline disclosures. UI-01 covers .1 to .3 in the live replay. UI-02 covers .4 and .5 in the inspection replay. Both use the same scrolling transcript above the fixed composer. The grid (\*) animates only during live work and stays static under reduced motion. Order, status visibility and one-level failure discovery are required. Wording and spacing are illustrative.

```text
UI-01 Desktop / same group across updates
Before  > [7] Running command
Live    > [7] [*] Thinking   Constructing timeout test
Next    > [8] [*] Editing    executor_sprites_transfer.go
Gap     > 8 tool calls
        The requirements are on disk.
        [*] Working  4m 58s

UI-02 Desktop / expanded history
Before  > [6] Editing files task-01.md Failed
Live    > [6] [2 failed] [*] Editing task-01.md
After   v 6 tool calls  [2 failed]  1m 5s
          > node ... --help
          > node ... doctor --json       [!] Exit 1
          > node ... doctor              [!] Exit 1
            Read task-01.md
            Search Verification
            Edit task-01.md              [OK]
Settled > 6 tool calls  [2 failed]  1m 5s

UI-01 Phone / live then gap
  > [7] [*] Thinking  Construct...
  > 8 tool calls
  The requirements are on disk.
  [*] Working  4m 58s

UI-02 Phone / tap to inspect
  v [6] [! 2] [*] Editing task...
    > node ... doctor ... [!] Exit 1
    > node ... doctor     [!] Exit 1
    ...
  [Composer                  Send]

UI-04 Desktop and phone / active context compaction
  Compacting context [*]

UI-03 Desktop and phone / open near the composer
Before (only two fit below the header)   After one activation
  v 6 tool calls                            v 6 tool calls
    1  Help                                   1  Help
    2  Doctor                                 2  Doctor
  [Composer]                                  3  Doctor retry
                                              4  Read
                                              5  Search
                                              6  Edit
                                            [Composer]
```

UI-04 covers AC-UI-COMPACT-ACTIVITY-003.6 in compaction-alignment. Center the trailing grid with its label in the separate row.

UI-03 covers AC-UI-COMPACT-ACTIVITY-002.2 in reveal-group-end. Scroll only the transcript. On a short phone viewport show the last entries above the composer even if the header must move out of view.

On phone use the native Chat and full-height Quick Chat layouts. Keep each tap target at least 44px above the safe area. Let only detail shrink. Keep the existing composer and scroll owner. Opening a failed command reveals its details inline, then output on demand.

## Tests

- AC-UI-COMPACT-ACTIVITY-002.2 uses message-list-native-scroll.test.ts “reveals group end once” and compact-activity-helpers.ts “reveal group end above composer”.
- AC-UI-COMPACT-ACTIVITY-003.1 uses tools_test.go TestTerminalExecutionIdentity and chat-activity.test.ts “pairs only verified executions”.
- AC-UI-COMPACT-ACTIVITY-003.2 and AC-UI-COMPACT-ACTIVITY-003.3 use chat-activity.test.ts “selects live tail” and agent-status.test.ts “working between actions”.
- AC-UI-COMPACT-ACTIVITY-003.4 and AC-UI-COMPACT-ACTIVITY-003.5 use turn-group-message.test.tsx “attributes failures to entries” and the browser inspections below.

- AC-UI-COMPACT-ACTIVITY-003.6 uses context-compaction-helpers.ts “centers the active compaction indicator” in context-compaction.spec.ts and mobile-context-compaction.spec.ts.

## E2E tests

Extend activityCases in compact-activity-helpers.ts via compact-activity.spec.ts and mobile-compact-activity.spec.ts. Include the six-entry reveal, historical group and short viewport cases. Run the two managed projects in Task 02 once on the integrated candidate. Use desktop keyboard and phone touch in both chat surfaces. Preserve screenshots and frame probes for each state.

## Work orders

- [x] [Task 01: Resolve paired shell executions](task-01-execution-identity.md)
- [x] [Task 02: Show live activity and attribute failures](task-02-live-rows.md)

## Verification results

- Refreshed on `443305d47a3163850688179355581d279712b78d`; Task 02 corrections are in `1233f088a8bc5c495149dfb1dc6f87cf440e385a`. Implementation handoff passed with identity `aaca5e3fcb81e219099d1f86aee57cb55a150b4c1285411ffcdf8ae801ca13cd`.
- The Task 01 paired-execution replay and Task 02 live rows, paired outcomes, disclosure persistence, reveal positioning and compaction alignment have current pass results in their work orders.
- Focused Vitest: 117 tests passed across 5 files. Frontend typecheck, changed-file web lint and Prettier passed.
- Desktop Chromium and mobile-chrome E2E: 6 tests passed in each project. Reveal geometry matched expected deltas within 1 CSS px; nested inspection displacement was 0 px and compaction label/grid centers differed by 0 px in normal and reduced motion.
- ACP v2 paired-execution and mock compaction tests passed on the current base; the E2E runner built the backend and web app.
- Plan validation, full specification validation, docs validation, Prettier, changed-file lint and `git diff --check` passed.
- Current test logs, screenshots and geometry probes are retained under `/root/.cache/kdev-control/runs/lca/live-activity-ef69-fixup/`; earlier integrated implementation evidence remains under `/root/.cache/kdev-control/runs/lca/live-activity-ef69-4433/`.
- Hosted CI is pending the Draft PR phase.

## Risks

A false pairing can hide a real failure. Prove the ID relationship before using it. A completed command can look live after prose or reload. Compare the transcript tail with the selected group on each transition.

## Open questions

The original silent interval lacks raw ACP frames. Verify the supported bridge association using a controlled replay. If an emitted event is lost upstream or the pairing cannot be proven, document the boundary and keep that criterion open. Never manufacture a tool label from time or file changes.
