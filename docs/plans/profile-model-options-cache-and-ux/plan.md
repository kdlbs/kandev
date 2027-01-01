---
created: 2026-12-10
status: implemented
requirements:
  - REQ-AGENTS-PROFILE-DISCOVERY-004
system_design:
  - ../../specs/agents/system-design/profile-capability-discovery.md
legacy_specs: []
---

# Implementation Plan: Profile Model Options Caching and Inline Loading UX

## Overview

This package eliminates redundant model-option probes when configuring agent profiles and replaces the layout-shifting `"Loading model options…"` paragraph below the model selector with an inline loading indicator and accented border directly on the selector trigger.

Delivery proceeds in two waves:

1. **Wave 1 (parallel-safe):**
   - [Task 01](task-01-backend-baseline-resolution-seed.md) seeds `hostutility.Manager`'s profile resolution cache from successful baseline `ProbeProfileCapabilities` snapshots so opening a profile on its default model avoids a second provider probe.
   - [Task 02](task-02-frontend-profile-options-cache.md) removes `profile.config_options` from `useProfileModelOptions`'s resolution key/request, adds a component-local cache scoped to `(launchKey, context_revision, selectedModel, profile.mode)`, and removes `refresh: true` from `useCandidateModelOptions` so option edits, reconciliation, model toggling, and composed previews stop re-probing.
2. **Wave 2 (depends on Task 02):**
   - [Task 03](task-03-inline-selector-loading-ux.md) moves the loading status indicator and primary-accent border onto `ModelConfigSelectorTrigger`, scopes `ModelConfigResolutionStatus` below the field to errors/retry only, localizes the short inline label across all locales, and adds desktop and mobile Playwright verification.

## Scope

### In scope

- Seeding `profileCache` resolution entries from successful baseline `ProbeProfileCapabilities` results for the default model and mode (`AC-AGENTS-PROFILE-DISCOVERY-004.3`).
- Keying profile model-option resolution by `(launchKey, context_revision, selectedModel, profile.mode)` without `profile.config_options` so choosing an option value or reconciling invalid saved values never starts a new probe or clears resolved options (`AC-AGENTS-PROFILE-DISCOVERY-004.1`).
- Adding a component-local cache in `useProfileModelOptions` cleared on profile/launch/revision change and bypassed on explicit retry (`AC-AGENTS-PROFILE-DISCOVERY-004.2`).
- Removing `refresh: true` from `useCandidateModelOptions` so composed candidate preview reuses `profileCache` without bumping `profileContextGenerations` (`AC-AGENTS-PROFILE-DISCOVERY-004.3`).
- Rendering the loading indicator (`Spinner`, localized short label, `aria-busy`, `data-loading`, primary-accent border) directly on `ModelConfigSelectorTrigger` and removing the separate loading paragraph from `ModelConfigResolutionStatus` across desktop and phone (`AC-AGENTS-PROFILE-DISCOVERY-004.4`, `AC-AGENTS-PROFILE-DISCOVERY-004.5`).

### Out of scope

- Persisting capability or model-option probe snapshots in SQLite.
- Changing live-session `ModelSelector` authority or ACP wire protocols.
- Changing `RefreshCapabilitiesButton` sizing or capability-stale workflow rules.
- Changing `DynamicModelsResponse` DTO shape.

## Technical approach

### Backend cache seeding (`apps/backend/internal/agent/hostutility/`)

In `apps/backend/internal/agent/hostutility/profile_probe.go`, `setProfileCapabilityIfCurrent` already acquires `modelGenerationMu` and `profileFlightMu` and verifies runtime generation, context generation, and active flight currency before writing `m.profileCache.setCapability`. Extend that same atomic write so when `result.Capabilities.Status == StatusOK && result.Capabilities.CurrentModelID != ""`, it also writes `m.profileCache.setResolution` for:

- `ModelConfigResolutionRequest{Model: caps.CurrentModelID}` (empty mode and options), and
- when `caps.CurrentModeID != ""`, `ModelConfigResolutionRequest{Model: caps.CurrentModelID, Mode: caps.CurrentModeID}`.

