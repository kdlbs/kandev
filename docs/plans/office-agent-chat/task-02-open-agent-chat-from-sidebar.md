---
id: "02-open-agent-chat-from-sidebar"
title: "Open agent chat from the sidebar"
status: done
wave: 2
depends_on:
  - "01-persist-and-deliver-office-chat"
plan: "plan.md"
requirements:
  - REQ-OFFICE-AGENT-CHAT-001
  - REQ-OFFICE-AGENT-CHAT-002
acceptance_criteria:
  - AC-OFFICE-AGENT-CHAT-001.1
  - AC-OFFICE-AGENT-CHAT-001.2
  - AC-OFFICE-AGENT-CHAT-001.4
  - AC-OFFICE-AGENT-CHAT-002.2
  - AC-OFFICE-AGENT-CHAT-002.3
  - AC-OFFICE-AGENT-CHAT-002.5
  - AC-OFFICE-AGENT-CHAT-002.7
system_design:
  - ../../specs/office/system-design/agent-chat.md
---

# Open agent chat from the sidebar

Connect the authorized conversation to a dedicated route with desktop and phone layouts. Verify the route in the isolated local integration build first. External services and migration of the existing task conversation are outside this order.

## Acceptance

1. A distinct Chat action opens the selected agent's thread. Reload and back navigation preserve the conversation, and the profile and error actions retain their destinations.
2. The thread shows the blocking state or reply beside the relevant message. A failed request retains the text and can be retried without creating a duplicate message. The phone composer and back action remain reachable by touch.
3. Drafts survive route navigation and reload in the same tab, stay isolated across chats, and clear after a successful send.
4. The tested feature works in the local build with the prior PRs, and the existing task history is readable after restart.

## ASCII UI preview

UI-01: [Desktop sidebar and chat](plan.md#ascii-ui-preview)

```text
Agents                        Engineer
  Engineer [Chat]         You: What's next?
  Reviewer [Chat]        Engineer: The reviewer is checking the build.
                              [ Message Engineer... ] [Send]
```

UI-02: [Phone chat](plan.md#ascii-ui-preview)

```text
[Back] Engineer
You: What's next?
Queued for Engineer
[ Message Engineer... ] [Send]
```

Keep the header and composer in reach while the list scrolls. A named Chat control, full-width phone route, and localized status feedback are required. The sample task and spacing illustrate the layout.

## Implementation and verification

Use `apps/web/components/app-sidebar/sections/agents-section.tsx`, `apps/web/src/office-routes.tsx`, and the existing Office route data and localized UI primitives. Keep the chat client in the Office API domains and reuse the existing Markdown renderer. Add a desktop spec for the complete conversation and a phone spec for navigation and sending. Use the mock Office agent and causal waits.

Install the workspace dependencies with `pnpm install --frozen-lockfile` from `apps`. From `apps/web`:

```sh
pnpm run typecheck
pnpm run i18n:parity
pnpm exec playwright test tests/office/office-agent-chat.spec.ts tests/office/mobile-office-agent-chat.spec.ts --config=e2e/playwright.config.ts --workers=1 --project=chromium --project=mobile-chrome
```

Five desktop and mobile Playwright cases passed against the built backend. They covered sending and reopening a conversation after a backend restart, failed-send recovery, agent navigation, progress details and the touch target. In a Windows Office workspace, an agent used its signed chat session to update one of its own newly created cards and replied with the saved assignment. The existing task conversation was still readable after restart.
