---
id: "06-solo"
specification_version: 1
title: "Apply and undo the first card"
status: done
wave: 4
depends_on: ["01-status", "03-compiler", "04-drafts", "05-selection"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-CHAT-003
acceptance_criteria:
  - AC-PLUGINS-CHAT-003.2
system_design:
  - ../../specs/plugins/system-design/chat-plugins.md
---

# Task 06 · Apply and undo the first card

## Summary

Connect Apply and Rollback to browser confirmation and independent core recovery. Enable only on verified solo installs with Home available.

## In scope

Ask chat to build, rename, break, repair and roll back the card, repeat via Undo, remove first install and reload.

## Out of scope

Workspace publication.

## Acceptance

Exactly one live card follows the selected chat, failure retains the old title, Undo restores it or removes the first card and chat survives.

## ASCII UI preview

**UI-01 · Home after Apply**

```text
Desktop                                  Phone
Picker | Chat          My agent [Undo]   [Back] My agent  [Undo]
       | [Ask] [Send]  Alex  [Running]   Alex  [Running]
       |               [Open chat]       [Open chat]
Loading... / No chat [Start] / Offline [Retry]
Applying... / Failed [Recover] / Removed [Back to chat]
```

[AC-PLUGINS-CHAT-003.2 in context](plan.md#ascii-ui-preview). Compare captures against the shared layout rules.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/mcp/server/plugin_tools.go","apps/web/lib/plugins/host.ts","apps/web/components/plugins/home-view.tsx","apps/web/e2e/tests/auth/chat-plugin-solo.spec.ts","apps/web/e2e/tests/auth/mobile-chat-plugin-solo.spec.ts","apps/packages/plugin-sdk/src/index.ts","apps/web/lib/plugins/types.ts","apps/web/lib/plugins/host-api.ts","apps/web/lib/plugins/host-data.ts","apps/web/lib/plugins/host-data.test.ts","apps/packages/plugin-sdk/test/status-consumer.node.mjs","apps/backend/internal/plugins/status.go","apps/backend/internal/plugins/status_test.go","apps/backend/internal/plugins/compiler.go","apps/backend/internal/plugins/compiler_test.go","apps/backend/internal/plugins/recipes/status.tsx","scripts/release/test-plugin-compiler.sh","scripts/release/package-bundle.sh","scripts/release/package-npm-runtime.sh","scripts/release/verify-desktop-runtime.sh","Dockerfile","Dockerfile.universal","apps/backend/internal/mcp/profile/profile.go","apps/backend/internal/mcp/server/plugin_tools_test.go","apps/backend/internal/orchestrator/executor/executor_execute.go","apps/backend/internal/task/service/quick_chat_sessions.go","apps/backend/internal/mcp/server/server.go","apps/backend/internal/mcp/profile/builtin_catalog.go","apps/backend/internal/plugins/draft.go","apps/backend/internal/plugins/draft_test.go","apps/backend/internal/plugins/service_ui_only.go","apps/backend/internal/plugins/handlers_ui_only.go","apps/backend/internal/plugins/ui_only_transition.go","apps/backend/internal/plugins/ui_only_recovery.go","apps/backend/internal/plugins/private_trial_test.go","apps/web/lib/plugins/host-lifecycle.test.ts"],"scenarios":[{"id":"solo","ac":["AC-PLUGINS-CHAT-003.2"],"owner":"06-solo","setup":"Start signed in with one account, both apps off, a configured agent and no repo","action":"Ask chat to build, rename, break, repair and roll back the card, repeat via Undo, remove first install and reload","expected":"Exactly one live card follows the selected chat, failure retains the old title, Undo restores it or removes the first card and chat survives","check":"Run the solo specs \u201cedit and undo\u201d in light and dark with keyboard, long labels and a render crash, compare visible title to List after restart","surfaces":["desktop/loading","desktop/empty","desktop/live","desktop/offline","desktop/applying","desktop/failed","desktop/restored","desktop/removed","phone/loading","phone/empty","phone/live","phone/offline","phone/applying","phone/failed","phone/restored","phone/removed"],"cadence":"integrated"}]}
```

## Verification

AC-PLUGINS-CHAT-003.2 · Start signed in with one account, both apps off, a configured agent and no repo. Run the solo specs “edit and undo” in light and dark with keyboard, long labels and a render crash, compare visible title to List after restart. Retain phone and desktop screenshots, focus checks and server readback.

```bash
pnpm --dir apps install --frozen-lockfile
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project auth -- auth/chat-plugin-solo.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project mobile-chrome -- auth/mobile-chat-plugin-solo.spec.ts
```

## Files likely touched

- `apps/backend/internal/mcp/server/plugin_tools.go`
- `apps/web/lib/plugins/host.ts`
- `apps/web/components/plugins/home-view.tsx`
- `apps/web/e2e/tests/auth/chat-plugin-solo.spec.ts`
- `apps/web/e2e/tests/auth/mobile-chat-plugin-solo.spec.ts`

## Dependencies

01-status, 03-compiler, 04-drafts, 05-selection. Requires the app layer and blank Home.

## Risks

A crash after confirmation could hide Undo, so inject a render error and recover on a clean route.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-plugins.md) · REQ-PLUGINS-CHAT-003. See scenario inputs for the verification boundary.

## Results

Done. Home keeps chat at its normal width with a fixed 20rem card column beside it on wide containers and a phone title row below on narrow ones; the phone full view is unframed with a labelled back icon, title and Undo, and phone actions use the shared control face. Applying, failed, offline and removed states offer one action, a core error boundary catches live render crashes while keeping chat usable, failed loads keep the old title with Undo, and undoing the only card returns Home to normal and focuses the message box. Apply and rollback agent tools bind to the journal and `list_home_cards_kandev` returns card state. Covered by focused backend and web tests, `apps/web/e2e/tests/auth/chat-plugin-solo.spec.ts` (2 passed) and `mobile-chat-plugin-solo.spec.ts` (2 passed), and 18 screenshots under `/root/.cache/kdev-control/runs/workbench/chat-card/` covering live, phone row, offline, failed and removed in desktop/phone light/dark.