This reuses `profileModelConfigKey` and `profileCache` directly with zero new caches, zero DTO changes, and identical generation/expiry semantics.

### Frontend profile option cache and request deduplication (`apps/web/hooks/domains/settings/`)

- In `apps/web/hooks/domains/settings/use-profile-model-options.ts`:
  - Remove `profile.config_options` from `buildOptionsRequestKey` and `optionRequest` so the key is `JSON.stringify([launchKey, activeCapability.response.context_revision ?? "", selectedModel, profile.mode])`.
  - Add a component-local `useRef<Map<string, ModelOptionsState>>` cache keyed by `requestKey` (keeping literal launch settings out of module-global caches). Clear the map when `profileIdentity`, `launchKey`, or `activeCapability.response.context_revision` changes.
  - On `requestKey` change, serve a matching cached `"ok"` entry synchronously in state without entering `"probing"` or issuing a network call. Only explicit `refreshModelConfig()` deletes the key and re-fetches.
- In `apps/web/hooks/domains/settings/use-candidate-model-options.ts`:
  - Omit `refresh: true` from the `resolveAgentModelConfig` payload so composed candidate preview shares the backend 5-minute `profileCache` entry and does not advance `profileContextGenerations[baseRevision]`.

### Inline selector trigger loading UX (`apps/web/components/` & `apps/web/src/locales/`)

- In `apps/web/components/model-config-selector.tsx`:
  - Pass `isLoading={configOptionsLoading}` to `ModelConfigSelectorTrigger`.
  - When `isLoading` is true, set `aria-busy={true}` and `data-loading="true"` on the trigger button, and apply `border-primary/50 bg-muted/25 transition-colors duration-150`.
  - For `variant="field"`, render a trailing `<span data-testid="model-config-resolution-loading" role="status" className="ml-auto inline-flex shrink-0 items-center gap-1.5 text-xs text-muted-foreground">` with `<Spinner aria-hidden="true" className="size-3.5 shrink-0 text-primary" />`, `<span className="hidden sm:inline">{t("agents:loadingModelOptionsShort")}</span>`, and `<span className="sr-only sm:hidden">{t("agents:resolvingModelOptions")}</span>` alongside `<IconChevronDown />`.
  - For `variant="compact"`, render `<Spinner aria-hidden="true" className="h-3.5 w-3.5 shrink-0 text-primary" />` (wrapped with `data-testid="model-config-resolution-loading"` and `role="status"` + `sr-only` label) in place of `<IconChevronDown />` to avoid toolbar width shift.
- In `apps/web/components/settings/model-config-resolution-status.tsx`:
  - Return `null` when `isLoading || status === "probing"` so no loading paragraph renders below the selector; keep the error/auth/policy recovery banner and Retry button unchanged.
- Add `agents:loadingModelOptionsShort` (`"Loading options…"`) across all supported locale bundles (`en`, `ja`, `ko`, `pt-pt`, `zh-cn`, `zh-hk`, `zh-tw`, `pseudo`).

This is the simplest sufficient design: it reuses `ModelConfigSelectorTrigger`, `Spinner`, `profileCache`, and the existing `model-config-resolution-loading` test anchor without introducing new primitives, overlays, or persistence.

## ASCII UI preview

### UI-01: Settings model selector inline loading state

- **Entry point:** Agent profile settings (`ProfileCapabilitiesSection`), workflow session override card (`SessionConfigRuleCard`), and onboarding agent setup (`AgentSetupFields`).
- **Nearest mobile exemplar:** `mobile-agent-profile-config-selector.spec.ts` (`ModelConfigSelector` + `ModelConfigSheet`).
- **Scroll owner & overlay behavior:** The existing page owns vertical scrolling; the trigger stays inline at its existing height (`28px` desktop fine pointer, `>= 44px` phone/coarse pointer). Opening the selector retains desktop `Popover` and phone `ModelConfigSheet` (`Drawer`) with its internal `model-config-options-loading` row.

