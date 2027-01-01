---
id: "01-backend-baseline-resolution-seed"
title: "Seed profile resolution cache from baseline capability probe"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-DISCOVERY-004
acceptance_criteria:
  - AC-AGENTS-PROFILE-DISCOVERY-004.3
system_design:
  - ../../specs/agents/system-design/profile-capability-discovery.md
---

# Task 01: Seed profile resolution cache from baseline capability probe

## Summary

Seed `hostutility.Manager`'s in-memory `profileCache` with the default model's resolved `ConfigOptions` when a baseline `ProbeProfileCapabilities` probe succeeds. This eliminates the redundant second ACP subprocess probe when an agent profile page opens on the provider's default model and mode.

## In scope

- Extend `setProfileCapabilityIfCurrent` in `apps/backend/internal/agent/hostutility/profile_probe.go` to seed `profileCache.setResolution` under the existing `modelGenerationMu` and `profileFlightMu` currency checks when `result.Capabilities.Status == StatusOK` and `result.Capabilities.CurrentModelID != ""`.
- Seed resolution keys for `(revision, CurrentModelID, mode="")` and, when `CurrentModeID != ""`, `(revision, CurrentModelID, mode=CurrentModeID)` with empty `ConfigOptions`.
- Add focused Go unit tests in `apps/backend/internal/agent/hostutility/profile_probe_test.go` covering seeded cache hit (only one probe executed), non-default model cache miss, failure/unsupported non-seeding, and invalidation on explicit `Refresh` or runtime activation.

## Out of scope

- Changing `DynamicModelsResponse` or `AgentModelConfigResponse` DTO schemas.
- Persisting probe snapshots to disk or SQLite.
- Frontend hooks or UI components (owned by Tasks 02 and 03).

## Acceptance

- Calling `ProbeProfileCapabilities` followed by `ResolveModelConfig` for the returned `CurrentModelID` (with empty mode or `CurrentModeID`, same profile context, `Refresh: false`) returns the seeded `ConfigOptions` and `ContextRevision` while invoking the underlying ACP `Probe` exactly once.
- Calling `ResolveModelConfig` for a different model or after an explicit `Refresh: true` / `invalidateProfileCapabilities` still runs a fresh probe and does not return stale seeded options.
- Failed or superseded baseline probes do not seed resolution entries in `profileCache`.

## Verification

```bash
(cd apps/backend && go test -race -count=1 -trimpath ./internal/agent/hostutility/...)
bash scripts/lint-go-changed apps/backend/internal/agent/hostutility/profile_probe.go apps/backend/internal/agent/hostutility/profile_probe_test.go
```

## Files likely touched

- `apps/backend/internal/agent/hostutility/profile_probe.go`
- `apps/backend/internal/agent/hostutility/profile_probe_test.go`

## Dependencies

None.

## Risks

- Seeding must happen inside `setProfileCapabilityIfCurrent` under the exact same runtime-generation, context-generation, and active-flight check as `setCapability`; otherwise a superseded probe could poison `profileCache`.

## Parallelism

`parallel-safe`

## Inputs

- `docs/specs/agents/requirements/profile-capability-discovery.md` (`REQ-AGENTS-PROFILE-DISCOVERY-004`, `AC-AGENTS-PROFILE-DISCOVERY-004.3`).
- `docs/specs/agents/system-design/profile-capability-discovery.md` ("Cache identity and refresh", "Baseline resolution seeding and cache reuse").
- `apps/backend/internal/agent/hostutility/profile_probe.go`, `profile_capability_cache.go`, and `profile_probe_test.go`.

## Results

Implemented on 2026-12-10.

- `setProfileCapabilityIfCurrent` now seeds `profileCache.setResolution` for the successful baseline model under the existing runtime-generation, context-generation, and active-flight checks. It seeds the empty-mode key and the `CurrentModeID` key with the baseline model's config options.
- Added `profile_resolution_seed_test.go` covering seeded hits for both mode keys with one provider probe, non-default model misses, explicit refresh bypass, runtime invalidation, and failed baselines not seeding.
- `go test -race -count=1 -trimpath ./internal/agent/hostutility/...` passed; changed-file Go lint reported zero issues.
