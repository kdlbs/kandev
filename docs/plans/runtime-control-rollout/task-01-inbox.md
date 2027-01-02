---
id: "01-inbox"
specification_version: 1
title: "Promote Inbox"
status: cancelled
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-ROLLOUT-001
acceptance_criteria:
  - AC-PLATFORM-ROLLOUT-001.1
  - AC-PLATFORM-ROLLOUT-001.2
system_design:
  - ../../specs/platform/system-design/runtime-control-rollout.md
---

# Promote Inbox

## Summary

Cancelled on 2026-12-31 by user decision: Inbox returns to off by default in
production. [Inbox triage order 01](../inbox-triage/task-01-default-off.md)
replaces this order. The text and results below are historical.

Change only the Inbox production fallback and adjacent comments. Align configuration and Inbox guidance.

## In scope

REQ-PLATFORM-ROLLOUT-001 and affected contract tests. Extend existing fixtures, keep unrelated defaults intact.

## Out of scope

Other controls, new permissions and plugin implementation.

## Acceptance

- AC-PLATFORM-ROLLOUT-001.1 One answer remains in history, no outstanding duplicate. Dev and E2E stay on.
- AC-PLATFORM-ROLLOUT-001.2 Inbox hidden and route unavailable while off, history intact, locked on then default on after restart.

## ASCII UI preview

### UI-01 — Promote Inbox

AC-PLATFORM-ROLLOUT-001.1 and AC-PLATFORM-ROLLOUT-001.2. Workspace on desktop and phone.

```text
Inbox     [On]     Office [Off]
Questions > Answer > History | Failed
GitHub connected: PR attention
```

