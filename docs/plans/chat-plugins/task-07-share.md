---
id: "07-share"
specification_version: 1
title: "Approve one workspace version"
status: pending
wave: 5
depends_on: ["01-status", "03-compiler", "04-drafts", "05-selection", "06-solo"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CHAT-004
acceptance_criteria:
  - AC-PLUGINS-CHAT-004.1
system_design:
  - ../../specs/plugins/system-design/chat-plugins.md
---

# Task 07 · Approve one workspace version

## Summary

Enable authenticated shared installs and the stricter install setting. Keep member publication independent of author changes.

## In scope

Try strict confirmation, approve A once, edit B then C, undo, restart, reject a stale approval, revoke access and withdraw.

## Out of scope

Delegated authors or an agent approval tool.

## Acceptance

Members see only approved A and their own status until withdrawal or access loss, including after reconnect.

## ASCII UI preview

**UI-02 · Home and Plugins settings**

```text
Desktop dialog                  Phone bottom drawer
Only me [Review]                Only me [Review]
Team / v2 / Changes             Team / v2 / Changes
Runs with your access           Runs with your access
[Cancel] [Share]                [Cancel] [Share]
Shared v2 [Withdraw] / Changed [Review again]
Plugins > Go live   (Instant) (Confirm before running)
```

[AC-PLUGINS-CHAT-004.1 in context](plan.md#ascii-ui-preview). Compare captures against the shared layout rules.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/plugins/ui_only_transition.go","apps/backend/internal/plugins/handlers_ui_only.go","apps/backend/internal/plugins/policy.go","apps/web/components/plugins/home-view.tsx","apps/web/components/plugins/share-view.tsx","apps/web/e2e/tests/auth/chat-plugin-share.spec.ts","apps/web/e2e/tests/auth/mobile-chat-plugin-share.spec.ts","apps/packages/plugin-sdk/src/index.ts","apps/web/lib/plugins/types.ts","apps/web/lib/plugins/host-api.ts","apps/web/lib/plugins/host-data.ts","apps/web/lib/plugins/host-data.test.ts","apps/packages/plugin-sdk/test/status-consumer.node.mjs","apps/backend/internal/plugins/status.go","apps/backend/internal/plugins/status_test.go","apps/backend/internal/plugins/compiler.go","apps/backend/internal/plugins/compiler_test.go","apps/backend/internal/plugins/recipes/status.tsx","scripts/release/test-plugin-compiler.sh","scripts/release/package-bundle.sh","scripts/release/package-npm-runtime.sh","scripts/release/verify-desktop-runtime.sh","Dockerfile","Dockerfile.universal","apps/backend/internal/mcp/profile/profile.go","apps/backend/internal/mcp/server/plugin_tools.go","apps/backend/internal/mcp/server/plugin_tools_test.go","apps/backend/internal/orchestrator/executor/executor_execute.go","apps/backend/internal/task/service/quick_chat_sessions.go","apps/backend/internal/mcp/server/server.go","apps/backend/internal/mcp/profile/builtin_catalog.go","apps/backend/internal/plugins/draft.go","apps/backend/internal/plugins/draft_test.go","apps/backend/internal/plugins/service_ui_only.go","apps/backend/internal/plugins/ui_only_recovery.go","apps/backend/internal/plugins/private_trial_test.go","apps/web/lib/plugins/host.ts","apps/web/lib/plugins/host-lifecycle.test.ts","apps/web/e2e/tests/auth/chat-plugin-solo.spec.ts","apps/web/e2e/tests/auth/mobile-chat-plugin-solo.spec.ts"],"scenarios":[{"id":"share","ac":["AC-PLUGINS-CHAT-004.1"],"owner":"07-share","setup":"Start solo with A and activate a second account during Apply","action":"Try strict confirmation, approve A once, edit B then C, undo, restart, reject a stale approval, revoke access and withdraw","expected":"Members see only approved A and their own status until withdrawal or access loss, including after reconnect","check":"Run the share specs \u201cjoin during apply\u201d with separate browser identities and compare member entry bytes, direct links and owner inventory","surfaces":["desktop/private","desktop/review","desktop/shared","desktop/stale","desktop/revoked","desktop/settings","phone/private","phone/review","phone/shared","phone/stale","phone/revoked","phone/settings"],"cadence":"integrated"}]}
```

## Verification

AC-PLUGINS-CHAT-004.1 · Start solo with A and activate a second account during Apply. Run the share specs “join during apply” with separate browser identities and compare member entry bytes, direct links and owner inventory. Retain phone and desktop screenshots, focus checks and server readback.

```bash
pnpm --dir apps install --frozen-lockfile
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project auth -- auth/chat-plugin-share.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project mobile-chrome -- auth/mobile-chat-plugin-share.spec.ts
```

## Files likely touched

- `apps/backend/internal/plugins/ui_only_transition.go`
- `apps/backend/internal/plugins/handlers_ui_only.go`
- `apps/backend/internal/plugins/policy.go`
- `apps/web/components/plugins/home-view.tsx`
- `apps/web/components/plugins/share-view.tsx`
- `apps/web/e2e/tests/auth/chat-plugin-share.spec.ts`
- `apps/web/e2e/tests/auth/mobile-chat-plugin-share.spec.ts`

## Dependencies

01-status, 03-compiler, 04-drafts, 05-selection, 06-solo.

## Risks

Pruning may delete A when B becomes Previous.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-plugins.md) · REQ-PLUGINS-CHAT-004. See scenario inputs for the verification boundary.

## Results

Pending.
