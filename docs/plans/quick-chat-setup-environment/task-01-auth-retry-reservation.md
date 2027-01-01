---
id: "01-auth-retry-reservation"
specification_version: 1
title: "Release dispatch commit after startup failure"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
acceptance_criteria:
  - AC-AGENTS-SESSION-AUTHENTICATION-001.4
  - AC-AGENTS-SESSION-AUTHENTICATION-001.7
system_design:
  - ../../specs/agents/system-design/session-authentication-recovery.md
---

# Task 01: Release dispatch commit after startup failure

## Summary

After an agent bootstrap failure (for example `authentication_required`), every Restart session attempt fails with `workflow route dispatch is already committed` until the backend restarts. Release the task-level dispatch commit on terminal startup failure so an explicit retry after login succeeds.

## In scope

- Reproduce the leak with a failing orchestrator test before changing code.
- Release the one-shot commit when startup fails before the initial prompt callbacks run.
- Keep the fence for genuinely concurrent dispatches.

## Out of scope

- Recovery card copy (02).
- Provider login detection.

## Acceptance

- A test reproduces auth-rejected bootstrap → `fresh_start`, fails on the current code, and passes after the fix.
- A concurrent live dispatch still receives `ErrCeilingEntryDispatchCommitted`.
- No commit remains in `ceilingEntryDispatchCommits` after any terminal startup outcome in tests.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/ceiling_entry_lock.go",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/executor/executor_resume.go",
    "apps/backend/internal/orchestrator/session_launch.go",
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_startup.go",
    "apps/backend/internal/agent/runtime/lifecycle/session.go",
    "apps/backend/internal/orchestrator/ceiling_auth_retry_test.go",
    "apps/web/e2e/helpers/session-authentication-recovery.ts",
    "apps/web/e2e/tests/chat/quick-chat-auth-recovery.ts",
    "apps/web/e2e/tests/chat/quick-chat-auth-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-auth-recovery.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "auth-fresh-start",
      "ac": [
        "AC-AGENTS-SESSION-AUTHENTICATION-001.4",
        "AC-AGENTS-SESSION-AUTHENTICATION-001.7"
      ],
      "setup": "mock agent rejects bootstrap with authentication_required",
      "action": "explicit fresh_start recovery",
      "expected": "recovery admitted; no ErrCeilingEntryDispatchCommitted",
      "check": "go test ./internal/orchestrator -run TestFreshStartAfterAuthBootstrapFailureReleasesDispatchCommit",
      "surfaces": [],
      "owner": "01-auth-retry-reservation"
    },
    {
      "id": "concurrent-fence",
      "ac": [
        "AC-AGENTS-SESSION-AUTHENTICATION-001.4"
      ],
      "setup": "live dispatch holds commit",
      "action": "second route mutation",
      "expected": "ErrCeilingEntryDispatchCommitted",
      "check": "go test ./internal/orchestrator -run TestCeilingEntryDispatchCommit",
      "surfaces": [],
      "owner": "01-auth-retry-reservation"
    },
    {
      "id": "auth-restart-e2e",
      "ac": [
        "AC-AGENTS-SESSION-AUTHENTICATION-001.4"
      ],
      "setup": "mock-agent auth scenario task",
      "action": "fail, flip login fixture, click Restart session",
      "expected": "agent starts; no error toast",
      "check": "managed Playwright quick-chat-auth-recovery.spec.ts and mobile-quick-chat-auth-recovery.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "01-auth-retry-reservation"
    }
  ]
}
```

## Verification

Highest risk: releasing too early lets a successor route replace a live dispatch. Prove both the retry and the fence. Each scenario above lists its AC, setup, action, expected effect and check.

```bash
(cd apps/backend && go test -trimpath ./internal/orchestrator/... -run 'DispatchCommit|AuthBootstrap' -count=1)
(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle/... -run Startup -count=1)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/quick-chat-auth-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-quick-chat-auth-recovery.spec.ts)
```

## Files likely touched

- `apps/backend/internal/orchestrator/ceiling_entry_lock.go`
- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/executor/executor_resume.go`
- `apps/backend/internal/orchestrator/session_launch.go`
- `apps/backend/internal/orchestrator/dynamic_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_startup.go`
- `apps/backend/internal/agent/runtime/lifecycle/session.go`
- `apps/backend/internal/orchestrator/ceiling_auth_retry_test.go`
- `apps/web/e2e/tests/chat/quick-chat-auth-recovery.spec.ts`

## Dependencies

None

## Risks

- `startAgentProcess` already fires the failure callback, so the leak is probably elsewhere: a failure after readiness or without an initial prompt, or another `commitCeilingEntryDispatch` caller (prompt path, `dynamic_launch.go`). Reproduce first; update the design section with the real path.

## Parallelism

`parallel-safe` within wave 1 except shared locale catalogs; merge catalogs sequentially.

## Inputs

- [System design](../../specs/agents/system-design/session-authentication-recovery.md)
- [Plan](plan.md)

## Results

```json
[
  {
    "id": "auth-fresh-start",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "33f06bd00d6a3baa792024a16b8fa86197f7dd44df726f7e486a3fec62579fc2",
    "observed": "Fresh start after an authentication bootstrap error released only its own dispatch reservation; lifecycle startup tests also passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo01-dispatch-auth.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo01-lifecycle-startup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo01-dispatch-auth.log": "57206db9462003f860c81aca9a3430fa29eb86db1b88afea05c1388a138c2f98",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo01-lifecycle-startup.log": "b8de0cb9e7279f7d6fdb8644da526d72d6be102780677317768d82aa61b0f8a1"
    },
    "verdict": "pass"
  },
  {
    "id": "concurrent-fence",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "33f06bd00d6a3baa792024a16b8fa86197f7dd44df726f7e486a3fec62579fc2",
    "observed": "The dispatch race test passed: a live reservation still fences a concurrent route, and stale cleanup cannot release a successor commit.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo01-dispatch-auth-race.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo01-dispatch-auth-race.log": "9211dc55ac6096e489be7b3118b9146aaa9c400309bf23f01ae69258aeb94292"
    },
    "verdict": "pass"
  },
  {
    "id": "auth-restart-e2e",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "33f06bd00d6a3baa792024a16b8fa86197f7dd44df726f7e486a3fec62579fc2",
    "observed": "Managed desktop and phone auth-recovery flows passed through sign-in and explicit retry; the retry starts successfully after provider login state changes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/prior-evidence/desktop-e2e-auth-recovery-final-attempt-01.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log": "ce300d8ba0b429f991ab78f406fa705099851a9fa1298cf96d93502ab2d9624b",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/prior-evidence/desktop-e2e-auth-recovery-final-attempt-01.log": "59f70984f9e22dba5c2198896668956314a933c29e67c1dfdf192d096d5d2e9a",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-auth-recovery--desktop-quick-chat-auth-recovery.png": "a7ca55c5d7b2f9e2f14482c54f1f118d79d7e0c6bbf9bd00d799e461463d1e82",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-auth-recovery--phone-quick-chat-auth-recovery.png": "3c4392eb9d8d410452bf1fc8a28c4fa4af63ceb55647743f81b34af85dc57f97"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-auth-recovery--desktop-quick-chat-auth-recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "The recovery card names the environment before the sign-in and retry actions.",
        "visual_verdict": "pass",
        "visual": "The environment text and recovery controls remain readable in the desktop card."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-auth-recovery--phone-quick-chat-auth-recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "The recovery instructions make the next sign-in and retry actions clear.",
        "visual_verdict": "pass",
        "visual": "The environment name and touch controls fit the phone view without horizontal overflow."
      }
    }
  }
]
```