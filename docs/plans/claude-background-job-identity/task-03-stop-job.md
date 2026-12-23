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
    "apps/web/e2e/helpers/transient-turn-runtime-continuity.ts"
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
      "setup": "Use ended, unknown, withdrawn, foreign-session and non-Claude jobs, plus a peer that errors or never replies.",
      "action": "Request Stop.",
      "expected": "Invalid targets send nothing. Peer errors return failure and a timeout returns uncertain without a resend.",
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
      "expected": "One named job throughout; Stop leaves it running until exit, then the chip clears and History keeps one ended row.",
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
      "setup": "Render running details whose Stop action fails.",
      "action": "Press Stop.",
      "expected": "The error is visible and Stop can be used again.",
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
(cd apps/backend && go test ./internal/agentctl/server/adapter/... -run 'TestWire.*(Background|Terminal)' -count=1)
(cd apps/backend && go test -race ./internal/agentctl/server/adapter/transport/acpv2 -run 'TestWireBackgroundShellStop' -count=1)
(cd apps/backend && go test ./internal/task/service -run 'ClaudeShell|BackgroundWork' -count=1)
(cd apps/backend && go test ./cmd/mock-agent -run 'Preview' -count=1)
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

Added typed `CancelTerminal` to `kdlbs/acp-go-sdk` (merged main commit `6e5770a2bfe2`, pinned `v0.13.6-0.20261223003450-6e5770a2bfe2`), declared targeted Stop capability, implemented adapter cancellation without holding the lock, localized both detail error paths and extended mock/E2E flows to a self-started turn. Fresh Go race/wire/service tests, Vitest, desktop/mobile E2E and captures passed.