Use one scrolling column. On phones wrap labels and place actions below values. Preserve keyboard focus and accessible status text. Grouping and visibility are required, spacing and wording illustrative.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/runtimeflags/rollout_test.go",
    "apps/backend/internal/profiles/profiles.yaml",
    "apps/backend/internal/profiles/profiles_test.go",
    "apps/backend/internal/runtimeflags/registry.go",
    "apps/backend/internal/runtimeflags/service_test.go",
    "apps/web/e2e/tests/chat/needs-you-inbox-answer.spec.ts",
    "apps/web/e2e/tests/chat/mobile-needs-you-inbox-answer.spec.ts",
    "apps/backend/internal/backendapp/orchestrator.go",
    "apps/backend/internal/backendapp/clarification_unanswered_wiring_test.go",
    "apps/backend/internal/mcp/handlers/question_unanswered_test.go",
    "apps/web/e2e/helpers/inbox-pr-attention.ts",
    "apps/web/e2e/tests/chat/inbox-pr-attention.spec.ts",
    "apps/web/e2e/tests/chat/inbox-failed-tab.spec.ts",
    "apps/web/e2e/tests/chat/inbox-history-superseded.spec.ts",
    "apps/web/e2e/tests/chat/mobile-inbox-pr-attention.spec.ts",
    "apps/web/e2e/tests/chat/mobile-inbox-failed-tab.spec.ts",
    "apps/web/e2e/tests/chat/mobile-inbox-history-superseded.spec.ts"
  ],
  "scenarios": [
    {
      "id": "inbox-default",
      "ac": [
        "AC-PLATFORM-ROLLOUT-001.1"
      ],
      "owner": "01-inbox",
      "setup": "Office off, pending question, clean and upgraded stores",
      "action": "Start production and answer through Inbox, then reload",
      "expected": "One answer remains in history, no outstanding duplicate. Dev and E2E stay on",
      "check": "TestInboxRollout and TestInboxOverrides plus chat/needs-you-inbox-answer.spec.ts and chat/mobile-needs-you-inbox-answer.spec.ts. Capture assertions and screenshots on both layouts.",
      "surfaces": [
        "desktop/default",
        "desktop/reload",
        "phone/default",
        "phone/reload"
      ]
    },
    {
      "id": "inbox-recovery",
      "ac": [
        "AC-PLATFORM-ROLLOUT-001.2"
      ],
      "owner": "01-inbox",
      "setup": "Office off, pending question, clean and upgraded stores",
      "action": "Save off, restart, request Inbox directly, force on via environment, then unlock and reset",
      "expected": "Inbox hidden and route unavailable while off, history intact, locked on then default on after restart",
      "check": "TestInboxRollout and TestInboxOverrides plus chat/needs-you-inbox-answer.spec.ts and chat/mobile-needs-you-inbox-answer.spec.ts. Capture assertions and screenshots on both layouts.",
      "surfaces": [
        "desktop/disabled",
        "desktop/restored",
        "phone/disabled",
        "phone/restored"
      ]
    },
    {
      "id": "inbox-attention",
      "ac": [
        "AC-PLATFORM-ROLLOUT-001.1"
      ],
      "owner": "01-inbox",
      "setup": "Production fallback, Office off, failed task, superseded question and linked PR",
      "action": "Repeat with connected GitHub, absent integration and failed reads. Open Failed, history and PR attention, answer and reload",
      "expected": "Correct failure and history, scoped PRs only when available, answers work throughout",
      "check": "inbox-pr-attention, inbox-failed-tab and inbox-history-superseded pairs plus production pilot",
      "surfaces": [
        "desktop/failed",
        "desktop/history",
        "desktop/pr",
        "desktop/unavailable",
        "phone/failed",
        "phone/history",
        "phone/pr",
        "phone/unavailable"
      ]
    },
    {
      "id": "inbox-merge",
      "ac": [
        "AC-PLATFORM-ROLLOUT-001.2"
      ],
      "owner": "01-inbox",
      "setup": "Duplicate questions across an enabled and disabled restart",
      "action": "Query unanswered API and MCP include_unanswered, merge a duplicate, restart off and submit another pair",
      "expected": "Scoped answers when on. Off blocks route, omits extras, preserves existing merged_into and messages and writes no new merge",
      "check": "TestInboxToggleControlsUnansweredMCPAndDuplicateMerge and TestHandleListPendingQuestions variants with metadata readback",
      "surfaces": []
    }
  ]
}
```

## Verification

Follow the [pilot and release gates](plan.md#release-gates-and-owner-documents) and record evidence in Results.

Highest risk is losing a pending question or showing an answered one twice. Office off, pending question, clean and upgraded stores. For AC-PLATFORM-ROLLOUT-001.1, start production and answer through inbox, then reload. For AC-PLATFORM-ROLLOUT-001.2, save off, restart, request inbox directly, force on via environment, then unlock and reset. Record before and after values, relevant route responses and desktop and phone captures for each state. Use profile tests for real defaults and explicit matching overrides for E2E. Do not infer production behavior from E2E defaults. Run from root after manifest setup.

```bash
(cd apps/backend && go test -trimpath ./internal/profiles ./internal/runtimeflags ./internal/common/config -run 'Inbox|Profile|RuntimeFlag')
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/needs-you-inbox-answer.spec.ts tests/chat/inbox-pr-attention.spec.ts tests/chat/inbox-failed-tab.spec.ts tests/chat/inbox-history-superseded.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/chat/mobile-needs-you-inbox-answer.spec.ts tests/chat/mobile-inbox-pr-attention.spec.ts tests/chat/mobile-inbox-failed-tab.spec.ts tests/chat/mobile-inbox-history-superseded.spec.ts)
(cd apps/backend && go test -trimpath ./internal/backendapp ./internal/mcp/handlers -run "InboxToggle|HandleListPendingQuestions")
git diff --check
```

## Files likely touched

See scenario inputs and docs/public/configuration.md. Update affected owner specs alongside the rollout.

## Dependencies

None. Serialize shared file edits in manifest order.

## Risks

Losing a pending question or showing an answered one twice. Stop on mismatches and restore the prior override before retry.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/platform/requirements/runtime-control-rollout.md), [design](../../specs/platform/system-design/runtime-control-rollout.md) and the scenario files above.

## Resume

```json
{
  "progress": "Completed Inbox promotion and public configuration/session/operations guidance on the current working tree. Verified local profile/runtime-flag and documentation checks. Linked browser specs now pass locally; release evidence is still open.",
  "files": "Inbox rollout contracts, backend/admin route and merge gates, web settings/runtime-flag behavior, and docs/public configuration/sessions/operations guides recorded in Scenarios inputs.",
  "evidence": "Rebased onto origin/main 4efa800ddc on 2026-12-30 and reran the linked browser specs. A production-profile pilot with an upgrade from a main build passed for recovery. Receipts: inbox-recovery and inbox-merge pass, inbox-default blocked.",
  "remaining": "The restart answer failure observed in the pilot was traced to an answer reaching delivery before silent restore rebuilt the agent conversation. Open-bug-batch orders 09–10 add a bounded pre-claim wait, typed retry guidance when restore cannot finish, and desktop/phone restart coverage. inbox-attention still needs its eight surfaces and absent-integration variant.",
  "next": "Recheck inbox-default with renewed release evidence, then drive inbox-attention.",
  "code_complete": true
}
```

## Results

```json
[
  {
    "id": "inbox-default",
    "attempt": 1,
    "revision": "4efa800ddc8e2a7cbf1286cf26f51e173ace1690-dirty",
    "digest": "7a4f86727e9682d32a248ff97612545367bf884178c286d436293e78ab4b2d70",
    "observed": "Clean production-profile store (mock agent, Office off): the question was answered once through Inbox and reload showed the empty state on desktop and phone; TestInboxRollout covers dev and E2E defaults. Upgraded store (data written by the main build): the question was listed by default, but answering it after the restart returned HTTP 500 \"failed to resume clarification\". The same request fails when the second start is also the main build, so this branch did not introduce it.",
    "verdict": "blocked",
    "proof_kind": "local",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/desktop.log.txt",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/phone.log.txt",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/pilot-spec.ts.txt",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/inbox-contact-sheet.png",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-ssh-inbox.txt"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/desktop.log.txt": "c5ea6c13e5229e0ef9b7e65cf734526e14949ff0c3d8f84eeb97d9ca942f27b9",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-ssh-inbox.txt": "930909673741c44f6fb89f0d3937c287961d171db9de423b7f9987ca5dfbcb66",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/inbox-contact-sheet.png": "ccef8b224d91e4d297eff9380cb1b971139e00d4d4b6be220509fefe74673d76",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/phone.log.txt": "0d48f2dcd92afe378612f6dd488d5c340e3be3367559aa97f279dac5e0aa52a2",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/pilot-spec.ts.txt": "bb116365301b628f8040abf0f9844bd9792483856e749b97117016afacc4c899"
    },
    "observed_at": "2026-12-30T12:27:47Z"
  },
  {
    "id": "inbox-recovery",
    "attempt": 1,
    "revision": "4efa800ddc8e2a7cbf1286cf26f51e173ace1690-dirty",
    "digest": "7a4f86727e9682d32a248ff97612545367bf884178c286d436293e78ab4b2d70",
    "observed": "On both layouts, clean and upgraded stores: saved off hid Inbox and redirected the direct URL to Home, an environment lock forced it on and rejected edits with 409, unlocking kept the saved off, and reset restored the default with the earlier question intact.",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/desktop.log.txt",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/phone.log.txt",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/pilot-spec.ts.txt",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/inbox-contact-sheet.png",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-ssh-inbox.txt"
    ],
    "review": {
      "desktop/disabled": {
        "capture": "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/desktop-inbox-disabled.png",
        "simplicity": "No Inbox entry or placeholder remains; the direct URL lands on Home.",
        "visual": "Home board renders normally with no clipped or overlapping content.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/restored": {
        "capture": "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/desktop-inbox-restored.png",
        "simplicity": "Inbox returns in its usual place with the preserved question.",
        "visual": "One question row, count badge and tabs render without overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/disabled": {
        "capture": "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/phone-inbox-disabled.png",
        "simplicity": "No Inbox entry or placeholder remains; the direct URL lands on Home.",
        "visual": "Home board renders normally with no clipped or overlapping content.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/restored": {
        "capture": "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/phone-inbox-restored.png",
        "simplicity": "Inbox returns in its usual place with the preserved question.",
        "visual": "One question row, count badge and tabs render without overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/desktop-inbox-disabled.png": "750f8e8dd267ac0ecd25fb3fe855f3e35c5b9abbcb28a50f60d8f3fce86a22fd",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/desktop-inbox-restored.png": "31d76d9bdfb0a74e6defc1421264a59a8c855f378b13c5a1948e710b67d9c0ac",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/desktop.log.txt": "c5ea6c13e5229e0ef9b7e65cf734526e14949ff0c3d8f84eeb97d9ca942f27b9",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-ssh-inbox.txt": "930909673741c44f6fb89f0d3937c287961d171db9de423b7f9987ca5dfbcb66",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/inbox-contact-sheet.png": "ccef8b224d91e4d297eff9380cb1b971139e00d4d4b6be220509fefe74673d76",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/phone-inbox-disabled.png": "600268f7df8bdaad9d512ab47566a891aebbfaea382380a145b55b233a1d9c8a",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/phone-inbox-restored.png": "700a144e6858a496aedb7a3ce4086f307e8acf7a41c75e6e792e4997c99db5d5",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/phone.log.txt": "0d48f2dcd92afe378612f6dd488d5c340e3be3367559aa97f279dac5e0aa52a2",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/pilot-spec.ts.txt": "bb116365301b628f8040abf0f9844bd9792483856e749b97117016afacc4c899"
    },
    "observed_at": "2026-12-30T12:27:47Z"
  },
  {
    "id": "inbox-merge",
    "attempt": 1,
    "revision": "4efa800ddc8e2a7cbf1286cf26f51e173ace1690-dirty",
    "digest": "7a4f86727e9682d32a248ff97612545367bf884178c286d436293e78ab4b2d70",
    "observed": "TestInboxToggleControlsUnansweredMCPAndDuplicateMerge and the TestHandleListPendingQuestions variants passed.",
    "verdict": "pass",
    "proof_kind": "local",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-backendapp.txt",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-mcp.txt"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-backendapp.txt": "de303b91c01bf44eccfde6f0e3cd41fbb44ad67175a32d17e4d26596f0c1356e",
      "/home/worker/.cache/kdev-control/runs/rcr-pilot-20261230/go-mcp.txt": "16773c983c6994c8bc519ceeb1d2df5ea4df602fb569944415ebc302f2a04114"
    },
    "observed_at": "2026-12-30T12:27:47Z"
  }
]
```

## Notes

Implemented Inbox promotion: `KANDEV_FEATURES_NEEDS_YOU_INBOX` is on in prod, dev and E2E. Existing false overrides and environment locks continue to hide Inbox and its routes while preserving conversation history and merge metadata. Updated public sessions, configuration and operations guidance and focused profile/runtime-flag contracts. The linked E2E pairs passed locally on 2026-12-30.
