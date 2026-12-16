---
id: "02-repository-destinations"
specification_version: 1
title: "Show repository Quick Chat destinations"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-QUICK-CHAT-KUBERNETES-001
acceptance_criteria:
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.6
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.7
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.8
  - AC-TASKS-QUICK-CHAT-KUBERNETES-001.9
system_design:
  - ../../specs/tasks/system-design/quick-chat-kubernetes-repositories.md
---

# Task 02: Repository destinations

## Summary

Show the destination before Send. Carry the selected profile through creation and recovery.

## In scope

Add server validation, scoped draft and retry fields, responsive choices and
recovery actions. Update translations, decision record, opening composer
contract, public docs and regression cases.

## Out of scope

New remote runtimes, configuration chat, schema migrations and policy changes.

## Acceptance

- Render the five approved states with keyboard and touch access.
- Prove the selected profile reaches the session and survives lost responses.
- Reject invalid pairs without allocation or draft loss.

## ASCII UI preview

See the [combined plan](plan.md#destination-amendment).

UI-02 (AC .6 to .9). Keep the existing composer. Labels are illustrative.

```text
Desktop
[web-app / main]                          [x]
[How does sign-in work?                Send]
[Run on: Kubernetes / Dev v]         [Agent]
  Host worktree
  Kubernetes / Dev     *
  Kubernetes / Staging

Phone
[web-app / main] [x]
[Prompt          Send]
[Run on: Dev v]
[Agent]
+-----------------------+
| Run on                |
| Host worktree         |
| Kubernetes / Dev    * |
| Kubernetes / Staging  |
+-----------------------+
```

Hide the row for host-only use. A single compatible remote gets a label.
Show committed branch guidance in the picker. For SSH or Sprites fallback,
show the host warning and Remove repository below the draft. Block Send
while resolving, when a choice is required, or when no destination is usable.
Offer retry on load failure and New Task for unsupported destinations.
Use a phone bottom sheet with focus return. Capture both layouts for all states.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/task/handlers/quick_chat_creation.go",
    "apps/backend/internal/task/handlers/quick_chat_executor_profile.go",
    "apps/backend/internal/task/handlers/quick_chat_kubernetes_test.go",
    "apps/backend/internal/task/handlers/task_http_handlers.go",
    "apps/web/components/quick-chat/quick-chat-creation.ts",
    "apps/web/components/quick-chat/quick-chat-destination.test.tsx",
    "apps/web/components/quick-chat/quick-chat-destination.tsx",
    "apps/web/components/quick-chat/quick-chat-repository-action.test.tsx",
    "apps/web/components/quick-chat/quick-chat-repository-action.tsx",
    "apps/web/components/quick-chat/quick-chat-setup-errors.ts",
    "apps/web/components/quick-chat/quick-chat-setup-fields.tsx",
    "apps/web/components/quick-chat/quick-chat-setup.test.tsx",
    "apps/web/components/quick-chat/quick-chat-setup.tsx",
    "apps/web/components/quick-chat/use-quick-chat-agent-selection.ts",
    "apps/web/components/quick-chat/use-quick-chat-creation.test.tsx",
    "apps/web/components/quick-chat/use-quick-chat-creation.ts",
    "apps/web/components/quick-chat/use-quick-chat-modal.ts",
    "apps/web/components/quick-chat/use-quick-chat-setup-draft.ts",
    "apps/web/e2e/tests/chat/mobile-quick-chat-repository.spec.ts",
    "apps/web/e2e/tests/chat/quick-chat-destination-flow.ts",
    "apps/web/e2e/tests/chat/quick-chat.spec.ts",
    "apps/web/hooks/domains/system/use-executor-policy.tsx",
    "apps/web/lib/api/domains/workspace-api.ts",
    "apps/web/src/locales/en/chat.json",
    "apps/web/src/locales/fr/chat.json",
    "apps/web/src/locales/ja/chat.json",
    "apps/web/src/locales/ko/chat.json",
    "apps/web/src/locales/pseudo/chat.json",
    "apps/web/src/locales/pt-pt/chat.json",
    "apps/web/src/locales/zh-cn/chat.json",
    "apps/web/src/locales/zh-hk/chat.json",
    "apps/web/src/locales/zh-tw/chat.json",
    "docs/decisions/2026-12-15-quick-chat-kubernetes-repositories.md",
    "docs/public/developer-tools.md",
    "docs/public/executors.md",
    "docs/public/use-kandev.md",
    "docs/specs/tasks/requirements/quick-chat-kubernetes-repositories.md",
    "docs/specs/tasks/requirements/quick-chat-repository-context.md",
    "docs/specs/tasks/system-design/quick-chat-kubernetes-repositories.md",
    "docs/specs/tasks/system-design/quick-chat-opening-composer.md"
  ],
  "scenarios": [
    {
      "id": "choice",
      "ac": [
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.7"
      ],
      "owner": "02-repository-destinations",
      "setup": "Host only, single Kubernetes and multiple profiles",
      "action": "Attach a repository and inspect or select the destination",
      "expected": "No extra host control, remote label or accessible menu and sheet. Confirm selected profile on the session.",
      "check": "Managed Playwright",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "fallback",
      "ac": [
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.8"
      ],
      "owner": "02-repository-destinations",
      "setup": "SSH and Sprites defaults with host enabled and disabled",
      "action": "Add and remove context, open New Task and return",
      "expected": "Announce host switch, block disabled execution, preserve the draft and restore default.",
      "check": "Managed Playwright",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "binding",
      "ac": [
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.9"
      ],
      "owner": "02-repository-destinations",
      "setup": "Two profiles and a foreign profile",
      "action": "Submit visible, hidden, mismatched and stale pairs and retry after default changes",
      "expected": "Validate before allocation and preserve accepted binding.",
      "check": "Go handler and metadata readback",
      "surfaces": []
    },
    {
      "id": "recovery",
      "ac": [
        "AC-TASKS-QUICK-CHAT-KUBERNETES-001.6"
      ],
      "owner": "02-repository-destinations",
      "setup": "Repository picker and saved attachment",
      "action": "Change access before Send and retry",
      "expected": "Show concise guidance and retain the draft on rejection.",
      "check": "Managed Playwright",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

The highest risk is a changed default between selection and retry. Drop the
first response, change the default and verify one session with the original
profile and one delivered message. Check the persisted IDs independently
of the displayed label. Test host policy denial with SSH and Sprites defaults.
Run the following from the respective application directories.

```bash
# apps/backend
go test ./internal/task/handlers -run QuickChat -count=1
# apps
pnpm --filter @kandev/web test -- --run components/quick-chat
pnpm run i18n:check
# apps/web
pnpm e2e:run --project chromium tests/chat/quick-chat.spec.ts
pnpm e2e:run --project mobile-chrome tests/chat/mobile-quick-chat-repository.spec.ts
```

## Files likely touched

See scenario inputs. Include all additional files before recording results.

## Dependencies

Use the existing PR implementation at d2a3e1ad. The prior broad acceptance
checks remain outstanding independently of these destination scenarios.

## Results

Implemented in `e3c09a9fc828`. The Quick Chat Go handler tests and all 246
Quick Chat frontend tests passed. These include explicit profile validation,
retry binding and draft recovery. The type and translation checks passed.

Managed Chromium and mobile Chrome tests passed for host repository creation
and for both destination scenarios. The browser tests use the real host
backend. They simulate SSH and Sprites defaults, Kubernetes profiles and a
rejected creation request. They check the submitted IDs, draft retention and
the Send button after profile removal. The mobile repository suite passed
all four tests.

Live remote execution and a lost response during a live Kubernetes session
remain unverified. Keep this work order open for that evidence.
