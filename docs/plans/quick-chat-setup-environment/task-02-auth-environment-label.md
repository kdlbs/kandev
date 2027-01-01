---
id: "02-auth-environment-label"
specification_version: 1
title: "Name the environment in auth guidance"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-SESSION-AUTHENTICATION-001
acceptance_criteria:
  - AC-AGENTS-SESSION-AUTHENTICATION-001.7
  - AC-AGENTS-SESSION-AUTHENTICATION-001.6
system_design:
  - ../../specs/agents/system-design/session-authentication-recovery.md
---

# Task 02: Name the environment in auth guidance

## Summary

Replace "the execution host" in authentication recovery guidance with the session's executor (and profile) name, so users know where to sign in.

## In scope

- Add `executor_profile_name` to the session DTO/projection (`executor_name` already exists).
- Add `formatEnvironmentLabel` (shared with Task 05) and `{{environment}}` variants of the two auth strings in all locales.
- Thread the label SessionRecoveryCard -> RecoveryAuthenticationGuidance -> ActionMessageDetails -> AuthMethodsPanel/GenericAuthPanel.

## Out of scope

- Executor selection UI.
- Login detection.

## Acceptance

- Card reads e.g. "Sign in on K8s · Dev" for a recorded binding.
- Missing names keep the current copy.
- i18n check passes for all locales.

## ASCII UI preview

UI-05 (AC-AGENTS-SESSION-AUTHENTICATION-001.7)

```text
! The agent could not start
  Copilot authentication is required. Sign in on K8s · Dev before retrying.
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/dto/dto.go",
    "apps/backend/internal/task/dto/task_session_summary_projection_test.go",
    "apps/backend/internal/task/models/session_summary.go",
    "apps/backend/internal/task/repository/sqlite/session.go",
    "apps/backend/internal/task/repository/sqlite/session_summary.go",
    "apps/backend/internal/task/repository/sqlite/session_summary_projection_test.go",
    "apps/backend/internal/task/service/service_sessions.go",
    "apps/web/lib/types/http.ts",
    "apps/web/lib/environment-label.ts",
    "apps/web/lib/environment-label.test.ts",
    "apps/web/components/task/chat/session-recovery-card.tsx",
    "apps/web/components/task/chat/messages/action-message-details.tsx",
    "apps/web/components/task/chat/messages/auth-methods-panel.tsx",
    "apps/web/components/task/chat/session-recovery-card-authentication.test.tsx",
    "apps/web/e2e/tests/chat/quick-chat-auth-recovery.ts",
    "apps/web/e2e/tests/chat/quick-chat-auth-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-auth-recovery.spec.ts",
    "apps/web/e2e/helpers/session-authentication-recovery.ts",
    "apps/web/e2e/tests/chat/quick-chat-helpers.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/components/task/chat/messages/action-message.tsx",
    "apps/web/components/task/chat/messages/action-message.test.tsx"
  ],
  "scenarios": [
    {
      "id": "env-label",
      "ac": [
        "AC-AGENTS-SESSION-AUTHENTICATION-001.7",
        "AC-AGENTS-SESSION-AUTHENTICATION-001.6"
      ],
      "setup": "session with recorded executor + profile names, auth failure",
      "action": "render recovery card",
      "expected": "environment name in summary and guidance",
      "check": "vitest session-recovery-card-authentication.test.tsx and managed Playwright quick-chat-auth-recovery.spec.ts plus mobile-quick-chat-auth-recovery.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "02-auth-environment-label"
    },
    {
      "id": "env-label-fallback",
      "ac": [
        "AC-AGENTS-SESSION-AUTHENTICATION-001.7"
      ],
      "setup": "no recorded names",
      "action": "render card",
      "expected": "existing execution-host copy",
      "check": "vitest session-recovery-card-authentication.test.tsx",
      "surfaces": [],
      "owner": "02-auth-environment-label"
    },
    {
      "id": "profile-name-projection",
      "ac": [
        "AC-AGENTS-SESSION-AUTHENTICATION-001.7"
      ],
      "setup": "session with executor profile",
      "action": "read session via projection after reload",
      "expected": "executor_profile_name present",
      "check": "go test ./internal/task/repository/sqlite -run SessionSummaryProjection",
      "surfaces": [],
      "owner": "02-auth-environment-label"
    }
  ]
}
```

## Verification

Check the label after reload, not only on the live failure event. Each scenario above lists its AC, setup, action, expected effect and check.

