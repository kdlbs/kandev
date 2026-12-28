---
id: "01-format-duration"
specification_version: 1
title: "Format summarized row durations"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPACT-ACTIVITY-004
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-004.5
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
---

# Task 01: Format summarized row durations

## Summary

Summarized activity rows show the duration as hours, minutes and seconds.

## In scope

- `projectedDescription` formatting and its regression test.

## Out of scope

- Last-turn duration placement, timing and rounding changes.

## Acceptance

- A summarized row of 342000 ms reads "5m 42s".
- A summary with no positive duration shows no separator or time.

## ASCII UI preview

UI-01 ([plan](plan.md#ascii-ui-preview)), AC-UI-COMPACT-ACTIVITY-004.5:

```text
[tools] 49 tool calls · 5m 42s
```

## Scenarios

```json
{"version":1,"inputs":["apps/web/components/task/chat/messages/turn-group-message.tsx","apps/web/components/task/chat/messages/turn-group-message.test.tsx","apps/web/components/task/chat/messages/turn-group-projected-duration.test.tsx","apps/web/lib/turn-duration.ts"],"scenarios":[{"id":"projected-duration","ac":["AC-UI-COMPACT-ACTIVITY-004.5"],"owner":"01-format-duration","setup":"summarized activity group with duration_ms 342000, and one with none","action":"render the group","expected":"5m 42s, and no suffix without a duration","check":"turn-group-projected-duration.test.tsx","surfaces":["desktop","phone"]}]}
```

## Verification

Write the test first and confirm it fails with "342s".

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/messages/turn-group)
```

## Files likely touched

- `apps/web/components/task/chat/messages/turn-group-message.tsx`
- `apps/web/components/task/chat/messages/turn-group-projected-duration.test.tsx`

## Dependencies

None.

## Risks

None.

## Parallelism

`sequential`

## Inputs

- AC-UI-COMPACT-ACTIVITY-004.5 and its system design section.
- `durationSuffix` in `turn-group-message.tsx`.

## Results

```json
[{"id": "projected-duration", "attempt": 1, "revision": "455d32a17d+dirty", "digest": "8e372d8034ff1ea2cfb1114cd5105814576f798ae078dfd68e83872d0c6d4a96", "observed": "342000 ms reads 5m 42s; no suffix without a duration", "evidence": ["/home/worker/.cache/kdev-control/runs/projected-duration/summary.txt"], "sha256": {"/home/worker/.cache/kdev-control/runs/projected-duration/summary.txt": "ecdbd93a459691e21d52a53d5957c15864cfa179326b152d35d5b124e3f34f42", "/home/worker/.cache/kdev-control/runs/projected-duration/after-desktop.png": "d9cf58a6b5f30e7de14e244ff65f7015bc541e0b10f3ba81d965c8920814df84", "/home/worker/.cache/kdev-control/runs/projected-duration/after-phone.png": "6139ce72482fb9c4e2669c3350e82722da171b2783aa55d272be239884fa9cc7"}, "verdict": "pass", "review": {"desktop": {"capture": "/home/worker/.cache/kdev-control/runs/projected-duration/after-desktop.png", "simplicity_verdict": "pass", "simplicity": "Same row and disclosure; only the duration text changes", "visual_verdict": "pass", "visual": "All three rows readable without clipping"}, "phone": {"capture": "/home/worker/.cache/kdev-control/runs/projected-duration/after-phone.png", "simplicity_verdict": "pass", "simplicity": "Same row and disclosure; only the duration text changes", "visual_verdict": "pass", "visual": "The visible row (6m 12s) fits on one line; other rows are below the fold"}}}]
```
