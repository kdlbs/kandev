---
id: "01-tool-card-outcomes"
specification_version: 1
title: "Show supported tool outcomes"
status: in_progress
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPACT-ACTIVITY-001
acceptance_criteria:
  - AC-UI-COMPACT-ACTIVITY-001.4
system_design:
  - ../../specs/ui/system-design/compact-chat-activity.md
---

# Task 01: Show supported tool outcomes

## Scope

Select the visible status from existing tool and permission messages.
Preserve existing permission actions, provider lifecycle handling, and stored
message data.

## Acceptance

- A failed tool shows the error icon even with approved permission. A running
  tool shows the spinner even with approved permission.
- An in-progress subagent shows Working during its own active turn. With no
  final result and no matching active turn, it shows Unknown.

See [UI-01](plan.md#ascii-ui-preview) for the shared desktop and phone layout.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/messages/tool-call-message.tsx",
    "apps/web/components/task/chat/messages/tool-call-message.test.tsx",
    "apps/web/components/task/chat/messages/tool-subagent-message.tsx",
    "apps/web/components/task/chat/messages/tool-subagent-message.test.tsx",
    "apps/web/components/task/chat/messages/tool-subagent-turn-status.test.tsx",
    "apps/web/components/task/chat/message-list-shared.tsx"
  ],
  "scenarios": [
    {
      "id": "tool-outcomes",
      "ac": ["AC-UI-COMPACT-ACTIVITY-001.4"],
      "owner": "01-tool-card-outcomes",
      "setup": "Use approved permission with a failed or running tool. Use an unfinished subagent with its own turn active, no active turn, or a later turn active.",
      "action": "Render the cards with the session message and turn data.",
      "expected": "Execution status takes priority over approval. The unfinished subagent displays Working in its own turn and Unknown outside it.",
      "check": "Run the focused Vitest suites below. Inspect failed and unknown outcomes on desktop and phone with synthetic session data.",
      "surfaces": ["desktop", "phone"]
    }
  ]
}
```

## Verification

```bash
cd apps/web
pnpm exec vitest run components/task/chat/messages/tool-call-message.test.tsx components/task/chat/messages/tool-subagent-message.test.tsx components/task/chat/messages/tool-subagent-turn-status.test.tsx
```

## Results

All 69 focused tests passed after moving the turn-status cases into their own
file. The affected files passed Oxlint. The repository documentation evaluator
accepted this package. Hosted CI will check the updated commit.
