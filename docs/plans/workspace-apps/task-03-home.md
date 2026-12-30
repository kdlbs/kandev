---
id: "03-home"
specification_version: 1
title: "Quick Chat on empty Home"
status: in_progress
wave: 3
depends_on: ["02-kanban"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-WORKSPACE-APPS-004
acceptance_criteria:
  - AC-UI-WORKSPACE-APPS-004.1
  - AC-UI-WORKSPACE-APPS-004.2
system_design:
  - ../../specs/ui/system-design/workspace-apps.md
---

# Task 03 · Quick Chat on empty Home

## Summary

The empty workspace starts Quick Chat or guides the user to agent setup. It retains the existing session lifecycle.

## In scope

- Fill the existing core Home body using QuickChatSetup and the single useQuickChatModal owner. Share draft and acceptance handling. Show up to three recent workspace chats and retain access to older sessions. Respect the saved profile and workspace default. Preselect a sole available profile or open the picker on Send. Route permitted users without a profile to agent setup.
- Keep setup work behind the empty Home route. Scope drafts and pending receipts by surface, user and workspace. Lock synchronously before dispatch and reconcile ambiguous results with the existing creation ID. Preserve text and attachments on rejection. Ignore stale completions after switching.
- Keep the existing mobile menu sheet for the picker. Compose inline for direct access on every visit. Let PageShell scroll when space runs out, respect safe areas and keep touch targets at least 44px. Focus automatically only on desktop.
- Check every state in both themes. Verify the layout with pseudo-localization and the longest picker label. Compare cold JavaScript bytes, HTTP requests and WebSocket actions against the parent with Kanban on and off. Require no extra startup requests with Kanban on. Leave sidebar and future app tiles out of scope.

## Out of scope

New chat transport, task creation rules and onboarding redesign.

## Acceptance

- Keep the composer usable with the phone keyboard open. Keep the editor still when sending or showing a rejection. Retries after lost acknowledgement must leave exactly one session and opening message.
- Preserve the recovery path and confirm it after reload on both form factors.

## ASCII UI preview

[Combined views](plan.md#ascii-ui-preview)

### UI-04 · Quick Chat on empty Home

AC-UI-WORKSPACE-APPS-004.1, AC-UI-WORKSPACE-APPS-004.2

```text
Desktop sidebar + picker | Phone menu -> picker
Home -> centred Quick Chat + recent chats -> session | No profile -> Connect an agent
```

Required layout states for desktop and phone include loading, empty workspace, no agent, restricted setup, centred composer, keyboard open, sending, retry and accepted session.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/public/use-kandev.md",
    "apps/web/components/quick-chat/quick-chat-agent-picker.tsx",
    "apps/web/components/quick-chat/quick-chat-home-setup.tsx",
    "apps/web/components/quick-chat/quick-chat-home-target.ts",
    "apps/web/components/quick-chat/quick-chat-modal.tsx",
    "apps/web/components/quick-chat/quick-chat-provider.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-fields.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-layout.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-profile-validation.test.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-test-support.tsx",
    "apps/web/components/quick-chat/quick-chat-setup.tsx",
    "apps/web/components/quick-chat/use-quick-chat-agent-selection.ts",
    "apps/web/components/quick-chat/use-quick-chat-creation.test.tsx",
    "apps/web/components/quick-chat/use-quick-chat-creation.ts",
    "apps/web/components/quick-chat/use-quick-chat-modal.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-draft-generation.test.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-draft.ts",
    "apps/web/components/workspace-home-recent-chats.tsx",
    "apps/web/components/workspace-home.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/tests/auth/workspace-apps-kanban-access.spec.ts",
    "apps/web/e2e/tests/settings/mobile-workspace-apps-home.spec.ts",
    "apps/web/e2e/tests/settings/workspace-apps-home-journeys.ts",
    "apps/web/e2e/tests/settings/workspace-apps-home.spec.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-helpers.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-journeys.ts",
    "apps/web/e2e/tests/settings/workspace-apps-kanban-visual.ts",
    "apps/web/hooks/domains/settings/agent-list-resource.test.ts",
    "apps/web/hooks/domains/settings/agent-list-resource.ts",
    "apps/web/hooks/domains/settings/use-settings-data.ts",
    "apps/web/lib/navigation/workspace-apps.ts",
    "apps/web/src/kanban-route-startup.test.tsx",
    "apps/web/src/kanban-route.tsx",
    "apps/web/src/locales/en/settings.json",
    "apps/web/src/locales/fr/settings.json",
    "apps/web/src/locales/ja/settings.json",
    "apps/web/src/locales/ko/settings.json",
    "apps/web/src/locales/pseudo/settings.json",
    "apps/web/src/locales/pt-pt/settings.json",
    "apps/web/src/locales/zh-cn/settings.json",
    "apps/web/src/locales/zh-hk/settings.json",
    "apps/web/src/locales/zh-tw/settings.json"
  ],
  "scenarios": [
    {
      "id": "send",
      "ac": [
        "AC-UI-WORKSPACE-APPS-004.1"
      ],
      "owner": "03-home",
      "setup": "all off, two workspaces and selectable profile",
      "action": "switch drafts, send, lose acknowledgement, reconnect and retry",
      "expected": "picker and composer remain usable, draft scoped, exactly one session and opening message",
      "check": "Run send in both Playwright files below and review rendered states, focus and keyboard access. Compare with components/quick-chat/use-quick-chat-creation.test.tsx case send. Seed four chats and verify three recent entries, correct reopen identity, access to the fourth via history and no cross-workspace leakage.",
      "surfaces": [
        "desktop/composer",
        "desktop/keyboard",
        "desktop/pending",
        "desktop/retry",
        "desktop/session",
        "phone/composer",
        "phone/keyboard",
        "phone/pending",
        "phone/retry",
        "phone/session",
        "desktop/recent",
        "phone/recent"
      ]
    },
    {
      "id": "connect",
      "ac": [
        "AC-UI-WORKSPACE-APPS-004.2"
      ],
      "owner": "03-home",
      "setup": "no workspace then workspace with no profile",
      "action": "load, fail and retry profile fetch, check restricted viewer, configure agent and return",
      "expected": "no premature send or setup, permitted setup returns to usable chat",
      "check": "Run connect in both Playwright files below and review rendered states, focus and keyboard access. Compare with hooks/domains/settings/agent-list-resource.test.ts case connect.",
      "surfaces": [
        "desktop/no-workspace",
        "desktop/loading",
        "desktop/error",
        "desktop/restricted",
        "desktop/connect",
        "desktop/ready",
        "phone/no-workspace",
        "phone/loading",
        "phone/error",
        "phone/restricted",
        "phone/connect",
        "phone/ready"
      ]
    }
  ]
}
```

## Verification

A retry can duplicate an accepted message. Drop the acknowledgement and count sessions and first messages after reconnect. Use the real Quick Chat fixture with a test agent. Compare persisted session IDs and first messages before and after retry.
Run the scenario cases above on both projects. Record independent readback,
screens and keyboard review per state. Install dependencies once per fresh
worktree. Apply the package checks in [the plan](plan.md#tests).

```bash
set -e
pnpm --dir apps install --frozen-lockfile
pnpm --dir apps/web exec vitest run components/quick-chat/use-quick-chat-creation.test.tsx hooks/domains/settings/agent-list-resource.test.ts components/quick-chat/use-quick-chat-setup-draft-generation.test.ts components/quick-chat/quick-chat-setup-profile-validation.test.tsx
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/settings/workspace-apps-home.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-workspace-apps-home.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --shards 1 --project auth tests/auth/workspace-apps-kanban-access.spec.ts
git diff --check
```

## Files likely touched

- `apps/web/components/workspace-home.tsx`
- `apps/web/components/quick-chat/quick-chat-modal.tsx`
- `apps/web/components/quick-chat/quick-chat-setup.tsx`
- `apps/web/components/quick-chat/use-quick-chat-modal.ts`
- `apps/web/components/quick-chat/use-quick-chat-creation.ts`
- `apps/web/components/quick-chat/use-quick-chat-creation.test.tsx`
- `apps/web/lib/navigation/workspace-apps.ts`
- `apps/web/e2e/tests/settings/workspace-apps-home.spec.ts`
- `apps/web/e2e/tests/settings/mobile-workspace-apps-home.spec.ts`
- `apps/web/e2e/fixtures/test-base.ts`
- All supported settings locale files listed in Scenarios.

## Dependencies

02-kanban.

## Risks

A retry can duplicate an accepted message. Drop the acknowledgement and count sessions and first messages after reconnect.

## Parallelism

sequential

## Inputs

[Design](../../specs/ui/system-design/workspace-apps.md), REQ-UI-WORKSPACE-APPS-004, the source inventory above and the existing startup-page Playwright patterns.

## Results

Pending.