```bash
(cd apps/backend && go test -trimpath ./internal/task/repository/sqlite ./internal/task/dto -run 'Session' -count=1)
(cd apps && pnpm --filter @kandev/web test -- --run components/task/chat/session-recovery-card lib/environment-label)
(cd apps && pnpm --filter @kandev/web run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/quick-chat-auth-recovery.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/mobile-quick-chat-auth-recovery.spec.ts)
```

## Files likely touched

- `apps/backend/internal/task/dto/dto.go`
- `apps/backend/internal/task/dto/task_session_summary_projection_test.go`
- `apps/backend/internal/task/models/session_summary.go`
- `apps/backend/internal/task/repository/sqlite/session.go`
- `apps/backend/internal/task/repository/sqlite/session_summary.go`
- `apps/backend/internal/task/repository/sqlite/session_summary_projection_test.go`
- `apps/backend/internal/task/service/service_sessions.go`
- `apps/web/lib/types/http.ts`
- `apps/web/lib/environment-label.ts`
- `apps/web/lib/environment-label.test.ts`
- `apps/web/components/task/chat/session-recovery-card.tsx`
- `apps/web/components/task/chat/messages/action-message-details.tsx`
- `apps/web/components/task/chat/messages/auth-methods-panel.tsx`
- `apps/web/components/task/chat/session-recovery-card-authentication.test.tsx`
- `apps/web/src/locales/*`

## Dependencies

None

## Risks

- Session projection may not carry executor names on every read path (reload, reconnect); use the durable session fields, not live execution state.

## Parallelism

`parallel-safe` within wave 1 except shared locale catalogs; merge catalogs sequentially.

## Inputs

- [System design](../../specs/agents/system-design/session-authentication-recovery.md)
- [Plan](plan.md)

## Results

```json
[
  {
    "id": "env-label",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "6a0952c19924d187e069982c515a0ed6786fe77477e9537fc80de668060fbb8e",
    "observed": "Desktop and phone auth recovery passed with the recorded environment and profile name in login guidance.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/prior-evidence/desktop-e2e-auth-recovery-final-attempt-01.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo02-session-projection.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log": "ce300d8ba0b429f991ab78f406fa705099851a9fa1298cf96d93502ab2d9624b",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/prior-evidence/desktop-e2e-auth-recovery-final-attempt-01.log": "59f70984f9e22dba5c2198896668956314a933c29e67c1dfdf192d096d5d2e9a",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo02-session-projection.log": "d54ab566be54fd38dc1d8b5a85e4bfb0f89233b544def75faf3659563b510954",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-auth-recovery--desktop-quick-chat-auth-recovery.png": "a7ca55c5d7b2f9e2f14482c54f1f118d79d7e0c6bbf9bd00d799e461463d1e82",
      "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-auth-recovery--phone-quick-chat-auth-recovery.png": "3c4392eb9d8d410452bf1fc8a28c4fa4af63ceb55647743f81b34af85dc57f97"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-auth-recovery--desktop-quick-chat-auth-recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "The guidance names the environment above the sign-in action, so the required login location is clear.",
        "visual_verdict": "pass",
        "visual": "The recorded environment label stays readable beside the recovery actions."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/mobile-quick-chat-auth-recovery--phone-quick-chat-auth-recovery.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone recovery card tells the user which environment needs login and keeps retry reachable.",
        "visual_verdict": "pass",
        "visual": "The environment name and buttons remain legible at phone width."
      }
    }
  },
  {
    "id": "env-label-fallback",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "6a0952c19924d187e069982c515a0ed6786fe77477e9537fc80de668060fbb8e",
    "observed": "Session projection and focused web tests passed with generic execution-host guidance retained when no environment name resolves.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo02-session-projection.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log": "3a8601f3b7e42b9f757d319a804ab6c6f597ae6be6bb9871e5dc6c50503cbe6f",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo02-session-projection.log": "d54ab566be54fd38dc1d8b5a85e4bfb0f89233b544def75faf3659563b510954"
    },
    "verdict": "pass"
  },
  {
    "id": "profile-name-projection",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "6a0952c19924d187e069982c515a0ed6786fe77477e9537fc80de668060fbb8e",
    "observed": "SQLite session projection and DTO tests passed with the executor profile display name available after readback.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo02-session-projection.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo02-session-projection.log": "d54ab566be54fd38dc1d8b5a85e4bfb0f89233b544def75faf3659563b510954"
    },
    "verdict": "pass"
  }
]
```