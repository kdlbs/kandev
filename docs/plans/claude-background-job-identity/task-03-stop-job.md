---
id: "03-stop-job"
specification_version: 1
title: "Stop one Claude job"
status: done
wave: 3
depends_on:
  - 01-merge-identity
  - 02-job-names
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-003
  - REQ-AGENTS-CLAUDE-BACKGROUND-JOBS-001
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-003.1
  - AC-AGENTS-BACKGROUND-WORK-003.3
  - AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.1
  - AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.2
  - AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.3
system_design:
  - ../../specs/agents/system-design/claude-background-shell-terminal-evidence.md
  - ../../specs/agents/system-design/acp-v2-preview.md
---

# Task 03: Stop one Claude job

## Summary

Expose Stop when the Claude bridge advertises cancellation and send a targeted `terminal/cancel`. The existing buttons then appear on desktop and phone.

## In scope

- Add `CancelTerminal` with a wire test to `kdlbs/acp-go-sdk`, then update the pin.
- Track terminal `capabilities.cancel` and declare `stop` for verified Claude shells only.
- Let a newer nonempty action declaration replace the stored one on merge.
- Implement `BackgroundWorkProvider` on the ACP v2 adapter without holding its lock during the request.
- Show a failed Stop in both details with existing localized copy.
- Handle `terminal/cancel` in the v2 mock agent and extend the shared browser flow to a launch in a turn Claude starts itself.

## Out of scope

- New buttons, bulk Stop, confirmation dialogs or summary-row controls.
- `session/cancel`, process signals and ACP v1.
- Upstream bridge changes and exit codes.

## Acceptance

1. Stop sends one request with the exact session and terminal; siblings and the current turn continue.
2. The job stays running after the acknowledgement and ends on the terminal exit.
3. Jobs without a current capability show no Stop, and a rejected or timed-out request is visible and not resent.

## ASCII UI preview