```text
Current behavior (desktop — layout shifts when loading line mounts/unmounts):
Start model                                                 Start mode
+--------------------------------------------------+ +---+ +------------------+
| GPT-6.1 Terra                                  v | | R | | Agent          v |
+--------------------------------------------------+ +---+ +------------------+
Loading model options...                           <-- un-iconed muted line pushes content down
Default agent mode for conversational interactions
[ Available commands (54) ]

Proposed desktop — idle (28px control height):
Start model                                                 Start mode
+--------------------------------------------------+ +---+ +------------------+
| GPT-6.1 Terra / Medium                         v | | R | | Agent          v |
+--------------------------------------------------+ +---+ +------------------+
Default agent mode for conversational interactions
[ Available commands (54) ]

Proposed desktop — loading options (28px control height, border-primary/50 + bg-muted/25, zero shift):
Start model                                                 Start mode
+==================================================+ +---+ +------------------+
| GPT-6.1 Terra          (*) Loading options...  v | | R | | Agent          v |
+==================================================+ +---+ +------------------+
Default agent mode for conversational interactions
[ Available commands (54) ]

Proposed desktop — resolution error (error/Retry stays below selector):
Start model                                                 Start mode
+--------------------------------------------------+ +---+ +------------------+
| GPT-6.1 Terra                                  v | | R | | Agent          v |
+--------------------------------------------------+ +---+ +------------------+
Could not load model options for this model.  [ Retry ]
Default agent mode for conversational interactions

Proposed phone (< 640px, 44px touch target — short text hidden, spinner + sr-only kept):
Start model
+============================================+  +-----+
| GPT-6.1 Terra                       (*)  v |  |  R  |
+============================================+  +-----+
Start mode
+-----------------------------------------------------+
| Agent                                             v |
+-----------------------------------------------------+
Default agent mode for conversational interactions
```

- **Structural requirements:**
  - Loading indicator (`(*)`) and primary-accent border (`====`) live directly on the `Start model` trigger button with `aria-busy="true"` and `data-loading="true"` (`AC-AGENTS-PROFILE-DISCOVERY-004.4`).
  - No separate `"Loading model options…"` paragraph renders below the selector while loading; vertical positions of subsequent elements (`activeMode.description`, `CommandsButton`) do not shift (`AC-AGENTS-PROFILE-DISCOVERY-004.4`).
  - Phone (`< 640px`) hides the visible `"Loading options…"` text to keep the model label legible while retaining the visible spinner, `sr-only` status text, `>= 44px` button height, and zero horizontal document overflow (`AC-AGENTS-PROFILE-DISCOVERY-004.5`).
  - Error + Retry stays below the selector in `ModelConfigResolutionStatus` (`AC-AGENTS-PROFILE-DISCOVERY-004.4`).
- **Illustrative details:** Exact model/mode labels (`GPT-6.1 Terra`, `Medium`, `Agent`) and exact pixel spacing are illustrative; actual copy uses localized i18n tokens and `@kandev/ui` spacing/color tokens (`border-primary/50`, `bg-muted/25`, `text-primary`).
- **Targeted rendered checks:** Desktop and `mobile-chrome` Playwright assertions on trigger height (`28px` desktop / `>= 44px` phone), `aria-busy`, `data-loading`, visible `model-config-resolution-loading` inside the trigger, zero vertical shift of adjacent mode description, and zero horizontal document overflow.

## Tests

| Acceptance criterion | Unit / integration test file | Coverage |
|---|---|---|
| `AC-AGENTS-PROFILE-DISCOVERY-004.1` | `apps/web/hooks/domains/settings/use-profile-model-capabilities.test.tsx`, `apps/web/components/settings/profile-model-options.test.tsx` | Changing `config_options` or reconciling invalid saved options triggers zero additional `resolveAgentModelConfig` calls and preserves resolved options. |
| `AC-AGENTS-PROFILE-DISCOVERY-004.2` | `apps/web/hooks/domains/settings/use-profile-model-capabilities.test.tsx` | Switching `model-a` → `model-b` → `model-a` hits component-local cache with zero extra calls and no loading state; refresh/launch change invalidates cache. |
| `AC-AGENTS-PROFILE-DISCOVERY-004.3` | `apps/backend/internal/agent/hostutility/profile_probe_test.go`, `apps/web/components/settings/profile-composed-config.test.tsx` | Baseline `ProbeProfileCapabilities` seeds `ResolveModelConfig` cache for default model/mode (single subprocess probe); `useCandidateModelOptions` omits `refresh: true` and does not invalidate `context_revision`. |
| `AC-AGENTS-PROFILE-DISCOVERY-004.4` | `apps/web/components/model-config-selector.test.tsx`, `apps/web/components/settings/model-config-resolution-status.test.tsx` | Trigger renders `aria-busy`, `data-loading`, primary border class, and `model-config-resolution-loading`; `ModelConfigResolutionStatus` returns `null` during loading and renders errors/Retry. |
| `AC-AGENTS-PROFILE-DISCOVERY-004.5` | `apps/web/components/model-config-selector.test.tsx` | Field trigger preserves model label, responsive `hidden sm:inline` + `sr-only` status, and reduced-motion spinner behavior; compact trigger swaps chevron without extra text. |

