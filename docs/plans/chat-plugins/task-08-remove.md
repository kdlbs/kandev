---
id: "08-remove"
specification_version: 1
title: "Upgrade the journal and remove a card"
status: pending
wave: 5
depends_on: ["06-solo"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-HOMECARD-001
acceptance_criteria:
  - AC-PLUGINS-HOMECARD-001.1
system_design:
  - ../../specs/plugins/system-design/chat-home-cards.md
---

# Task 08 · Upgrade the journal and remove a card

## Summary

Add Remove from chat and from a card menu, with one Undo. Start only after the approval and tasks-card branch is on the shared branch.

## In scope

First the `cards.json` upgrade with real old-file and crash tests, holding one card. Then journal Remove, the `remove_home_card_kandev` tool, the browser route, the header menu and the removed row, every locale.

## Out of scope

Several cards.

## Acceptance

Old journals keep content, approvals and Undo, including after a crash at each save step. Remove works for a live, failed, waiting and awaiting-approval card. Undo returns it once. A stale confirm after Remove is refused.

## Verification

```bash
flock /tmp/epic-6215-heavy.lock go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/... -run 'TestPrivateTrial|TestCard|TestAuthorTools' -count=1
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project auth -- auth/chat-plugin-solo.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project mobile-chrome -- auth/mobile-chat-plugin-solo.spec.ts
```

## Files likely touched

- `apps/backend/internal/plugins/card.go`
- `apps/web/components/plugins/chat-card-panel.tsx`

## Dependencies

06-solo and the merged approval work.

## Risks

A browser holding a claim must not resurrect a removed card.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-cards.md).

## Results

Pending.
