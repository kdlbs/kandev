---
id: "09-several"
specification_version: 1
title: "Several cards on Home"
status: pending
wave: 6
depends_on: ["08-remove"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-HOMECARD-002
acceptance_criteria:
  - AC-PLUGINS-HOMECARD-002.1
  - AC-PLUGINS-HOMECARD-002.2
system_design:
  - ../../specs/plugins/system-design/chat-home-cards.md
---

# Task 09 · Several cards on Home

## Summary

Turn the single card into a list of up to six, with a safe journal upgrade.

## In scope

`cards.json`, real old-file fixtures, per-card operations, list identity, the limit, per-card web loading and the column layout.

## Out of scope

Drag and drop, resizing, sharing.

## Acceptance

Old journals keep content, approvals and Undo. "That card" changes one card. The seventh is refused with the designed message. Chat does not move vertically and an empty Home is unchanged.

## Verification

```bash
flock /tmp/epic-6215-heavy.lock go test -trimpath -tags fts5 ./internal/plugins ./internal/mcp/... -run 'TestPrivateTrial|TestCard|TestAuthorTools' -count=1
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project auth -- auth/chat-plugin-solo.spec.ts
flock /tmp/epic-6215-heavy.lock pnpm --dir apps/web e2e:run --host --project mobile-chrome -- auth/mobile-chat-plugin-solo.spec.ts
```

## Files likely touched

- `apps/backend/internal/plugins/card_store.go`
- `apps/web/lib/plugins/chat-card.ts`
- `apps/web/components/plugins/chat-card-home.tsx`

## Dependencies

08-remove.

## Risks

An upgrade error could lose the one card a person has.

## Parallelism

sequential

## Inputs

[Design](../../specs/plugins/system-design/chat-home-cards.md).

## Results

Pending.
