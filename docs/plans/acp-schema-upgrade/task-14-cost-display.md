---
id: "14-cost-display"
specification_version: 1
title: "Verify conversation cost on desktop and phone"
status: done
wave: 11
depends_on: ["13-model-usage"]
plan: "plan.md"
requirements: ["REQ-COSTS-CONVERSATION-USAGE-008"]
acceptance_criteria: ["AC-COSTS-CONVERSATION-USAGE-008.3", "AC-COSTS-CONVERSATION-USAGE-008.4"]
system_design: ["../../specs/costs/system-design/acp-v2-cost.md"]
---

# Verify conversation cost on desktop and phone

## Summary

Inspect live and rehydrated desktop and phone conversation totals.

## In scope

Exercise a first post-resume delta without replay cost, ambiguous Codex metadata, Claude internal charges and OpenCode reported zero.

Reuse current conversation components. Check accessible source labels, partial coverage, mixed child data, reconnect, late replacement, reload and subscription estimate wording.

## Out of scope

Invoices and new billing surfaces.

## Acceptance

- Keep the resumed delta visible, show unknown Codex prices as unavailable and present reported zero without speculative additions.
- Source labels distinguish measured zero, provider USD, estimates and unavailable cost. The total changes once after reconciliation.

## ASCII UI preview

Use existing conversation placement on both widths.

```text
Reported     $0.15
Estimated    $0.08
Unavailable      —
```

## Scenarios

```json
{"version": 1, "inputs": ["apps/web/components/task/chat/conversation-usage-display.tsx", "apps/web/components/task/chat/conversation-usage-display.test.tsx", "apps/web/components/task/mobile/session-mobile-top-bar.test.tsx", "apps/web/hooks/domains/session/use-conversation-usage.test.ts", "apps/web/lib/utils/conversation-usage.test.ts", "docs/plans/acp-schema-upgrade/audit.md"], "scenarios": [{"id": "cost-display", "ac": ["AC-COSTS-CONVERSATION-USAGE-008.3", "AC-COSTS-CONVERSATION-USAGE-008.4"], "owner": "14-cost-display", "setup": "Seed reported zero, Claude USD, priced and unknown Codex models, and missing usage. Reload without a replay cost after a recorded turn.", "action": "Inspect live and rehydrated desktop and phone conversation totals.", "expected": "Source labels distinguish measured zero, provider USD, estimates and unavailable cost. The total changes once after reconciliation. Keep the resumed delta visible, show unknown Codex prices as unavailable and present reported zero without speculative additions.", "check": "(cd apps/web && pnpm exec vitest run components/task/chat/conversation-usage-display.test.tsx components/task/mobile/session-mobile-top-bar.test.tsx hooks/domains/session/use-conversation-usage.test.ts lib/utils/conversation-usage.test.ts)", "surfaces": ["desktop", "phone"]}]}
```

## Verification

Run from the Kandev root. Confirm the named regression runs before recording the result.

```bash
(cd apps/web && pnpm exec vitest run components/task/chat/conversation-usage-display.test.tsx components/task/mobile/session-mobile-top-bar.test.tsx hooks/domains/session/use-conversation-usage.test.ts lib/utils/conversation-usage.test.ts)
```

## Files likely touched

- `apps/web/components/task/chat/conversation-usage-display.tsx`
- `apps/web/components/task/chat/conversation-usage-display.test.tsx`
- `apps/web/components/task/mobile/session-mobile-top-bar.test.tsx`
- `apps/web/hooks/domains/session/use-conversation-usage.test.ts`
- `apps/web/lib/utils/conversation-usage.test.ts`

## Dependencies

Kandev PR, group F. Requires 13-model-usage.

## Risks

Avoid rendering missing spend as zero or pricing the context ring.

## Inputs

See [delivery and rollback](plan.md#delivery-and-rollback) and the [audit](audit.md). Record the exact external SDK revision with verification evidence.

## Results

No new display code was needed. The existing conversation cost view reads the ledger sources this delivery writes. A live desktop and phone check is still open in [order 10](task-10-qualification.md).
