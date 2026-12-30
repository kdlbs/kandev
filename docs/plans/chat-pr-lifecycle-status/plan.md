---
created: 2026-12-29
status: done
requirements:
  - REQ-INTEGRATIONS-CHAT-PR-001
system_design:
  - ../../specs/integrations/system-design/chat-pr-links.md
legacy_specs: []
---

# Fix plan: Chat PR lifecycle status

## Overview

Chat chips show open PRs in gray, which reads as draft. Look up every PR that
the workspace can access and color the icon by the PR's own state.

## Evidence and root cause

A task message listed new PRs in `kandev-plugin-bitbucket`, `-voice`, `-nono`,
`-oidc` and `-cloudflare`. GitHub reported all five as open and not draft.

- `isKnownPublicGitHubRepository` skips PRs outside the workspace repository
  list. None of these repositories were in it, so loading the task sent no
  info requests. The server scope was `all` and would have allowed them.
- `resolvedStatusColor` gave open PRs without task data the muted color.

The user chose one simple state color and said CI does not matter in chat.
This amends 001.3 and adds 001.6.

## Scope

### In scope

- Lookup access, a concurrency limit and short reuse of successful results.
- State-only icon and badge colors for linked and unlinked PRs.

### Out of scope

- Sidebar, topbar and composer PR status, and provider API changes.
- Checks text in chip details, which stays when Kandev has it.
- Publication is deferred to the assigned PR step.

## Technical approach

In `apps/web/components/task/chat/messages`, remove the repository gate and
access key from `chat-pr-card-lookup.ts`, and add the queue and reuse window.
In `chat-pr-cards.tsx`, replace the task status color and CI corner with one
state color. The server already enforces access, so no new client state is
needed.

## ASCII UI preview

### UI-01 Chat chip states

Shared by desktop and phone. Only the icon color and badge color change.

```text
Before  [gray PR] #25    hover: kdlbs/kandev-plugin-bitbucket #25
After   [green PR] #25    hover: kdlbs/kandev-plugin-bitbucket #25
                                chore(deps): bump vitest to 5.1.0
                                [Open]
Draft   [gray PR] #26           [Draft]
```

## Tests

- 001.3: `chat-pr-cards.test.tsx`, state colors for linked and provider data.
- 001.6: `chat-pr-cards.test.tsx`, lookup outside the workspace list, refusal,
  concurrency limit and reuse.

## E2E tests

Extend `verifyChatPrCards` for 001.3 on `chromium` and `mobile-chrome`.

## Work orders

- [x] [Task 01: Show PR state on chat chips](task-01-state-chips.md)

## Verification results

Completed 2026-12-29.

- Seven new or changed component tests failed before the source edits. All 918
  tests in `components/task/chat/messages` pass after them.
- `typecheck` and `oxlint` on the changed files pass.
- The chat PR card and task PR observation specs pass on `chromium` and
  `mobile-chrome`, with a fresh backend and web build.

## Risks

- Each distinct unlinked PR now costs one GitHub request per message load.
- A linked chip no longer signals failing checks by color. The sidebar and
  composer still do.
