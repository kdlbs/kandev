---
status: draft
system: agents
requirements:
  - REQ-AGENTS-DYNAMIC-ROUTING-GRADUATION-001
created: 2026-09-25
owners:
  - kandev
---

# Dynamic Routing Graduation System Design

## Purpose and boundaries

The existing [dynamic routing designs](dynamic-agent-routing-01.md) and
[rollout blocker requirements](../requirements/dynamic-agent-routing-rollout-blockers.md)
own candidate, conductor, recovery, and shared-health behavior. This design
changes the profile fallback and preserves operator control.

## Requirement mapping

REQ-AGENTS-DYNAMIC-ROUTING-GRADUATION-001 maps to release ordering (.1), configuration (.2), recovery safety (.3–.5) and fixed-profile recovery (.6–.7).

## Release ordering

[Graduation 04](../../../plans/selected-feature-graduation/task-04-dynamic-routing-default-on.md) owns the flip. First deliver [keyword consolidation](../../../plans/runtime-control-rollout/task-05-keywords.md) while routing is opt-in. Confirm fixed classification stays unchanged. Complete [account hold recovery](account-hold-release.md) before the flip and ship it before or with the default. Resolve the [base audit](../../../plans/dynamic-agent-routing/plan.md#promotion-readiness-audit), including Office 10 and 16 for already-enabled upgrades. Never count absent projects, skipped cases or old checkboxes as passing evidence.

## Configuration

KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING is true in prod, dev and E2E in profiles.yaml by explicit user decision ahead of the graduation gates, which remain open. Retain FeaturesConfig.DynamicAgentRouting, runtime registration, frontend defaults, /api/v1/features projection and all disabled branches. Leave override rows and the live identity intact. Resolve explicit environment over saved settings over profile at restart. Test fresh and upgraded stores, saved false, contrary locked values and unlocked reset across restart. Roll back by setting false and restarting without deleting routing state.

## Recovery safety

Keep explicit profile selection, generation fencing, capability replacement, durable route recovery and pre-result checks. No implicit profile migration, provider switch after effects or duplicate prompt dispatch. Verify task, utility and Office selection and recovery with desktop and phone clients, including disabled access to new dynamic execution. Preserve the desktop editor and direct phone editor.

## Fixed-profile recovery

With no dynamic profiles, prove resource sharing, independent credentials, probe exclusivity and backoff with a controlled clock. Try now, Resume, Start fresh session and history continuation each permit one timed-wait attempt. Only a successful turn clears sibling waits. A persisted account_blocked hold targets one execution profile and has no expiry or bypass. Use the existing settings-authorized POST /api/v1/agent-profiles/:id/account-block/release with the interlock. Verify denied access, durable success, idempotency, persistence failure and no automatic replay. The linked recovery design owns the accessible UI and fallback guidance.
