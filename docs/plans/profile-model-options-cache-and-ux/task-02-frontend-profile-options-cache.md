---
id: "02-frontend-profile-options-cache"
title: "Cache profile model options and stop re-probing on option edits"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-DISCOVERY-004
acceptance_criteria:
  - AC-AGENTS-PROFILE-DISCOVERY-004.1
  - AC-AGENTS-PROFILE-DISCOVERY-004.2
  - AC-AGENTS-PROFILE-DISCOVERY-004.3
system_design:
  - ../../specs/agents/system-design/profile-capability-discovery.md
---

# Task 02: Cache profile model options and stop re-probing on option edits

## Summary

Stop `useProfileModelOptions` from re-probing when the user selects or reconciles provider `config_options` values, add a component-local cache keyed by `(launchKey, context_revision, selectedModel, profile.mode)`, and remove `refresh: true` from `useCandidateModelOptions` so candidate previews reuse the active profile cache without invalidating `context_revision`.

## In scope

- Update `apps/web/hooks/domains/settings/use-profile-model-options.ts`:
  - Remove `profile.config_options` from `buildOptionsRequestKey` and `optionRequest`.
  - Add a component-local `Map<string, ModelOptionsState>` ref cache scoped to `(profileIdentity, launchKey, context_revision)` that serves cached `"ok"` resolutions immediately with zero loading state and is cleared on profile/launch/revision change or bypassed by explicit `refreshModelConfig()`.
- Update `apps/web/hooks/domains/settings/use-candidate-model-options.ts`:
  - Omit `refresh: true` when calling `resolveAgentModelConfig` for non-session candidate previews.
- Add and extend unit tests in `use-profile-model-capabilities.test.tsx`, `profile-model-options.test.tsx`, and `profile-composed-config.test.tsx` (and a focused `use-candidate-model-options.test.ts` if not already present).

## Out of scope

- Backend `hostutility` cache seeding (owned by Task 01).
- Selector trigger styling, loading indicator placement, and i18n copy (owned by Task 03).
- Module-global caching of profile launch settings (explicitly forbidden by the profile discovery design).

## Acceptance

- Changing a `config_options` value (or reconciling unsupported saved options after switching models) triggers zero additional `resolveAgentModelConfig` calls and keeps the resolved options visible without flashing a loading state.
- Switching from model A to model B and back to model A within the same `(launchKey, context_revision, mode)` reuses the component-local cached snapshot with zero additional network requests and no loading state; changing launch settings, switching profiles, or clicking Retry/Refresh invalidates or bypasses the cache.
- `useCandidateModelOptions` calls `resolveAgentModelConfig` without `refresh: true`, preserving the active profile's `context_revision` and avoiding a `contextRevisionMismatch` failure after applying a composed model.

## Verification

```bash
# In a fresh worktree without node_modules, run `(cd apps && pnpm install --frozen-lockfile)` first.
(cd apps/web && pnpm vitest run hooks/domains/settings/use-profile-model-capabilities.test.tsx hooks/domains/settings/use-profile-model-options-cache.test.tsx hooks/domains/settings/use-candidate-model-options.test.ts components/settings/profile-model-options.test.tsx components/settings/profile-composed-config.test.tsx components/settings/profile-form-fields.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run lint)
```

## Files likely touched

- `apps/web/hooks/domains/settings/use-profile-model-options.ts`
- `apps/web/hooks/domains/settings/use-candidate-model-options.ts`
- `apps/web/hooks/domains/settings/use-profile-model-capabilities.test.tsx`
- `apps/web/components/settings/profile-model-options.test.tsx`
- `apps/web/components/settings/profile-composed-config.test.tsx`

## Dependencies

None.

## Risks

- Ensure `useProfileModelOptions` still reconciles invalid saved `config_options` once after a user switches models (`shouldReconcileOptions`), without triggering a follow-up probe when `onChange({ config_options })` commits.
- Keep the frontend cache component-local (via `useRef`), never module-global, so literal profile launch settings never leak across profiles or into global cache keys.

## Parallelism

`parallel-safe`

## Inputs

- `docs/specs/agents/requirements/profile-capability-discovery.md` (`REQ-AGENTS-PROFILE-DISCOVERY-004`, `AC-AGENTS-PROFILE-DISCOVERY-004.1`–`004.3`).
- `docs/specs/agents/system-design/profile-capability-discovery.md` ("Cache identity and refresh", "Baseline resolution seeding and cache reuse").
- `apps/web/hooks/domains/settings/use-profile-model-options.ts`, `use-candidate-model-options.ts`, and `apps/web/components/settings/use-session-config-model-options.ts`.

## Results

Implemented on 2026-12-10.

- `useProfileModelOptions` now keys resolution by launch context, discovery revision, model, and mode. Config-option values no longer participate in the request key or resolve payload.
- Added a component-local option cache scoped to profile identity, launch context, and revision. Revisited models resolve synchronously from cache; explicit refresh deletes the entry and re-requests.
- `useCandidateModelOptions` no longer sends `refresh: true`, so composed previews reuse the profile cache without advancing context generations.
- Added focused coverage in `use-profile-model-options-cache.test.tsx`, `use-candidate-model-options.test.ts`, `profile-model-options.test.tsx`, and `profile-composed-config.test.tsx`.
- Focused Vitest suites, typecheck, and lint passed.
