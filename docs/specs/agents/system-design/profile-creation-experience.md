---
status: current
system: agents
requirements:
  - REQ-AGENTS-PROFILE-EXPERIENCE-001
---

# Agent profile creation experience design

## Boundary and mapping

Extends [profile discovery](profile-capability-discovery.md). Criteria 001.1-3 map
to discovery below; 001.4-6 map to composition. No schema migration is required.

## Discovery

`useProfileCapabilityDiscovery` auto-probes saved profiles and eligible new drafts;
both report loading until the result arrives. Drafts use complete canonical launch
settings. Track initialization separately from later edits. Once a new draft leaves
its initial launch key, it cannot become automatically eligible again by reverting
the edit. Clear abandoned loading state while retaining completed matching snapshots;
StrictMode effect replay remains able to settle. Migration forms use this hook
instead of another refresh effect and force a fresh initial probe before carrying
over a model from the active Grok account.
Retain sequence and launch-key guards and static/gateway bypasses.
Do not trigger discovery per keystroke or silently choose the first returned model.

The existing hostutility cache has a five-minute TTL, but `profileProbeScope`
includes saved profile identity. Introduce a narrowly scoped 30-second successful
baseline reuse entry inside the existing backend cache, keyed by authorized effective
launch identity independently of profile ID. Authorize and resolve current secrets
and runtime before every lookup. Keep opaque profile revisions and model-option
resolution profile-scoped: rebind the reused baseline to the requesting context;
never return a source profile revision to a duplicate. Preserve HMAC key construction;
no raw settings or credentials in logs, cache diagnostics, or browser persistence.
Refresh bypasses reuse and evicts the shared baseline before the provider call.
A bounded cache-wide epoch fences publication by pre-refresh operations, including
operations belonging to other profile scopes. An unrelated refresh may conservatively
skip a pending shared-cache write; it does not discard that caller's result or other
completed cache entries. Failures are not cached. A borrowed baseline is returned
with the receiving profile's revision but is not promoted to its five-minute local
cache or used to seed model options. Only an independently observed successful probe
can create those five-minute profile-local entries. Existing cache size limits apply.

Coalescing must use the existing utility operation ownership if available; otherwise
keep requests independent and reuse only completed successes. Do not invent a shared
caller cancellation lifetime. Navigation invalidates frontend commits without allowing
an old response to mutate another profile. Test navigation during a delayed response.
A frontend request may still occur on duplicate for authorization and revision rebinding;
acceptance counts provider executions, not HTTP requests. Avoid a second browser cache.

## Composition

Use existing SettingsSection/SettingsGroup and SettingsRow primitives for the concrete
creation and saved editor routes. Replace stacked `space-y-8` plus standalone separator
with a compact header/form composition. Retain alerts outside the measured normal gap.
Remove redundant creation card headings and empty header padding; preserve batch draft
creation through a secondary action. Keep global save/discard contributors and dirty
borders, duplicate persistence semantics, permission warnings, and delete confirmation.

Use the existing profile capability row: desktop model/mode alongside refresh; phone
model with refresh then mode. The full editor stays a direct settings page because its
long-lived draft and advanced sections do not fit a temporary drawer. Reuse mobile
agent-profile-layout and config-selector examples, existing safe-area handling and scroll
owner. No new fixed toolbar. Long names wrap/truncate without hiding actions. All changed
copy uses i18next across supported locales; failure remains visible without hover.

## Compatibility and recovery

Grok and other supported concrete dynamic providers use the same path. Static providers
and gateway bypasses retain their current behavior. Dynamic routing profiles are excluded.
Unsupported providers retain explicit statuses. Missing runtime/authentication is retryable
through existing controls. Cache misses use the ordinary validated probe. Keep current
save eligibility during failures and pending model-option reconciliation.

## Delivery

[Plan and QA findings](../../../plans/agent-profile-experience/plan.md).