UI-02 from the [full preview](plan.md#ascii-ui-preview), for 001.3:

```text
Desktop: [Shell] [Running]   [Stop]
Phone:   [Shell] [Running]   [Stop 44px]
         (!) Could not stop this job
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work_action.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work_action_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go",
    "apps/backend/internal/agentctl/server/adapter/factory.go",
    "apps/backend/internal/task/service/background_work_alias.go",
    "apps/backend/internal/task/service/background_work_identity_test.go",
    "apps/backend/cmd/mock-agent/acp_preview.go",
    "apps/web/components/task/chat/background-work/background-work-panel.tsx",
    "apps/web/components/task/chat/background-work/background-work-panel.test.tsx",
    "apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx",
    "apps/web/e2e/helpers/claude-shell-identity.ts",
    "apps/web/e2e/tests/session/claude-shell-identity.spec.ts",
    "apps/web/e2e/tests/session/mobile-claude-shell-identity.spec.ts",
    "apps/backend/internal/task/service/background_work_alias_reconcile.go",
    "apps/backend/internal/task/service/background_work_alias_reconcile_test.go",
    "apps/backend/internal/task/service/background_work_legacy_repair_test.go",
    "apps/backend/internal/task/service/background_work.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go",
    "apps/backend/internal/task/service/background_work_exact_identity_test.go",
    "apps/web/components/task/chat/background-work/background-work.test.tsx",
    "apps/web/e2e/helpers/transient-turn-runtime-continuity.ts",
    ".changelog/pr-6113.json",
    "apps/web/components/task/chat/background-work/workload-action.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/pseudo/task.json"
  ],
  "scenarios": [
    {
      "id": "targeted-cancel",
      "ac": [
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.3",
        "AC-AGENTS-BACKGROUND-WORK-003.1"
      ],
      "risk": "high",
      "cadence": "early",
      "setup": "List two cancellable terminals over the wire fixture.",
      "action": "Stop the first by its launch ID.",
      "expected": "One terminal/cancel names the first terminal. It stays running until its exit; the second is unchanged.",
      "check": "Go wire test on the request frame and later observations",
      "surfaces": [],
      "owner": "03-stop-job"
    },
    {
      "id": "cancel-rejected",
      "ac": [
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.3",
        "AC-AGENTS-BACKGROUND-WORK-003.3"
      ],
      "setup": "Use ended, unknown, delisted, withdrawn, foreign-session and non-Claude jobs, plus a peer that errors or never replies.",
      "action": "Request Stop.",
      "expected": "Invalid targets including delisted jobs send nothing. Peer errors return failure and a timeout returns uncertain without a resend.",
      "check": "Go wire and service tests",
      "surfaces": [],
      "owner": "03-stop-job"
    },
    {
      "id": "job-journey",
      "ac": [
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.1",
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.2",
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.3"
      ],
      "cadence": "integrated",
      "setup": "Launch a described job in a turn the mock agent starts itself, then let that turn end.",
      "action": "Open the summary and detail, reload, press Stop, release the exit and open History.",
      "expected": "One named job throughout, including the phone detail header; successful Stop shows no error; Stop leaves it running until exit, then the chip clears and History keeps one ended row.",
      "check": "Managed Playwright, chromium and mobile-chrome, with API readback",
      "surfaces": [
        "desktop/summary",
        "desktop/detail",
        "phone/summary",
        "phone/detail"
      ],
      "owner": "03-stop-job"
    },
    {
      "id": "stop-failure-visible",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-003.3",
        "AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.3"
      ],
      "setup": "Render running details whose Stop action is rejected or has an uncertain outcome.",
      "action": "Press Stop.",
      "expected": "Rejected Stop shows existing failed copy and uncertain Stop shows localized uncertainty copy; both stay visible and Stop can be used again.",
      "check": "Vitest component test on both details",
      "surfaces": [
        "desktop/stop-error",
        "phone/stop-error"
      ],
      "owner": "03-stop-job"
    }
  ]
}
```

## Verification

Prove the wire request before the browser work. The highest risk is cancelling the turn instead of the job, so assert that no `session/cancel` is sent. Record the merged SDK revision in Results.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/... -run 'TestWire.*(Background|Terminal)' -count=1)
(cd apps/backend && go test -trimpath -race ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWireBackgroundShellStop' -count=1)
(cd apps/backend && go test -trimpath ./internal/task/service -run 'ClaudeShell|BackgroundWork' -count=1)
(cd apps/backend && go test -trimpath ./cmd/mock-agent -run 'Preview' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/chat/background-work)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/session/claude-shell-identity.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-claude-shell-identity.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/go.mod`
- `apps/backend/go.sum`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work_action.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work_action_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/tools.go`
- `apps/backend/internal/agentctl/server/adapter/factory.go`
- `apps/backend/internal/task/service/background_work_alias.go`
- `apps/backend/internal/task/service/background_work_identity_test.go`
- `apps/backend/cmd/mock-agent/acp_preview.go`
- `apps/web/components/task/chat/background-work/background-work-panel.tsx`
- `apps/web/components/task/chat/background-work/background-work-panel.test.tsx`
- `apps/web/components/task/chat/background-work/background-work-mobile-surface.tsx`
- `apps/web/e2e/helpers/claude-shell-identity.ts`
- `apps/web/e2e/tests/session/claude-shell-identity.spec.ts`
- `apps/web/e2e/tests/session/mobile-claude-shell-identity.spec.ts`

## Dependencies

01-merge-identity, 02-job-names

## Risks

The SDK change must merge in `kdlbs/acp-go-sdk` first. Tasks 01 and 02 can ship without it.

## Parallelism

`sequential`

## Inputs

- The linked system design and the plan's evidence section.
- Existing tests beside each listed source file.

## Results

Added typed `CancelTerminal` to `kdlbs/acp-go-sdk` (main `6e5770a2bfe2`, pinned `v0.13.6-0.20261223003450-6e5770a2bfe2`), enforced current listing/running eligibility before dispatch, declared targeted Stop only for capable Claude shells, shared one action-result helper preserving uncertainty, added localized uncertainty copy for every supported locale, showed the job title in the phone detail header, synchronized successful-Stop E2E assertions, and refreshed desktop/mobile captures. Evidence is under `~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/`.

```json
[
  {
    "id": "targeted-cancel",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "A targeted terminal/cancel names only the first session terminal by launch or shell ID, leaves both jobs running after acknowledgement until the first exits, does not hold the adapter lock, and never sends session/cancel.",
    "digest": "8712a0599c8b63dd26c73208d69eb027a713dd762fd1f6112fd53be02c305780",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-stop-race.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-stop.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/service-background-work.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-stop-race.log": "bbf98d3657a5fbf364a33e97ca0293510cb6a9a1e408cf2ca6d9b59fcd30f1d7",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-stop.log": "40918f065bccf24d4a91848cce818b93f90ecc3f9e7d959515f6dc22125c9fc6",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/service-background-work.log": "b556f7e42f28318c09582090d7c5ff47041b29b7982d7e335f45238d8b617257"
    }
  },
  {
    "id": "cancel-rejected",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Unknown, ended, delisted, withdrawn, foreign-session, unsupported and non-Claude targets send no request; a delisted resolver target is rejected before dispatch; a peer error returns failure without resend; a timeout returns uncertain without resend; capability withdrawal replaces the stored action declaration.",
    "digest": "8712a0599c8b63dd26c73208d69eb027a713dd762fd1f6112fd53be02c305780",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-stop-race.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-stop.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/service-background-work.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-stop-race.log": "bbf98d3657a5fbf364a33e97ca0293510cb6a9a1e408cf2ca6d9b59fcd30f1d7",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/acpv2-stop.log": "40918f065bccf24d4a91848cce818b93f90ecc3f9e7d959515f6dc22125c9fc6",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/service-background-work.log": "b556f7e42f28318c09582090d7c5ff47041b29b7982d7e335f45238d8b617257"
    }
  },
  {
    "id": "job-journey",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Desktop chromium and mobile-chrome Claude shell identity E2E passed on the final build: one named job appeared in a self-started turn, summary and detail showed description and command, the phone header showed the truncated job title, a correlated successful Stop response showed no error line, failed Stop stayed visible, exit cleared the chip and history kept one ended named row.",
    "digest": "8712a0599c8b63dd26c73208d69eb027a713dd762fd1f6112fd53be02c305780",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-desktop.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-mobile.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/claude-shell-identity--desktop-live.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/claude-shell-identity--desktop-detail.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-claude-shell-identity--phone-live.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-claude-shell-identity--phone-detail.png"
    ],
    "review": {
      "desktop/summary": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/claude-shell-identity--desktop-live.png",
        "simplicity": "The summary shows one named shell job with the existing Running work row and no new controls.",
        "visual": "Desktop popover displays Running work (1) with the full description and View all work cleanly above the composer.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/detail": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/claude-shell-identity--desktop-detail.png",
        "simplicity": "The detail keeps Shell, Running, Stop, command and output on one toolbar with no duplicate job identity.",
        "visual": "Desktop panel shows the full command, live output and a visible Stop button without clipping or overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/summary": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-claude-shell-identity--phone-live.png",
        "simplicity": "The phone summary presents one named job with a touch-sized row and no extra controls.",
        "visual": "Mobile sheet shows Running work (1) with the description, View all work and the close control within the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/detail": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-claude-shell-identity--phone-detail.png",
        "simplicity": "Phone detail places the truncated job name in the header beside Back and Close, and keeps the 44px Stop button beside status.",
        "visual": "The full-height phone detail shows Back, the job title, Running, Shell, Stop, Command, Copy command and output without horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-desktop.log": "dbdeee66dc616628206604a875aacb18135e8e04842652b7f052ee69288b13a8",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-mobile.log": "4e373d2365d12f87f2c716f04e0bc04ab493f6ac03cc7f4c4655b5d8063f9cfd",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/claude-shell-identity--desktop-live.png": "34b57e88b1b6285bd73322e51e7456fe2b9a9e92fc26424a1b52f6bf38aa5088",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/claude-shell-identity--desktop-detail.png": "0e7b470056c2f82a3f939a5e3984ced90d39ee9ae51457d4924a2da1e95e0b67",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-claude-shell-identity--phone-live.png": "7f9c78ead6bac706ecd589c3d271f4be104e1f0c44df4d8e3c50c4f6c94f018b",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-claude-shell-identity--phone-detail.png": "a9621417e38e80e52cf2baa4313abe5105cb489dec42498be6cb9d80e8e11c53"
    }
  },
  {
    "id": "stop-failure-visible",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Vitest background-work coverage on desktop and phone details asserts rejected Stop shows existing localized Action failed copy and uncertain Stop shows distinct localized uncertainty copy, keeps Stop enabled and clears the error after retry; final shell identity E2E captures the failed-Stop state on both surfaces.",
    "digest": "8712a0599c8b63dd26c73208d69eb027a713dd762fd1f6112fd53be02c305780",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/web-vitest-background-work.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-desktop.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-mobile.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/claude-shell-identity--desktop-stop-error.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-claude-shell-identity--phone-stop-error.png"
    ],
    "review": {
      "desktop/stop-error": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/claude-shell-identity--desktop-stop-error.png",
        "simplicity": "A rejected Stop shows one existing error line and leaves Stop usable without a new dialog or retry loop.",
        "visual": "Desktop detail shows the red Action failed line below the output while the Running state and Stop button stay visible.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/stop-error": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-claude-shell-identity--phone-stop-error.png",
        "simplicity": "The phone error sits directly under the detail header with the same existing Stop control still usable.",
        "visual": "Phone detail displays the job title in the header and Action failed in a single readable line above the command and output, with Stop still visible and tappable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/web-vitest-background-work.log": "319b27cbd78257bb4d49b46fb77086613f80a4880077f265f86023759dea5718",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-desktop.log": "dbdeee66dc616628206604a875aacb18135e8e04842652b7f052ee69288b13a8",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/e2e-mobile.log": "4e373d2365d12f87f2c716f04e0bc04ab493f6ac03cc7f4c4655b5d8063f9cfd",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/claude-shell-identity--desktop-stop-error.png": "ace68a85f35f77532218820953eb0a9427a4b2dcd501d8858f7f049a751e60fb",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/review-fix/captures/mobile-claude-shell-identity--phone-stop-error.png": "0db13a820543bf801f3eb552af5638644a8034e5dec77421c0deb5e50c2b7f05"
    }
  }
]
```
