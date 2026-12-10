---
created: 2026-12-10
status: implemented
requirements:
  - REQ-AGENTS-ACP-SESSION-EVENTS-003
  - REQ-AGENTS-ACP-SESSION-EVENTS-004
  - REQ-AGENTS-ACP-SESSION-EVENTS-008
  - REQ-AGENTS-ACP-SESSION-EVENTS-009
system_design:
  - ../../specs/agents/system-design/acp-session-events.md
legacy_specs: []
---

# Implementation plan for provider session notices

## Overview

Revise the warning path in PR #5802 into shared session notice delivery.
First carry Copilot's recurring conditions and other structured advisories
through it. Then enable standard ACP notices and add the native Codex warning
mapping. The Agents system owns event normalization and the observable
transcript contract. [PR #5802](https://github.com/kdlbs/kandev/pull/5802)

The [previous notice work order](../acp-schema-1-28-adoption/task-04-provider-notices.md)
identified a gap between saving a status message and committing the journal
cursor. This revision uses the atomic session projection established by the
[Copilot fix](../copilot-skill-budget-warning/plan.md) for all admitted notices.

## Scope

### In scope

- One session notice event, projection, authorized detail view, and transcript renderer.
- Structured advisory events from Copilot, Codex, Claude, and compatible ACP agents.
- The verified Copilot managed-plugin fallback and exact skill-budget echo pair.
- Upgrade and replay of previous Copilot warning data on SQLite and PostgreSQL.
- Desktop and phone coverage for the same transcript outcomes.

### Out of scope

- New text-only detectors, process-level notices without a session owner, and
  Codex or Claude advisory extensions outside the confirmed wire shapes.
- Parsing transport stderr, replaying old assistant messages as notices,
  presenting warning toasts, or adding warning controls.
- Provider policy, failure, quota, permission, and retry handling.

## Technical approach

1. Reuse the ACP FIFO, agentctl journal, and backend session projection locks.
   Introduce `streams.SessionNotice`, `task_session_notices`, and the committed
   `session.notice_changed` snapshot. Map old and new Copilot event tags to
   one key per recognized condition. Backfill existing timestamps and
   skill-budget details.
2. Read notices in the authorized session detail view. Use the existing
   WebSocket subscription, conditional detail reconciliation, and
   `StatusMessage` presentation. Reuse the transcript position and unread
   divider rules from the Copilot fix.
3. Advertise the standard capability on journaled interactive ACP launches
   with the projector. Admit Codex app-server warnings with an explicit
   active root thread. Use the receipt key for advisory occurrences that lack
   a provider condition.

The session-owned table supports both recurring conditions and independent
occurrences. It also supplies durable proof for each accepted receipt.
The messages table requires a turn foreign key. Session metadata permits full
replacement through its own writers.

### Provider compatibility

| Provider | Transport and evidence | Handling | Fallback |
|---|---|---|---|
| Copilot skill budget | Native `session.warning` and adjacent ACP echo, captured in issue #5799 | One row with the latest details | Ordinary provider output when the journaled subscription is unavailable |
| Copilot plugin refresh | Native `managed_plugins` condition and the captured ID-less marketplace fallback | One condition row with its first time and localized label | Existing exact fallback for older Copilot launches |
| Other Copilot advisories | [Structured Copilot warning data](https://github.com/microsoft/copilot-sdk/blob/main/nodejs/src/generated/session-events.ts#L3652-L3716) with a category and display message | One row per delivered occurrence | Request-linked or action-bearing events stay with their provider |
| Claude | Standard ACP `notice` on model fallback in the [0.100.0 bridge](https://github.com/agentclientprotocol/claude-agent-acp/blob/v0.100.0/docs/air-extensions.md#categories-and-actions) | One row per delivered occurrence | Provider's transcript fallback when the capability is absent |
| Codex ACP and other ACP agents | [Codex ACP notice support](https://github.com/agentclientprotocol/codex-acp/blob/main/readme-dev.md) and the [ACP notice schema](https://agentclientprotocol.com/protocol/v1/prompt-turn#session-notices) | Same standard ACP conversion and receipt identity | Provider's existing capability fallback |
| Codex app server | [Native `warning` notification](https://developers.openai.com/codex/app-server/#warning-events) with the bound root `threadId` | Same occurrence path | Process-scoped warnings stay with their provider |

For version compatibility, a new helper uses the shared event when the backend
offers the notice capability. A helper that only knows the previous Copilot
opt-in uses its existing event tags. New backends project both versions.

## ASCII UI preview

### UI-01. Provider notices inside an open chat transcript

```text
Transcript (scrolls)
! Skill prompt budget     3 of 4 skills exceeded the budget.
! Model fallback          Claude continued with another model.
  Agent reply             Here are the changes.

Composer (existing position)
```

The same inline rows appear on phones. Long detail text wraps below the label
inside the transcript, with one scroll owner and the composer in its current
layout. The existing skill-budget row is the mobile exemplar. The first
position, row grouping, and contrast are requirements. Example text and
spacing are illustrative. This covers AC-AGENTS-ACP-SESSION-EVENTS-003.1,
003.6, 003.8, 008.1, and 009.1 through the desktop and phone scenarios below.

## Tests

| Behavior | Evidence |
|---|---|
| Admission, ownership, replay, and capability gates | `TestSessionNoticeACPWireOwnership`, `TestSessionNoticeCopilotStructuredAdvisories`, Copilot binding tests, and native Codex `TestSessionNoticeThreadScope` |
| Commit, recovery, migration, and retention | `TestSessionNoticeProjectionKeepsIndependentOccurrences`, Copilot rollback and owner checks, retention checks, and previous-stable upgrades on SQLite and PostgreSQL |
| Session authorization and snapshot updates | `TestSessionNoticeDetailAuthorizesAndInvalidatesETag` and `TestSessionNoticeSubscription`, plus the web reconciliation and handler tests |
| Quiet rendering, stable order, and readability | Existing Copilot skill-budget and managed-plugin desktop and phone specs, and new standard notice desktop and phone specs |

### Browser verification

Run the two work orders' Playwright specs in one managed run. The same build
serves both viewports.

```bash
(cd apps && CI=true E2E_FAIL_ON_FLAKY=1 NODE_OPTIONS=--dns-result-order=ipv4first \
  pnpm --filter @kandev/web run e2e:run --host --project chromium -- \
  --project mobile-chrome --retries=0 \
  tests/chat/copilot-skill-budget-warning.spec.ts \
  tests/chat/mobile-copilot-skill-budget-warning.spec.ts \
  tests/chat/copilot-managed-plugins-warning.spec.ts \
  tests/chat/mobile-copilot-managed-plugins-warning.spec.ts \
  tests/chat/session-notice.spec.ts tests/chat/mobile-session-notice.spec.ts)
```

After the final ACP edit, `make -C apps/backend build-dev
build-e2e-delivery-fixture build-e2e-send-now-fixture` refreshed the backend
artifacts. The managed command with `--no-build` reused the web build and
plugin fixture. All six cases passed with retries disabled.

## Work orders

1. [Project and show Copilot notices through the shared path](task-01-project-copilot-session-notices.md)
2. [Receive structured notices from ACP and Codex](task-02-ingest-native-provider-notices.md)

Run the work orders in order. The first proves the storage and rendering path
with known Copilot conditions. The second enables the broader providers after
the delivery and display path is available.

## Risks

- A duplicate provider echo can become a turn. Require the exact qualified
  pair before consuming an assistant chunk.
- Capability advertisement changes the provider's fallback. Enable it only
  when the complete session notice path is available.
- A stale receipt or hydration response can replace a newer row. Check the
  durable owner at write time and merge revisions in the client.
- The native Codex method permits a missing thread ID. Qualify root ownership
  before using the session notice path.