## E2E tests

| Acceptance criteria | Playwright file & project | Verified user outcome |
|---|---|---|
| `AC-AGENTS-PROFILE-DISCOVERY-004.1`, `004.2`, `004.4`, `004.5` | `apps/web/e2e/tests/settings/agent-profile-acp.spec.ts` (desktop), `apps/web/e2e/tests/settings/mobile-agent-profile-config-selector.spec.ts` (`mobile-chrome`) | Selecting a resolved config option triggers zero additional `/resolve` requests; returning to a previously selected model reuses cached options without loading; while an uncached model resolves, the trigger shows inline loading with `aria-busy="true"` and stable layout (`28px` desktop / `>= 44px` phone, zero horizontal overflow). |
| `AC-AGENTS-PROFILE-DISCOVERY-004.4` | `apps/web/e2e/tests/settings/onboarding-agent-setup.spec.ts` (desktop) | Onboarding model selector exposes `model-config-resolution-loading` inline on the trigger while preserving the Next-button save interlock. |

## Work orders

- [x] [Task 01: Seed profile resolution cache from baseline capability probe](task-01-backend-baseline-resolution-seed.md)
- [x] [Task 02: Cache profile model options and stop re-probing on option edits](task-02-frontend-profile-options-cache.md)
- [x] [Task 03: Move model-option loading indicator onto selector trigger](task-03-inline-selector-loading-ux.md)

## Verification results

Implemented on 2026-12-10.

- Backend: `go test -race -count=1 -trimpath ./internal/agent/hostutility/...` passed; changed-file Go lint reported zero issues; `make build-backend` passed.
- Web units: focused Vitest suites for profile model options, profile capabilities, candidate options, selector loading, resolution status, composed profiles, profile form fields, and workflow session config passed.
- Web checks: typecheck, lint, i18n key check, and locale parity passed; `make build-web` passed.
- Playwright: full desktop `agent-profile-acp.spec.ts` and mobile-chrome `mobile-agent-profile-config-selector.spec.ts` files passed, plus the targeted onboarding model-option scenario. Assertions cover inline loading, `aria-busy`, `data-loading`, control heights, zero layout shift, zero additional `/resolve` requests for resolved option edits and cached model returns, and phone-hidden secondary loading text.

## Risks

- **Provider option-to-option dependency:** If a future ACP provider ever changes available select options based on another select option's value (not just model or mode), excluding `config_options` from `useProfileModelOptions` would not auto-reprobe until Refresh. Current providers (OpenCode, Codex, Cursor, Copilot, Devin, Pi) only vary config options by model/mode, and the backend endpoint retains its optional `config_options` field if a provider-declared dependency signal is introduced later.
- **Dirty-state visual overlap:** `[data-settings-dirty="true"]` sits on the parent field container and card in `globals.css` with `!important` (`--success`), whereas the loading border applies to the inner trigger button (`border-primary/50`). Visual verification must confirm both look coherent together when a profile has unsaved changes.
- **Existing E2E selectors:** Eleven E2E specs query `data-testid="model-config-resolution-loading"` (`toBeVisible` / `toBeHidden`). Placing that `data-testid` on the trigger's inline status element preserves compatibility across profile, workflow, and onboarding tests while shifting visual ownership onto the trigger.