```json
[
  {
    "id": "targeted-cancel",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "A targeted terminal/cancel names only the first session terminal by launch or shell ID, leaves both jobs running after acknowledgement until the first exits, does not hold the adapter lock, and never sends session/cancel.",
    "digest": "39d8d10d271e22401e039530fe8d439de6d8a574b3967e2fe7ccb0f7ba7f0494",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-stop-race.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/adapter-background-terminal.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-stop-race.log": "20f71b15009e97ca3466cf9deef7261eb259dd7f5f90d024f6f536052411505a",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/adapter-background-terminal.log": "225a64bdb07efcb8084277d8c3b2a8a189d1d185f3ebfcb82f785afe98172403"
    }
  },
  {
    "id": "cancel-rejected",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Unknown, ended, withdrawn, foreign-session, unsupported and non-Claude targets send no request; a peer error returns failure without resend; a timeout returns uncertain without resend; capability withdrawal replaces the stored action declaration.",
    "digest": "39d8d10d271e22401e039530fe8d439de6d8a574b3967e2fe7ccb0f7ba7f0494",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-stop-race.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-stop-capability.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/acpv2-stop-race.log": "20f71b15009e97ca3466cf9deef7261eb259dd7f5f90d024f6f536052411505a",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/service-stop-capability.log": "775c72c11fbbacb00cb746ead5f1fde6f60583ea34b275782d9ec0c44265ea77"
    }
  },
  {
    "id": "job-journey",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Desktop chromium and mobile-chrome Claude shell identity E2E passed on the final build: one named job appeared in a self-started turn, the summary/detail showed description and command, Stop sent one terminal/cancel and kept the job running until exit, failed Stop stayed visible, exit cleared the chip and history kept one ended named row.",
    "digest": "39d8d10d271e22401e039530fe8d439de6d8a574b3967e2fe7ccb0f7ba7f0494",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-shell-desktop.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-shell-mobile.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/claude-shell-identity--desktop-live.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/claude-shell-identity--desktop-detail.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-claude-shell-identity--phone-live.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-claude-shell-identity--phone-detail.png"
    ],
    "review": {
      "desktop/summary": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/claude-shell-identity--desktop-live.png",
        "simplicity": "The summary shows one named shell job with the existing Running work row and no new controls.",
        "visual": "Desktop popover displays Running work (1) with the full description and View all work cleanly above the composer.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/detail": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/claude-shell-identity--desktop-detail.png",
        "simplicity": "The detail keeps Shell, Running, Stop, command and output on one toolbar with no duplicate job identity.",
        "visual": "Desktop panel shows the full command, live output and a visible Stop button without clipping or overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/summary": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-claude-shell-identity--phone-live.png",
        "simplicity": "The phone summary presents one named job with a touch-sized row and no extra controls.",
        "visual": "Mobile sheet shows Running work (1) with the description, View all work and the close control within the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/detail": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-claude-shell-identity--phone-detail.png",
        "simplicity": "Phone detail places the 44px Stop button beside status and keeps command and output readable below.",
        "visual": "The full-height phone detail shows Back, Background Work, Running, Shell, Stop, Command, Copy command and output without horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-shell-desktop.log": "ce3c226498d55e844db31bee74182fcf47fdf5a517a036c17129ca9ea0725c0a",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-shell-mobile.log": "41e9303247128a4a7a6075c65b49d18b76618d666f353ff72e8025482d9f8ec0",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/claude-shell-identity--desktop-live.png": "69ed0a3a095404447d4038adc7e886ab9ac333d1495c2bcd9388748b20920641",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/claude-shell-identity--desktop-detail.png": "b8d7ddcd4ce032e3683a03d285372fdbbf54b564158a51a1336d1329d3d0f0f2",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-claude-shell-identity--phone-live.png": "b1a00a41cc89cdeacf577e49962cf93ca56615d8eb2989a069deb1fd6910b5fd",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-claude-shell-identity--phone-detail.png": "621de5cd3b9467aa0354dd4cad5de3cf6c4c53ed1a09bd66aa9ced0d5fe5680e"
    }
  },
  {
    "id": "stop-failure-visible",
    "attempt": 1,
    "revision": "3e59dca7cdd31fa50141f6134e7d07cbaf3c4fd2 + working tree",
    "observed": "Vitest background-work coverage on both desktop and phone details asserts a failed Stop shows existing localized Action failed copy, keeps Stop enabled and clears the error after retry; final shell identity E2E captures the same failed-Stop state on both surfaces.",
    "digest": "39d8d10d271e22401e039530fe8d439de6d8a574b3967e2fe7ccb0f7ba7f0494",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/web-vitest-background-work.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-shell-desktop.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-shell-mobile.log",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/claude-shell-identity--desktop-stop-error.png",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-claude-shell-identity--phone-stop-error.png"
    ],
    "review": {
      "desktop/stop-error": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/claude-shell-identity--desktop-stop-error.png",
        "simplicity": "A rejected Stop shows one existing error line and leaves Stop usable without a new dialog or retry loop.",
        "visual": "Desktop detail shows the red Action failed line below the output while the Running state and Stop button stay visible.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/stop-error": {
        "capture": "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-claude-shell-identity--phone-stop-error.png",
        "simplicity": "The phone error sits directly under the detail header with the same existing Stop control still usable.",
        "visual": "Phone detail displays Action failed in a single readable line above the command and output, with Stop still visible and tappable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/web-vitest-background-work.log": "7fc06d984ddc1cadd46ead034d3b0e398d3c276e37a63075612e011678d01fa7",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-shell-desktop.log": "ce3c226498d55e844db31bee74182fcf47fdf5a517a036c17129ca9ea0725c0a",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/e2e-shell-mobile.log": "41e9303247128a4a7a6075c65b49d18b76618d666f353ff72e8025482d9f8ec0",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/claude-shell-identity--desktop-stop-error.png": "f21da47aa657a634bf587c880827bbf01545cb27a1ab1d0a5bbb2bdf79046497",
      "~/.cache/kdev-control/runs/claude-background-job-identity-20261223/captures/mobile-claude-shell-identity--phone-stop-error.png": "d900cdad30d3e54e1d3272f1c0d6554a7a9480430a4e628bbcba4463cfa8bdf4"
    }
  }
]
```
