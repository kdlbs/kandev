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

- The refreshed candidate is based on `443305d47a3163850688179355581d279712b78d` at local head `b70091578e75b71fd1a7e837c619f732717219c6`. Its current `apps/web` diff SHA-256 is `7a18ec5044864c87229fbf588c6ffebc3bb184fe6ea4b7610e5af12afcdff3e6`. Task 02 attempt 10 uses digest `5ef22b8002531540b37919627334da9a7bd689f1fe1676852dcc23aa0e21e31c`. `python3 scripts/plan.py handoff docs/plans/live-chat-activity --phase implement --base 443305d47a3163850688179355581d279712b78d --check-format --summary` returned `action=complete` with identity `54edc3697b5f3d7f2fe3cdc932aa52a52d214e6dc354e999bac7792cdc19d9ee`.
- The first normal commit attempt was stopped by the web-lint hook because the E2E helper complexity was 22 (limit 15); no commit was created and no hooks were bypassed. Viewport activation and message-ID checks were extracted into small helpers. Eight focused Vitest files passed 132 tests. Typecheck, changed-file Oxlint and formatting passed.
- Desktop compact activity and compaction E2E passed 6/6 twice; mobile passed 6/6. Fresh evidence in `/root/.cache/kdev-control/runs/lca-attempt10-20261221/` includes ten-summary collapsed and expanded screenshots, fitting and short-phone six-entry captures, reveal probes, compaction geometry and the hook failure log. Reveal deltas stayed within 0.5 CSS px; compaction centers differed by 0 px in normal and reduced motion on desktop and phone.
- The previous scoped review passed the paired-output fix on attempt-9 inputs. The lint-driven helper refactor changes the review input, so renewed review is required before committing or pushing. Hosted CI still reflects the last pushed head `b70091578e75b71fd1a7e837c619f732717219c6`.
- Reproduce the app diff hash from the repository root with a temporary index based on HEAD. This includes the untracked live activity test; the Quick Chat E2E helper is tracked:

  ```sh
  INDEX_PATH=$(mktemp)
  GIT_INDEX_FILE="$INDEX_PATH" git read-tree HEAD
  GIT_INDEX_FILE="$INDEX_PATH" git add -N -- apps/web/components/task/chat/messages/turn-group-live-activity.test.tsx
  GIT_INDEX_FILE="$INDEX_PATH" git diff --binary -- apps/web | sha256sum
  rm "$INDEX_PATH"
  ```

- The full attempt-9 result records are preserved in `/root/.cache/kdev-control/runs/lca-attempt10-20261221/proofs/attempt9-results.json` with SHA-256 `bf1d5492e623ab9db7f16a9e4acb9e709eb61b6dff27cc13d3c0efe0fc4da778`. The current attempt-10 evidence and test artifacts are in `/root/.cache/kdev-control/runs/lca-attempt10-20261221/`.
- Latest local correction candidate: base `443305d47a3163850688179355581d279712b78d`, HEAD `944e64bd3a9cd401db02d634175896382e24395a`, and `apps/web` worktree diff SHA-256 `4266ee94adc87b714144dc733339468dd112515270366c1442e6e2d438259602`. Task 01 digest is `4b924fc8d62d733dea9ef3eb74890f458f65980c8907d024bc65c707d048f390`; Task 02 digest is `9284d87156df0733237ea63eaeedde1a957095bd10ef01b7101073e361cb7b1d`.
- The status selector now follows the visible Thinking tail and keeps hidden pending subagent activity on the coarse Working row. Focused Vitest passed 8/8; desktop and phone compact activity E2E passed 5/5 each, including completed tool → grouped Thinking → later prose and no Working in collapsed or expanded Thinking states. Fresh UI captures are under `/root/.cache/kdev-control/runs/lca-working-thinking-fix-944e64/`; the earlier fixture-only WebSocket wait failure remains recorded there.
- Full Task 02 attempts 4 and 5 are preserved in `evidence/task-02-results-history-attempts-4-5.json` with SHA-256 `57e4a2d38c0afad85af155971404e3d5681e93962e455124bccda252a5bc2765`. The previously written attempt-9 archive and attempts 1–3 remain intact.
- This candidate is awaiting renewed independent review. The previous review and hosted checks apply only to the earlier pushed revision.

## Risks

A false pairing can hide a real failure. Prove the ID relationship before using it. A completed command can look live after prose or reload. Compare the transcript tail with the selected group on each transition.

## Open questions

The original silent interval lacks raw ACP frames. Verify the supported bridge association using a controlled replay. If an emitted event is lost upstream or the pairing cannot be proven, document the boundary and keep that criterion open. Never manufacture a tool label from time or file changes.
