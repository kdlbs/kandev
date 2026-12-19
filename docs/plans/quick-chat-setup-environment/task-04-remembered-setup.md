---
id: "04-remembered-setup"
specification_version: 1
title: "Remembered Quick Chat setup"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-SETUP-002
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-SETUP-002.1
  - AC-TASKS-QUICK-CHAT-SETUP-002.2
  - AC-TASKS-QUICK-CHAT-SETUP-002.3
  - AC-TASKS-QUICK-CHAT-SETUP-002.4
  - AC-TASKS-QUICK-CHAT-SETUP-002.5
system_design:
  - ../../specs/tasks/system-design/quick-chat-setup-environment.md
---

# Task 04: Remembered Quick Chat setup

## Summary

Persist the last successful ordinary Quick Chat setup per user and workspace in backend user settings and hydrate new setups with last-used → workspace defaults → fallback.

## In scope

- `QuickChatLastUsedByWorkspace` model, DTO, store, boot projection.
- Write after successful allocation in the Quick Chat POST handler.
- Frontend hydration precedence, revalidation notices; sessionStorage keeps only draft text/attachments.

## Out of scope

- Environment chooser UI (05). Until 05, remembered executor/profile apply only under current rules (repos + Kubernetes).
- New source kinds (06); the stored type already allows them.

## Acceptance

- A new tab and a browser restart preselect the last successful setup.
- Without history, workspace defaults are used.
- Rejected or failed-before-allocation starts do not change the record.

## ASCII UI preview

