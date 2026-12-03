---
status: draft
system: agents
created: 2026-10-22
requirements:
  - REQ-AGENTS-SANDBOX-002
---

# Sandbox policy system design

## Policy authority

The policy store records immutable revisions and their operator, source, and
digest. Operators publish against an expected revision. A stale revision or
revoked policy fails the transaction. Defaults and selected revisions are
separate bindings.

Resolve explicit task, workflow, agent, and executor selections in that order.
An invalid higher-priority selection fails admission. The selected grants must
fit the executor ceiling. Agent-originated updates cannot broaden access or
replace operator authority.

## Schema and migration

Schema 1 retains its existing grants. Schema 2 separates static grants from
permissions eligible for a later approval. The approval envelope is checked
separately and cannot be inferred from unused ceiling capacity. Operators
review and publish migration as a new revision. Migration preserves the
previous revision and all existing selections.

## Delivery boundary

This layer provides the store, policy evaluation, and management handlers.
Production startup wires those handlers only with managed launch enforcement.
Ordinary wrapping stays available through the existing core path.
