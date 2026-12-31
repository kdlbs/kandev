# ADR-2026-12-29-permanent-installation-controls: Permanent Installation Controls

**Status:** accepted
**Date:** 2026-12-29
**Area:** backend, frontend, protocol, security

## Context

[ADR-2026-07-24-opt-in-authentication](2026-07-24-opt-in-authentication.md) and
[ADR-2026-08-01-release-toggle-gating-contract](2026-08-01-release-toggle-gating-contract.md)
place runtime controls in one Feature Toggles surface intended for temporary
release experiments. Authentication & users, SSH Connection Manager and
agent-authored Canvases need enforceable installation policy beyond a single
release bake: each is a supported control that must remain easy to find, audit
and disable safely.

## Decision

Authentication & users, SSH Connection Manager and Canvases remain live,
typed runtime flags with explicit environment locks, persisted overrides and
restart-required semantics. They are marked stable feature controls and are
presented once under **Settings > System > Installation controls**
(`/settings/system/installation-controls`), not under Feature Toggles.

- Each page keeps the full server snapshot for dependency checks but saves only
  its visible group. Installation controls own Authentication, SSH and Canvases;
  Feature Toggles retain experimental features, Debug and the Coordinator level.
- Organizations remains experimental and requires Authentication. Enabling
  Organizations requires Authentication to be saved on; disabling Authentication
  requires Organizations to be saved off. Each page links to the prerequisite.
- Saving an effective Authentication change, including reset to profile,
  requires direction-specific confirmation before any write. Enable copy
  explains first-admin ownership and shared host credentials; disable copy
  explains open access and retained account ownership. Cancel or Escape reverts
  only the Authentication draft and writes nothing.
- Failed writes preserve the draft for retry and refresh the saved snapshot.
  Environment locks remain authoritative and lock edits and resets.
- Canvases retains its off switch permanently. SSH disabling blocks remote
  launch and recovery while local conversion remains available. Authentication
  stays opt-in and off in every shipped profile.

This is a permanent operator exception to the temporary release-toggle
lifecycle: StabilityStable controls are supported installation policy, not
withdrawn experiments. Temporary release toggles still graduate and retire
under the release-toggle gating contract. The append-only retired-identity set
continues to prevent reuse of retired keys and environment variables.

## Consequences

- Operators find persistent installation policy separately from experiments.
- Authentication and Organizations cannot be written into an invalid dependency
  pair from either page or through a direct request.
- The retired `features.integratedControl`, `features.providerKeywordContext`,
  `features.claudeBackgroundPromptHandoff` and
  `features.claudeMidTurnSteering` identities remain inert in old overrides and
  cannot be reused.
- Team SSO and Organizations rollout status is unchanged.