UI-01 excerpt (AC-TASKS-QUICK-CHAT-SETUP-002.1): the prefilled chips and agent come from the remembered setup. See [plan](plan.md#ascii-ui-preview).

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/user/models/models.go",
    "apps/backend/internal/user/dto/dto.go",
    "apps/backend/internal/user/store/sqlite.go",
    "apps/backend/internal/user/service/service.go",
    "apps/backend/internal/user/controller/controller.go",
    "apps/backend/internal/backendapp/boot_state_routes.go",
    "apps/backend/internal/backendapp/helpers.go",
    "apps/backend/internal/task/handlers/task_handlers.go",
    "apps/backend/internal/task/handlers/quick_chat_creation.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/backend/internal/task/handlers/quick_chat_last_used.go",
    "apps/backend/internal/task/handlers/quick_chat_last_used_test.go",
    "apps/web/components/quick-chat/use-quick-chat-setup-draft.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-draft.test.ts",
    "apps/web/components/quick-chat/use-quick-chat-sources.ts",
    "apps/web/components/quick-chat/use-quick-chat-sources.test.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-errors.ts",
    "apps/web/components/quick-chat/quick-chat-setup-errors.test.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-environment.ts",
    "apps/web/components/quick-chat/quick-chat-setup.tsx",
    "apps/web/components/quick-chat/use-quick-chat-agent-selection.ts",
    "apps/web/lib/types/http-user-settings.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/hooks/use-ensure-user-settings.ts",
    "apps/web/e2e/tests/chat/quick-chat-setup-memory.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-helpers.ts",
    "apps/web/e2e/tests/chat/quick-chat-setup-memory-flow.ts",
    "apps/web/components/task-create-dialog-mixed-repository-chips.tsx",
    "apps/web/components/task-create-dialog-workspace-folder-chip.tsx",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "apps/backend/internal/backendapp/boot_state_user_settings_test.go",
    "apps/backend/internal/backendapp/e2e_reset.go",
    "apps/backend/internal/backendapp/e2e_reset_test.go",
    "apps/backend/internal/user/controller/controller_test.go",
    "apps/backend/internal/user/service/quick_chat_last_used_test.go",
    "apps/backend/internal/user/service/service_test.go",
    "apps/backend/internal/user/service/user_settings_cas_test.go",
    "apps/backend/internal/user/store/quick_chat_last_used_test.go",
    "apps/backend/internal/user/store/sqlite_last_seen_cas_test.go",
    "apps/backend/internal/user/store/sqlite_test.go",
    "apps/backend/internal/user/store/store.go",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/hooks/use-ensure-user-settings.test.ts",
    "apps/web/lib/ssr/user-settings.ts",
    "apps/web/lib/ssr/user-settings.test.ts",
    "apps/web/lib/ws/handlers/users.test.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-setup-memory.spec.ts"
  ],
  "scenarios": [
    {
      "id": "remember-across-tabs",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-002.1",
        "AC-TASKS-QUICK-CHAT-SETUP-002.3"
      ],
      "setup": "start a chat with agent B and repo X",
      "action": "open a new browser context, new Quick Chat",
      "expected": "agent B and repo X preselected",
      "check": "managed Playwright quick-chat-setup-memory.spec.ts",
      "surfaces": [
        "desktop",
        "phone"
      ],
      "owner": "04-remembered-setup"
    },
    {
      "id": "defaults-fallback",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-002.1"
      ],
      "setup": "no history; workspace defaults set",
      "action": "open setup",
      "expected": "workspace default agent and executor",
      "check": "vitest use-quick-chat-setup-draft.test.ts",
      "surfaces": [],
      "owner": "04-remembered-setup"
    },
    {
      "id": "no-write-on-reject",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-002.2"
      ],
      "setup": "ambiguous profile rejection",
      "action": "POST",
      "expected": "settings unchanged (independent readback)",
      "check": "go test ./internal/task/handlers -run QuickChatLastUsed",
      "surfaces": [],
      "owner": "04-remembered-setup"
    },
    {
      "id": "stale-revalidate",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-002.4"
      ],
      "setup": "remembered profile deleted, repo removed",
      "action": "open setup",
      "expected": "fallback notice; repo chip error with remove; Send blocked",
      "check": "vitest use-quick-chat-setup-draft.test.ts",
      "surfaces": [
        "desktop"
      ],
      "owner": "04-remembered-setup"
    },
    {
      "id": "stale-folder-revalidate",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-002.4"
      ],
      "setup": "the last-used folder path has been deleted",
      "action": "hydrate remembered sources and validate the folder with list-dir",
      "expected": "the remembered source is invalid, Quick Chat submission is gated, and a creation race shows localized copy without the host path",
      "check": "Vitest use-quick-chat-sources.test.tsx and quick-chat-setup-errors.test.ts; desktop and phone Playwright recheck pending PR CI",
      "surfaces": [],
      "owner": "04-remembered-setup"
    },
    {
      "id": "concurrent-settings",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-002.3"
      ],
      "setup": "record exists",
      "action": "ordinary settings update",
      "expected": "record preserved (SQLite and Postgres)",
      "check": "go test ./internal/user/store -run PreservingQuickChatLastUsed",
      "surfaces": [],
      "owner": "04-remembered-setup"
    },
    {
      "id": "config-untouched",
      "ac": [
        "AC-TASKS-QUICK-CHAT-SETUP-002.5"
      ],
      "setup": "config chat",
      "action": "start",
      "expected": "record unchanged",
      "check": "go test ./internal/task/handlers -run QuickChatLastUsed",
      "surfaces": [],
      "owner": "04-remembered-setup"
    }
  ]
}
```

## Verification

Read the settings back through the API, not the UI, for write/no-write checks. Each scenario above lists its AC, setup, action, expected effect and check.

```bash
(cd apps/backend && go test -trimpath ./internal/task/handlers ./internal/user/... ./internal/backendapp -run 'QuickChat|LastUsed' -count=1)
(cd apps && pnpm --filter @kandev/web test -- --run components/quick-chat)
(cd apps/web && pnpm e2e:run --project chromium tests/chat/quick-chat-setup-memory.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/chat/quick-chat-setup-memory.spec.ts)
```

## Files likely touched

- `apps/backend/internal/user/models/models.go`
- `apps/backend/internal/user/dto/dto.go`
- `apps/backend/internal/user/store/sqlite.go`
- `apps/backend/internal/user/service/service.go`
- `apps/backend/internal/user/controller/controller.go`
- `apps/backend/internal/backendapp/boot_state_routes.go`
- `apps/backend/internal/backendapp/helpers.go`
- `apps/backend/internal/task/handlers/task_handlers.go`
- `apps/backend/internal/task/handlers/quick_chat_creation.go`
- `apps/backend/internal/task/handlers/task_http_handlers.go`
- `apps/backend/internal/task/handlers/quick_chat_last_used.go`
- `apps/backend/internal/task/handlers/quick_chat_last_used_test.go`
- `apps/web/components/quick-chat/use-quick-chat-setup-draft.ts`
- `apps/web/components/quick-chat/use-quick-chat-setup-draft.test.ts`
- `apps/web/components/quick-chat/quick-chat-setup.tsx`
- `apps/web/components/quick-chat/use-quick-chat-agent-selection.ts`
- `apps/web/lib/types/http-user-settings.ts`
- `apps/web/lib/state/slices/settings/types.ts`
- `apps/web/hooks/use-ensure-user-settings.ts`
- `apps/web/e2e/tests/chat/quick-chat-setup-memory.spec.ts`
- `apps/web/src/locales/*`

## Dependencies

None

## Risks

- Concurrent settings writes: add SQLite JSON and Postgres JSONB patch queries, and preserve the new key in `UpsertUserSettingsPreservingTaskCreateLastUsed`; run store tests with `KANDEV_TEST_POSTGRES_DSN`. Closing a setup tab must not clear the remembered setup.

## Parallelism

`parallel-safe` within wave 1 except shared locale catalogs; merge catalogs sequentially.

## Inputs

- [System design](../../specs/tasks/system-design/quick-chat-setup-environment.md)
- [Plan](plan.md)

## Results

CI fixup for PR #6016: the SQLite E2E reset uses the repository database binding for its SQL placeholders. From `apps/backend`, `go run ./cmd/sqlguard ./internal` and `go test ./internal/backendapp -run ^TestE2EResetClearsQuickChatLastUsedForWorkspace$ -count=1` passed with `GOFLAGS="-trimpath -p=2"`.

```json
[
  {
    "id": "remember-across-tabs",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "21ef7be7e271dba19d59993933669a4684ab81ca9fd4dab941f471693384e354",
    "observed": "Desktop and phone E2E tests selected a setup, opened a new tab, and restored the last successful agent, sources, and executor from API-backed settings.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo04-remembered-setup.log",
      "docs/plans/quick-chat-setup-environment/evidence/remembered-setup-restored-desktop.png",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-setup-memory-flow--quick-chat-memory-before.png",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-setup-memory-flow--quick-chat-memory-before-phone.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/desktop-final-green-attempt-37/run.log": "49560a135a97b734d21ea3ffa880dc91d8539d4804b9bed6d24e05e11a94ba2e",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261217/mobile-final-attempt-38/run.log": "ce300d8ba0b429f991ab78f406fa705099851a9fa1298cf96d93502ab2d9624b",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo04-remembered-setup.log": "8eac0a9e3956b1039d94efe2515df3cca624c862c3cfca458a341affbedffea7",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-setup-memory-flow--quick-chat-memory-before.png": "9aff181b3cd105c8662b17db3b34e23a61ce43ecf0a11eaeb016f5fdb598e486",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-setup-memory-flow--quick-chat-memory-restored.png": "834493c3df852164715cbf6fc97fa9092e74a72422d9477defa3522802f99eed",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-setup-memory-flow--quick-chat-memory-before-phone.png": "d7775de0fce3032031db072131d88b1e8e1528054ba812a3ecf37848c4cbeff2",
      "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-setup-memory-flow--quick-chat-memory-restored-phone.png": "5dff912c56ba55c2b8401c088a32ed149ab3325adcfc0dac36d705c430f21f1b",
      "docs/plans/quick-chat-setup-environment/evidence/remembered-setup-restored-desktop.png": "834493c3df852164715cbf6fc97fa9092e74a72422d9477defa3522802f99eed"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-setup-memory-flow--quick-chat-memory-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "The restored agent and sources are already selected, so the user can continue directly.",
        "visual_verdict": "pass",
        "visual": "The remembered setup is visible without displacing the composer."
      },
      "phone": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/phone/quick-chat-setup-memory-flow--quick-chat-memory-restored-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The phone setup restores its previous choices and keeps the primary action reachable.",
        "visual_verdict": "pass",
        "visual": "The restored source chips and toolbar fit the phone layout."
      }
    }
  },
  {
    "id": "defaults-fallback",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "21ef7be7e271dba19d59993933669a4684ab81ca9fd4dab941f471693384e354",
    "observed": "Focused setup-draft Vitest cases passed with workspace defaults used when no last-used setup exists.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log": "3a8601f3b7e42b9f757d319a804ab6c6f597ae6be6bb9871e5dc6c50503cbe6f"
    },
    "verdict": "pass"
  },
  {
    "id": "no-write-on-reject",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "21ef7be7e271dba19d59993933669a4684ab81ca9fd4dab941f471693384e354",
    "observed": "Backend handler and store tests passed; after an ambiguous-profile rejection, an independent settings readback retained the previous Quick Chat setup.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo04-remembered-setup.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/postgres-last-used-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/postgres-last-used-check.log": "8242e537f52e578c42c29e069c6a56840dcf8c58e5a4e3b4980975252c4ae4ee",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo04-remembered-setup.log": "8eac0a9e3956b1039d94efe2515df3cca624c862c3cfca458a341affbedffea7"
    },
    "verdict": "pass"
  },
  {
    "id": "stale-revalidate",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "21ef7be7e271dba19d59993933669a4684ab81ca9fd4dab941f471693384e354",
    "observed": "Focused setup-draft tests passed; stale agent/executor/source values revalidated to the existing fallback and block Send until the source issue is resolved.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log",
      "docs/plans/quick-chat-setup-environment/evidence/remembered-setup-stale-fallback-desktop.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/web-focused-vitest-final.log": "3a8601f3b7e42b9f757d319a804ab6c6f597ae6be6bb9871e5dc6c50503cbe6f",
      "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-setup-memory-flow--quick-chat-memory-stale-fallback-desktop.png": "9fd4609cdafe59b2a3be693e90f6cc3e5b0b67307dda3f02c2edb34eddd71d7a",
      "docs/plans/quick-chat-setup-environment/evidence/remembered-setup-stale-fallback-desktop.png": "b2c72d4a693b301dd3646a032e8464a947b2b3e72020fc520a99945cbe5d1282"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "docs/plans/quick-chat-setup-environment/evidence/desktop/quick-chat-setup-memory-flow--quick-chat-memory-stale-fallback-desktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The stale source is identified with a remove action and Send remains blocked; the fallback is explicit.",
        "visual_verdict": "pass",
        "visual": "The fallback notice and source error are readable in the desktop composer."
      }
    }
  },
  {
    "id": "concurrent-settings",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "21ef7be7e271dba19d59993933669a4684ab81ca9fd4dab941f471693384e354",
    "observed": "SQLite and disposable PostgreSQL preservation tests passed; ordinary user-settings updates retained the Quick Chat last-used record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo04-remembered-setup.log",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/postgres-last-used-check.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/postgres-last-used-check.log": "8242e537f52e578c42c29e069c6a56840dcf8c58e5a4e3b4980975252c4ae4ee",
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo04-remembered-setup.log": "8eac0a9e3956b1039d94efe2515df3cca624c862c3cfca458a341affbedffea7"
    },
    "verdict": "pass"
  },
  {
    "id": "config-untouched",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; current order digest identifies inputs)",
    "digest": "21ef7be7e271dba19d59993933669a4684ab81ca9fd4dab941f471693384e354",
    "observed": "Quick Chat handler and settings-store tests passed; configuration chats did not change the stored last-used Quick Chat record.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo04-remembered-setup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/implementation-final/wo04-remembered-setup.log": "8eac0a9e3956b1039d94efe2515df3cca624c862c3cfca458a341affbedffea7"
    },
    "verdict": "pass"
  },
  {
    "id": "stale-folder-revalidate",
    "attempt": 1,
    "revision": "b6c93146a811d76e7157ae0e07c6406d72e99001 (dirty workspace; focused Vitest on 2026-12-19)",
    "observed": "Focused Vitest passed: a missing remembered folder is revalidated with list-dir, marked invalid, and blocks submission; an invalid workspace source race uses localized copy without exposing the host path.",
    "evidence": [
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/review-r1/touched-vitest-post-format.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/review-r1/touched-vitest-post-format.log": "35f16e5203dd79a7c411798d30cd58f256da2e30ea2043e7dc15cc4bbb8f5817"
    },
    "verdict": "pass",
    "digest": "21ef7be7e271dba19d59993933669a4684ab81ca9fd4dab941f471693384e354"
  }
]
```


R1 (AC-TASKS-QUICK-CHAT-SETUP-002.4) is fixed at the unit boundary. Desktop and phone Playwright rechecks are pending PR CI. The local managed E2E attempt was stopped during backend compilation before the browser scenario ran; see `/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/review-r1/setup-memory-desktop-attempt-2-status.json` and `/root/.cache/kdev-control/runs/quick-chat-setup-environment-20261218/review-r1/kandev-run.e2e.UVbK2cmr.log`.