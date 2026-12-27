---
id: "02-child-activity"
specification_version: 1
title: "Show child tool activity in job details"
status: done
wave: 2
depends_on:
  - "01-stream-child-text"
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-004
  - REQ-AGENTS-SUBAGENT-LIFECYCLE-006
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-004.1
  - AC-AGENTS-BACKGROUND-WORK-004.3
  - AC-AGENTS-SUBAGENT-LIFECYCLE-006.2
system_design:
  - ../../specs/agents/system-design/background-work.md
  - ../../specs/agents/system-design/subagent-provider-lifecycle.md
---

# Task 02: Show child tool activity in job details

## Summary

Show a subagent job's saved tool activity above its text on desktop and phone.
Reuse the chat's message renderer and parent index. Prove the complete reported
journey, including reload.

## In scope

- New shared `workload-activity.tsx` used by `background-work-panel.tsx` and
  `background-work-mobile-surface.tsx`, following the
  [activity design](../../specs/agents/system-design/subagent-provider-lifecycle.md#child-activity-in-job-details).
- Set transcript `true` in the OpenCode child declaration from order 01.
- Reuse the localized `activity` and `loadOlderMessages` task strings and an
  existing Retry string. Add no locale keys unless reuse is impossible.
- Keep fetched activity pages and their cursor in the job detail. Read live
  tools via the existing session subscription without writing history to chat.
  Retry a failed initial registration before reading again. Replace the local
  newest page and clear cached live updates after a delivery gap; keep older
  page loading available while retained history remains.
- Send one child text line in the mock fixture's late-tool step.
- Extend the two existing nested-child journeys.

## Out of scope

- New endpoints, message filters, store slices or provider checks in React.
- Search or Clear for tool activity.

## Acceptance

1. A job with transcript support shows its own tool calls and nested cards.
   Other jobs' calls never appear. Jobs without support look unchanged.
2. A source card outside loaded history offers Load older messages. Loading
   and failed history are distinct from empty activity. Opening a job and
   paging Activity preserve the chat's compact history and row order. Load
   older remains available while older pages exist, including when the source
   card is already loaded.
3. Desktop and phone show late text and tools live and after reload, with one
   scroll owner and no horizontal page overflow.

## ASCII UI preview

UI-01 for AC-AGENTS-BACKGROUND-WORK-004.1 and .3. See the
[full previews](plan.md#ascii-ui-preview), including UI-02 for phone and UI-03
for older history.

```text
| Subagent  Running   Read only                    |
| [Search output]  Auto-scroll on  Clear           |
| Check                                            |
| Activity                                         |
|   > Run tests                            running |
| Checking the callers next.                       |
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/mock-agent/opencode_background_fixture.go",
    "apps/backend/cmd/mock-agent/opencode_background_fixture_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output_test.go",
    "apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx",
    "apps/web/components/task/chat/background-work/background-work-panel.tsx",
    "apps/web/components/task/chat/background-work/background-work-panel.test.tsx",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/components/task/chat/background-work/workload-activity.tsx",
    "apps/web/components/task/chat/background-work/workload-activity.test.tsx",
    "apps/web/components/task/chat/message-renderer.tsx",
    "apps/web/hooks/processed-message-filtering.ts",
    "apps/web/hooks/use-lazy-load-messages.ts",
    "apps/web/e2e/tests/task/opencode-background-work.spec.ts",
    "apps/web/e2e/tests/task/mobile-opencode-background-work.spec.ts",
    "apps/web/hooks/use-lazy-load-messages.test.ts",
    "docs/public/tasks-and-workflows.md",
    "apps/web/components/task/chat/background-work/workload-activity-history.test.tsx",
    "apps/web/components/task/chat/projected-chat.ts",
    "apps/web/hooks/domains/session/use-session-timeline.ts",
    "apps/web/hooks/domains/session/use-workload-activity-history.ts",
    "apps/web/lib/api/domains/session-api.ts",
    "apps/web/lib/session-workspace-path.ts",
    "apps/web/lib/ws/handlers/messages.ts",
    "apps/web/hooks/domains/session/use-session-messages.ts",
    "apps/web/hooks/domains/session/use-session-messages.test.ts",
    "apps/web/lib/ws/client.test.ts",
    "apps/web/lib/ws/client-test-socket.ts",
    "apps/web/e2e/helpers/animations.ts"
  ],
  "scenarios": [
    {
      "id": "activity-selection",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-004.3"],
      "owner": "02-child-activity",
      "setup": "Open jobs with and without transcript support beside a compact chat that starts with an activity group or has not loaded yet.",
      "action": "Load job Activity first, activate chat, then separately load an older Activity page after a failed request and retry.",
      "expected": "The selected child tools and distinct history states render. Chat selects the compact projection and keeps its partial row order. A returning legacy chat refreshes its own history even if another panel kept the session subscribed. A cancelled or failed Activity recovery read does not block live updates for chat.",
      "check": "Vitest Background Work, activity history isolation, session history, and WebSocket recovery tests.",
      "surfaces": []
    },
    {
      "id": "child-detail-journey",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-004.1",
        "AC-AGENTS-BACKGROUND-WORK-004.3",
        "AC-AGENTS-SUBAGENT-LIFECYCLE-006.2"
      ],
      "owner": "02-child-activity",
      "setup": "Start the nested OpenCode fixture and let the root turn finish",
      "action": "Open the running Check job, release late text and a late tool, interrupt it, reload and reopen it from History",
      "expected": "Text and tool activity appear while running and after reload, absent from root replies, with one scroll owner and no page overflow",
      "check": "Managed Playwright nested-child tests plus inspection of captures",
      "surfaces": [
        "desktop/running",
        "desktop/reloaded",
        "phone/running",
        "phone/reloaded"
      ]
    }
  ]
}
```

## Verification

The most likely serious failure is activity that works only while chat already
has the messages. The reload step in `child-detail-journey` exposes it.

```bash
(cd apps/web && pnpm exec vitest run components/task/chat/background-work hooks/use-lazy-load-messages.test.ts hooks/domains/session/use-session-timeline.test.ts hooks/domains/session/use-session-messages.test.ts lib/ws/handlers/messages.test.ts lib/ws/client.test.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/task/chat/background-work hooks/domains/session/use-workload-activity-history.ts hooks/domains/session/use-session-messages.ts hooks/domains/session/use-session-messages.test.ts hooks/use-lazy-load-messages.test.ts hooks/domains/session/use-session-timeline.test.ts lib/ws/handlers/messages.ts lib/ws/client.test.ts lib/ws/client-test-socket.ts e2e/tests/task/opencode-background-work.spec.ts e2e/tests/task/mobile-opencode-background-work.spec.ts)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project chromium e2e/tests/task/opencode-background-work.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project mobile-chrome e2e/tests/task/mobile-opencode-background-work.spec.ts

## Files likely touched

- `apps/web/components/task/chat/background-work/workload-activity.tsx`
- `apps/web/components/task/chat/background-work/workload-activity.test.tsx`
- `apps/web/components/task/chat/background-work/background-work-panel.tsx`
- `apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx`
- `apps/backend/cmd/mock-agent/opencode_background_fixture.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output.go`
- Both OpenCode Background Work Playwright specs.

## Dependencies

Task 01.

## Risks

- A job detail may open before the chat or page past the compact transcript's
  oldest group. Confirm its reads do not populate the shared transcript cache.
- `MessageRenderer` was built for chat. Confirm nested cards expand without
  chat-only providers.

## Parallelism

`sequential`

## Inputs

- `message-renderer.tsx` and `tool-subagent-message.tsx` for nested cards.
- `projected-chat.ts` for compact chat entry and history isolation.

## Results

```json
[
  {
    "id": "activity-selection",
    "attempt": 1,
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/older-page-baseline.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/older-page-baseline.log": "8668251cc0e5d5e9b0e29a5659973d394da6f0e063c449480814c40ce85a82b5"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + working tree before pagination error handling",
    "digest": "d7a7d58beaa185fcff81b9f20fd612a3e5a0c954746c9bb54ba3bebe126ec582",
    "observed": "A rejected older-page request returned zero rows and never notified the caller.",
    "command": "pnpm exec vitest run hooks/use-lazy-load-messages.test.ts -t 'reports a failed raw page'"
  },
  {
    "id": "activity-selection",
    "attempt": 2,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/web-verified.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/message-deduplication.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/web-verified.log": "1e49383ff3776e50601a66d85fb47aa17cdec6a4e6c742b80217d83ecf449bc5",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/message-deduplication.log": "4ade77cbf68186572069cc999f14f978cbdc3c41f47e6e47202037aeb4e80403"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + OpenCode working tree",
    "digest": "d7a7d58beaa185fcff81b9f20fd612a3e5a0c954746c9bb54ba3bebe126ec582",
    "observed": "Only the selected child tree renders, without loading history for unsupported jobs. Initial and older-page errors can be retried. Focused web tests, lint, typecheck, and concurrent message-request deduplication passed.",
    "command": "Vitest for Background Work, useLazyLoadMessages, and the message-request deduplication case. Oxlint and pnpm run typecheck.",
    "resolution": "The shared pager reports failures to the activity view, which retries the same request."
  },
  {
    "id": "child-detail-journey",
    "attempt": 1,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/desktop-run.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/mobile-run.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/desktop-run.log": "354a7a2f2194f2ecbfcf51b2e252bea78e7152b3aa799af765e4e39323d7ece6",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/mobile-run.log": "23674625a490462f239ef60d6c7a193cd6f6aea06987113042956616e4e82700",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/opencode-background-work--nested-desktop-running.png": "0b3ea624780ae7329007359b496219495126e6082a9ae560dbb6943fc387ae8d",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/opencode-background-work--nested-desktop-reloaded.png": "ed8f3164e9535734b43450f955e8a1d87c4fba3d2cd1bbf5444a35c88d4db0f5",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/mobile-opencode-background-work--nested-phone-running.png": "37d900d36c0961ae352dab0e85485629e72f0252597a5f7cd82dfa094376466f",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/mobile-opencode-background-work--nested-phone-detail-reloaded.png": "d590c09c4ab2b0d82e38b06ad0c736e6bce1275037003ac87b5a1e54791358b0"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + OpenCode working tree",
    "digest": "d7a7d58beaa185fcff81b9f20fd612a3e5a0c954746c9bb54ba3bebe126ec582",
    "observed": "Three desktop and two phone tests passed. The visible details received late text and tool activity while open and retained both after settlement and reload. The four captures were inspected.",
    "command": "Managed host Playwright on opencode-background-work.spec.ts (chromium) and mobile-opencode-background-work.spec.ts (mobile-chrome), with build verification and captures enabled.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/running": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/opencode-background-work--nested-desktop-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The opened running job shows the late command and text together.",
        "visual_verdict": "pass",
        "visual": "The toolbar remains visible while Activity and the text output are grouped inside the detail."
      },
      "desktop/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/opencode-background-work--nested-desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Opening Check from History restores the command and text with its interrupted status.",
        "visual_verdict": "pass",
        "visual": "The status, Activity heading, command and retained text are readable in the same detail tab."
      },
      "phone/running": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/mobile-opencode-background-work--nested-phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The chip opens the Check detail and both late updates arrive in the open view.",
        "visual_verdict": "pass",
        "visual": "The status, Activity and text fit within the full-height view. The test measured Back and Close at 44 CSS pixels or larger."
      },
      "phone/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/mobile-opencode-background-work--nested-phone-detail-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Views and History reopen Check with its interrupted status, command, and retained text.",
        "visual_verdict": "pass",
        "visual": "The content stays within the phone viewport, with the navigation controls above the Activity and text."
      }
    }
  },
  {
    "id": "activity-selection",
    "attempt": 3,
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/history-baseline-confirmed.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/history-baseline-confirmed.log": "a7e8280add45c3e1b9bc1a66952d14e6e8e487134a18bbec7c67eaa0a6e37821"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + working tree before history isolation",
    "digest": "0ad3b385ac595eb4f44747e0d262ee2ff2d6027d09c1ea5a34a4752c5dbcc428",
    "observed": "Opening Activity caused chat to skip timeline_v1. Paging Activity inserted earlier-text after the first compact group.",
    "command": "pnpm exec vitest run components/task/chat/background-work/workload-activity-history.test.tsx",
    "resolution": "Reproduced both code review findings at the history boundary."
  },
  {
    "id": "activity-selection",
    "attempt": 4,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/web-results.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/web-results.log": "bf2ec2a1aa91a0eb25678cafef6c02cf0137070cdf10a01b7e7e609664911821"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "0ad3b385ac595eb4f44747e0d262ee2ff2d6027d09c1ea5a34a4752c5dbcc428",
    "observed": "Chat selects timeline_v1 after detail-first navigation. Older Activity pages and their retry leave compact chat rows unchanged. A live status update wins over a delayed snapshot without seeding raw chat. All 129 focused and adjacent tests, lint and typecheck passed.",
    "command": "Vitest for Background Work, the older-message hook, session timeline and WebSocket message handlers. Oxlint and pnpm run typecheck.",
    "resolution": "Activity keeps its fetched pages local and consumes live updates and deletions through existing session delivery."
  },
  {
    "id": "activity-selection",
    "attempt": 5,
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery-baseline.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery-baseline.log": "dca56593b6ca137a66a5fbaae9293e5ff672f483a8f68bbb2d385a94c2dc0d0d"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + before Activity delivery recovery",
    "digest": "d3956afabefa51b5496b42c9f72d016d44fd5173e578b57daf3a38acd346a266",
    "observed": "An isolated Activity read had no handler to refresh persisted activity when the session conversation stream needed recovery.",
    "command": "pnpm exec vitest run components/task/chat/background-work/workload-activity-history.test.tsx -t 'recovers a gap'",
    "resolution": "Isolated the missing recovery handler after the desktop regression."
  },
  {
    "id": "child-detail-journey",
    "attempt": 2,
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/desktop-run.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/desktop-run.log": "aff181a7ec8acf11ad17ac2d8b03a63a4503aeabc803ea89447dfd29cf6972ff"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + before Activity delivery recovery",
    "digest": "d3956afabefa51b5496b42c9f72d016d44fd5173e578b57daf3a38acd346a266",
    "observed": "The running job displayed its late text but had no tool activity after the delivery gap. Two adjacent desktop cases passed.",
    "command": "Managed Chromium Playwright run of opencode-background-work.spec.ts.",
    "resolution": "The isolated detail did not provide the conversation stream with a local recovery read."
  },
  {
    "id": "activity-selection",
    "attempt": 6,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/web-results-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/web-results-final.log": "d9a10534cf895dcff1f10897d473075d0e68b6aa56c707d1c0e2580c0daea576"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "d3956afabefa51b5496b42c9f72d016d44fd5173e578b57daf3a38acd346a266",
    "observed": "Chat stays compact, older Activity pages and retries leave chat rows unchanged, an in-flight older snapshot cannot replace newer recovered activity, and live tool completion stays visible. All 130 tests, lint and typecheck passed.",
    "command": "Vitest for Background Work, the older-message hook, session timeline and WebSocket message handlers. Oxlint and pnpm run typecheck.",
    "resolution": "Registered the job detail for the existing session recovery flow with a local read."
  },
  {
    "id": "child-detail-journey",
    "attempt": 3,
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final/desktop-run.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final/desktop-run.log": "6c3a56b9a03acb4d1e808a42763c229817ae4c829c7aeef92df5c93e093c10a1"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + before chat reactivation correction",
    "digest": "3e58775b770d54ab879dfae6a4657e5da55ad1488a77f592290e6ea8f1bb8a89",
    "observed": "The desktop job received and retained live activity. Returning to the legacy chat skipped its history refresh and missed the late tool.",
    "command": "Managed Chromium Playwright run with traces of opencode-background-work.spec.ts.",
    "resolution": "The chat hydration cache outlived its visible visit because the job kept the same subscription ready."
  },
  {
    "id": "activity-selection",
    "attempt": 7,
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/chat-reopen-baseline.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/chat-reopen-baseline.log": "baf9f409ec7e97e7bb6caae112f99fd0937dc4b90ef9f1ccab7efa7c7b305060"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + before chat reactivation correction",
    "digest": "3e58775b770d54ab879dfae6a4657e5da55ad1488a77f592290e6ea8f1bb8a89",
    "observed": "A second chat activation reused history from the first activation when the subscription readiness did not change.",
    "command": "pnpm exec vitest run hooks/domains/session/use-session-messages.test.ts -t 'reconciles on each activation'",
    "resolution": "Reproduced the shared-readiness skip observed in the desktop trace."
  },
  {
    "id": "activity-selection",
    "attempt": 8,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/web-results.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/web-results.log": "7d1786473100ae92db3a1fcf5fbb7d3ae8b6be2ee36761f60f25003f927ad0de"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "3e58775b770d54ab879dfae6a4657e5da55ad1488a77f592290e6ea8f1bb8a89",
    "observed": "Both compact-chat regressions pass. The local view recovers live tool delivery and keeps newer updates. Returning legacy chats reload their own history once per visit. All 167 tests, lint, and typecheck passed.",
    "command": "Vitest for Background Work, older messages, session messages, session timeline, and WebSocket message handlers. Oxlint and pnpm run typecheck.",
    "resolution": "Scope the chat hydration cache to its visible visit. Activity retains separate history pages."
  },
  {
    "id": "child-detail-journey",
    "attempt": 4,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/desktop-run.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/mobile-run.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/desktop-run.log": "2491d62f50e10ff8731e75d22df2ae36688583358365b1170101800ded7d293c",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/mobile-run.log": "71dc4c456b77798ef522388e188ae76ffdce0ba654843f38dc2474e07739bb8d",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/opencode-background-work--nested-desktop-running.png": "ed30cade7fdeab5db802de0d2b81ec45c9795b2d29bdb6932f672bfbd9454290",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/opencode-background-work--nested-desktop-reloaded.png": "6b2dbb1a21bfa5df9e1fb84fb2662b6855f92f0fd3dfab1240183f885d443c64",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/mobile-opencode-background-work--nested-phone-running.png": "37d900d36c0961ae352dab0e85485629e72f0252597a5f7cd82dfa094376466f",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/mobile-opencode-background-work--nested-phone-detail-reloaded.png": "d590c09c4ab2b0d82e38b06ad0c736e6bce1275037003ac87b5a1e54791358b0"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + review-corrected working tree",
    "digest": "3e58775b770d54ab879dfae6a4657e5da55ad1488a77f592290e6ea8f1bb8a89",
    "observed": "Three desktop and two phone tests passed. Live Activity and text reached open job details and persisted after reload. Switching back to chat still showed the late child tool. Inspected running and reloaded captures for both layouts.",
    "command": "Managed host Playwright on opencode-background-work.spec.ts (chromium) and mobile-opencode-background-work.spec.ts (mobile-chrome), with build verification and captures enabled.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/running": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/opencode-background-work--nested-desktop-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The opened running job shows the late command and text together.",
        "visual_verdict": "pass",
        "visual": "The toolbar remains visible while Activity and the text output are grouped inside the detail."
      },
      "desktop/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/opencode-background-work--nested-desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Opening Check from History restores the command and text with its interrupted status.",
        "visual_verdict": "pass",
        "visual": "The status, Activity heading, command and retained text are readable in the same detail tab."
      },
      "phone/running": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/mobile-opencode-background-work--nested-phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The chip opens the Check detail and both late updates arrive in the open view.",
        "visual_verdict": "pass",
        "visual": "The status, Activity and text fit within the full-height view. The test measured Back and Close at 44 CSS pixels or larger."
      },
      "phone/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/verified/mobile-opencode-background-work--nested-phone-detail-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Views and History reopen Check with its interrupted status, command, and retained text.",
        "visual_verdict": "pass",
        "visual": "The content stays within the phone viewport, with the navigation controls above the Activity and text."
      }
    },
    "resolution": "Activity recovers conversation delivery with a local page read. Returning chat visits refresh their own history even while the job remains subscribed."
  },
  {
    "id": "activity-selection",
    "attempt": 9,
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/baseline.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/baseline.log": "14a3774d83c08c0166469418b2383cb3bdf9c392a69107d68bc1a5be0ed96f2d"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + before Activity recovery was made best effort",
    "digest": "e71adee64d7846ee708d92b3367ea200a2ba315c35747f658e7d1825804f6d09",
    "observed": "With the real WebSocket client and a successful chat recovery handler, Activity cancellation and Activity read failure both left the buffered live update undelivered.",
    "command": "pnpm exec vitest run components/task/chat/background-work/workload-activity-history.test.tsx -t 'resumes live delivery'",
    "resolution": "Reproduced both ways the Activity handler could halt session delivery."
  },
  {
    "id": "activity-selection",
    "attempt": 10,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/web-results.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/web-results.log": "8405cd308c5c8e85932cf6b254441c524a4e09a43d0710eb71485c07cab9b465"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + working tree with Activity recovery correction",
    "digest": "e71adee64d7846ee708d92b3367ea200a2ba315c35747f658e7d1825804f6d09",
    "observed": "The real WebSocket client delivered the buffered update to the other consumer after both cancellation and failure. Activity showed Retry after failure, then loaded the missed rows and cleared the error. All 212 web tests, Oxlint and typecheck passed.",
    "command": "Vitest for Background Work, session history, session timeline and WebSocket suites. Oxlint and pnpm run typecheck.",
    "resolution": "The Activity handler waits for its local read and reports success to the transport. The detail owns its Retry state."
  },
  {
    "id": "child-detail-journey",
    "attempt": 5,
    "verdict": "fail",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/browser/mobile-layout-failure.txt"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/browser/mobile-layout-failure.txt": "7c871bd60dd6ea65999dcfabd7db641528b536a14f23cf6f59dc2ce0a3b8d239"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + working tree before settling the phone drawer",
    "digest": "e71adee64d7846ee708d92b3367ea200a2ba315c35747f658e7d1825804f6d09",
    "observed": "The phone received the live activity and text. Its geometry check measured the Back button at 43.999992 CSS pixels during drawer opening.",
    "command": "Managed mobile-chrome Playwright run of mobile-opencode-background-work.spec.ts with failure traces.",
    "resolution": "The test now waits for the drawer\u2019s finite animation before measuring its controls against the original 44-pixel minimum."
  },
  {
    "id": "activity-selection",
    "attempt": 11,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/web-results.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/web-results.log": "bd6a87ae010d04a34e7f9e87331e583ccd64328440c7c014b08b82925103c448"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + working tree with Activity recovery and settled phone measurement",
    "digest": "9eec1ffe513304a5a3326b4b3517f191267626d3584cb776c413315abc1ab0d4",
    "observed": "All 212 focused and adjacent web tests, Oxlint and typecheck passed. The transport recovery regressions remain green on the candidate with the phone test correction.",
    "command": "Vitest for Background Work, session history, session timeline and WebSocket suites. Oxlint including both OpenCode Playwright specs, then pnpm run typecheck.",
    "resolution": "Repeated the focused web checks after correcting the phone test measurement."
  },
  {
    "id": "child-detail-journey",
    "attempt": 6,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/desktop-run.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/mobile-run.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/desktop-run.log": "f996553cefb494505212ad390ce5cc13629c56588cf628ac1a3f88d153ae1e07",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/mobile-run.log": "c58ca86e2b98df12b0177d44f5f3b0d9fb41afd36ba58c8c1ecdf162bb9a8ac7",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/opencode-background-work--nested-desktop-running.png": "a1f68d5783dd9cd8507fa61b31b57bc6681033e95b2ef485215f41b7b431795d",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/opencode-background-work--nested-desktop-reloaded.png": "41e612f097b520acb489b0e2e8131d515026cff0b1c07319b4cf5e05b671e1e1",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/mobile-opencode-background-work--nested-phone-running.png": "37d900d36c0961ae352dab0e85485629e72f0252597a5f7cd82dfa094376466f",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/mobile-opencode-background-work--nested-phone-detail-reloaded.png": "d590c09c4ab2b0d82e38b06ad0c736e6bce1275037003ac87b5a1e54791358b0"
    },
    "revision": "cfe6b9455b58d497e020c36ca8e8910d183a0da9 + working tree with Activity recovery and settled phone measurement",
    "digest": "9eec1ffe513304a5a3326b4b3517f191267626d3584cb776c413315abc1ab0d4",
    "observed": "Three desktop and two phone tests passed with retries disabled. The live and reloaded job details showed both text and tool activity. The settled phone header passed the existing geometry assertions. All four captures were inspected.",
    "command": "Managed host Playwright for both OpenCode Background Work specs on chromium and mobile-chrome with verified builds, captures, failure traces and retries disabled.",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "review": {
      "desktop/running": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/opencode-background-work--nested-desktop-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The opened running job shows the late command and text together.",
        "visual_verdict": "pass",
        "visual": "The status and output controls stay visible above Activity and the text output."
      },
      "desktop/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/opencode-background-work--nested-desktop-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Opening Check from History restores its interrupted status, command, and text.",
        "visual_verdict": "pass",
        "visual": "The Activity heading, command and retained text are readable in the same detail tab."
      },
      "phone/running": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/mobile-opencode-background-work--nested-phone-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The chip opens Check and both late updates arrive in the visible detail.",
        "visual_verdict": "pass",
        "visual": "The status, Activity and text fit within the full-height view. Back and Close met the 44 CSS pixel minimum after the drawer settled."
      },
      "phone/reloaded": {
        "capture": "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/recovery/final/mobile-opencode-background-work--nested-phone-detail-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Views and History reopen Check with its status, command, and retained text.",
        "visual_verdict": "pass",
        "visual": "The content stays within the phone viewport, with the navigation controls above Activity and text."
      }
    },
    "resolution": "The phone spec measures the drawer controls after the finite opening animation completes."
  },
  {
    "id": "activity-selection",
    "attempt": 12,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/frontend-vitest.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/frontend-typecheck.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/frontend-oxlint.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/frontend-vitest.log": "f7ed2939574fab8b434dd3193c7e43ff2ecf303efdd8a3ee3bc7bd2f7305f47d",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/frontend-typecheck.log": "c41b3dd34f128f62c4779587c00da7ca82d03deb27a16c2ffd923d11e06a2b31",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/frontend-oxlint.log": "d8bb801d49da40c50ca56db9d5bc2615f0845ce4be960ba718da5211d8921f54"
    },
    "revision": "7679d029b0a5737dad623685fb7744f399ec6b76 + final fixup working tree",
    "digest": "4b32582cd616d668df7efd94a1d70e9122f41ca8057a5dd7a23431d113143328",
    "observed": "All 14 focused web test files passed (215 tests). Typecheck and Oxlint passed. Real WebSocket regressions cover Activity cancellation, recovery read failure, initial registration retry and stale Activity rows.",
    "command": "pnpm exec vitest run components/task/chat/background-work hooks/use-lazy-load-messages.test.ts hooks/domains/session/use-session-timeline.test.ts hooks/domains/session/use-session-messages.test.ts lib/ws/handlers/messages.test.ts lib/ws/client.test.ts; pnpm run typecheck; focused pnpm exec oxlint with --deny-warnings.",
    "resolution": "Retried failed session registration before history reads, made Activity recovery best effort for session delivery, and reset Activity-local pages and cached updates after a delivery gap."
  },
  {
    "id": "child-detail-journey",
    "attempt": 7,
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/desktop-e2e.log",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/phone-e2e.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/desktop-e2e.log": "2b4b7254f7c865bcf2948e5ad8fe1d9a597446a74aaa63ccad5d3f629e1ff1c6",
      "/root/.cache/kdev-control/runs/opencode-subagent-output-cd87b6a3/review/final-fixup/phone-e2e.log": "3fd4df7d7a4f5cb5781977cbdc8fbdca26d6f56017f98f504b298158a0b9a785"
    },
    "revision": "7679d029b0a5737dad623685fb7744f399ec6b76 + final fixup working tree",
    "digest": "4b32582cd616d668df7efd94a1d70e9122f41ca8057a5dd7a23431d113143328",
    "observed": "Three desktop tests and two phone tests passed. The runs used the simulated OpenCode provider and verified running and reloaded nested job details.",
    "command": "scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project chromium e2e/tests/task/opencode-background-work.spec.ts; scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --project mobile-chrome e2e/tests/task/mobile-opencode-background-work.spec.ts",
    "proof_environment": "local_simulated",
    "simulated_provider": true,
    "resolution": "Reran both Playwright specs against the final fixup candidate."
  }
]
```
