---
status: draft
system: agents
requirements:
  - REQ-AGENTS-HOLD-RELEASE-001
---

# Account hold recovery design

This extends [owner release](account-blocked-classification.md#owner-release). The earlier API-only scope remains current until delivery.

## Requirement mapping

REQ-AGENTS-HOLD-RELEASE-001 maps to discovery, release and recovery below.

## Discovery

Use Settings > Agents as the authoritative destination for fixed profiles and dynamic candidates. Extend the existing settings-authorized profile list and detail projection with a read-only optional held state for concrete global profiles. Read current runtime state via the controller and resolver, using the same ScopeAccountBlock key as admission. Distinguish unavailable from clear. Never persist a second flag. Do not expose hold details through general profile catalogs or cross-workspace lookups. Refresh on entry and after release.

ProviderWaitNotice gets kind and provider name from readProviderWait. Those fields cannot identify a concrete execution profile. Link authorized viewers to the held profile list. Never choose a target by provider name, shared credential or logical dynamic ID. Keep the existing recovery-card precedence. Give other viewers localized contact guidance without privileged profile data. TimedWaitBody retains its existing actions.

## Release and recovery

Display the concrete profile label and a confirmation explaining that provider access must be restored first. Use the existing authenticated settings client and interim settings interlock to POST /api/v1/agent-profiles/:id/account-block/release for the selected profile. Server configuration permission remains authoritative. Prevent duplicate requests while pending. Cancel restores focus without a write. Announce released:true as cleared and released:false as already clear. Refresh authoritative state before changing the notice. Do not resume a session or send input.

On denied access remove the action and refresh permissions. For unknown or scoped targets preserve the existing 404. On unavailable runtime, persistence failure or ambiguous network outcome refresh state and offer retry only if still held. Never infer release from missing data. Preserve existing durable save semantics and sanitized diagnostics. No credentials or raw provider errors in the new UI or logs.

Use localized accessible controls with wrapping and stacked actions on phone. The existing API remains the fallback if the UI is rolled back.
