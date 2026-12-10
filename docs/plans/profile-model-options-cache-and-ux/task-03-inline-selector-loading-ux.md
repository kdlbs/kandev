---
id: "03-inline-selector-loading-ux"
title: "Move model-option loading indicator onto selector trigger"
status: done
wave: 2
depends_on:
  - "02-frontend-profile-options-cache"
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-DISCOVERY-004
acceptance_criteria:
  - AC-AGENTS-PROFILE-DISCOVERY-004.4
  - AC-AGENTS-PROFILE-DISCOVERY-004.5
system_design:
  - ../../specs/agents/system-design/profile-capability-discovery.md
---

# Task 03: Move model-option loading indicator onto selector trigger

## Summary

Move the model-option loading state directly onto `ModelConfigSelectorTrigger` with an inline spinner, localized short status label, `aria-busy`/`data-loading` attributes, and a restrained primary-accent border, while scoping `ModelConfigResolutionStatus` below the field to error/recovery states only. Verify desktop and mobile parity, control sizing, and zero layout shift with unit and Playwright E2E tests.

## In scope

- Update `apps/web/components/model-config-selector.tsx` (`ModelConfigSelectorTrigger`):
  - Accept `isLoading` (wired from `configOptionsLoading`).
  - Set `aria-busy={isLoading || undefined}` and `data-loading={isLoading ? "true" : undefined}` on the trigger button, applying `border-primary/50 bg-muted/25 transition-colors duration-150` while loading.
  - On `variant="field"`, render trailing `<span data-testid="model-config-resolution-loading" role="status">` with `<Spinner aria-hidden="true" className="size-3.5 shrink-0 text-primary" />`, `<span className="hidden sm:inline">{t("agents:loadingModelOptionsShort")}</span>`, and `<span className="sr-only sm:hidden">{t("agents:resolvingModelOptions")}</span>` alongside `<IconChevronDown />`.
  - On `variant="compact"`, render `<Spinner>` inside `data-testid="model-config-resolution-loading"` (`role="status"` + `sr-only`) in place of `<IconChevronDown />`.
- Update `apps/web/components/settings/model-config-resolution-status.tsx` to return `null` while `isLoading || status === "probing"`, keeping error/auth/policy messages and Retry unchanged.
- Add localized `loadingModelOptionsShort` to `apps/web/src/locales/*/agents.json` across all supported locales (`en`, `ja`, `ko`, `pt-pt`, `zh-cn`, `zh-hk`, `zh-tw`, `pseudo`).
- Update unit tests (`model-config-selector.test.tsx`, `model-config-resolution-status.test.tsx`, `workflow-session-config-editor.test.tsx`) and extend desktop + `mobile-chrome` Playwright E2E tests (`agent-profile-acp.spec.ts`, `mobile-agent-profile-config-selector.spec.ts`, `onboarding-agent-setup.spec.ts`).

## Out of scope

- Changing open-popover / mobile-sheet internal loading rows (`model-config-options-loading` and selected-row spinner).
- Changing backend probe or cache logic (owned by Task 01).
- Changing `RefreshCapabilitiesButton` layout or height.

## Acceptance

- While `configOptionsLoading` is true on settings surfaces, `model-config-trigger` displays `aria-busy="true"`, `data-loading="true"`, `border-primary/50`, and an inline `model-config-resolution-loading` status element with a spinner, while `ModelConfigResolutionStatus` renders nothing below the field (zero vertical layout shift for sibling descriptions/buttons) and still renders actionable errors + Retry on failure.
- Rendered desktop fine-pointer trigger height measures 28px (within 1px), rendered phone/coarse-pointer trigger height measures at least 44px, narrow viewports (`< 640px`) hide the secondary `"Loading options…"` text to keep the model label legible with zero horizontal document overflow, and `motion-reduce` preserves accessible text/status meaning.
- Desktop and `mobile-chrome` Playwright specs verify both the inline loading state during uncached resolution and that selecting a resolved option value or returning to a cached model triggers zero extra `/resolve` requests.

## ASCII UI preview

Relevant excerpt from [UI-01 in plan.md](plan.md#ui-01-settings-model-selector-inline-loading-state) (`AC-AGENTS-PROFILE-DISCOVERY-004.4`, `AC-AGENTS-PROFILE-DISCOVERY-004.5`):

```text
Desktop — loading options (28px height, border-primary/50 + bg-muted/25, zero vertical shift):
Start model                                                 Start mode
+==================================================+ +---+ +------------------+
| GPT-6.1 Terra          (*) Loading options...  v | | R | | Agent          v |
+==================================================+ +---+ +------------------+
Default agent mode for conversational interactions

Phone (< 640px, >= 44px touch target — short text hidden, spinner + sr-only kept):
Start model
+============================================+  +-----+
| GPT-6.1 Terra                       (*)  v |  |  R  |
+============================================+  +-----+
```

## Verification

```bash
# In a fresh worktree without node_modules, run `(cd apps && pnpm install --frozen-lockfile)` first.
(cd apps/web && pnpm vitest run components/model-config-selector.test.tsx components/model-config-selector-loading.test.tsx components/settings/model-config-resolution-status.test.tsx components/settings/workflow-session-config-editor.test.tsx components/settings/profile-model-options.test.tsx)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity && pnpm run typecheck && pnpm run lint)
make build-web && make build-backend
make build-e2e-delivery-fixture build-e2e-send-now-fixture build-e2e-plugin-package
(cd apps/web && pnpm e2e:raw --project=chromium e2e/tests/settings/agent-profile-acp.spec.ts e2e/tests/settings/onboarding-agent-setup.spec.ts)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome e2e/tests/settings/mobile-agent-profile-config-selector.spec.ts)
```

## Files likely touched

- `apps/web/components/model-config-selector.tsx`
- `apps/web/components/settings/model-config-resolution-status.tsx`
- `apps/web/src/locales/en/agents.json` (and `ja`, `ko`, `pt-pt`, `zh-cn`, `zh-hk`, `zh-tw`, `pseudo`)
- `apps/web/components/model-config-selector.test.tsx`
- `apps/web/components/settings/model-config-resolution-status.test.tsx`
- `apps/web/components/settings/workflow-session-config-editor.test.tsx`
- `apps/web/e2e/tests/settings/agent-profile-acp.spec.ts`
- `apps/web/e2e/tests/settings/mobile-agent-profile-config-selector.spec.ts`
- `apps/web/e2e/tests/settings/onboarding-agent-setup.spec.ts`

## Dependencies

- [Task 02: Cache profile model options and stop re-probing on option edits](task-02-frontend-profile-options-cache.md)

## Risks

- On `variant="field"`, confirm `textContent` assertions in existing tests (such as `expect(selector).toHaveText("Mock Smart / Max")`) only run after loading settles; while loading, the trigger includes the inline loading text on desktop (`sm:`+).
- Verify `data-settings-dirty` styling on the parent container does not override the inner trigger's `border-primary/50` while loading.

## Parallelism

`sequential`

## Inputs

- `docs/specs/agents/requirements/profile-capability-discovery.md` (`REQ-AGENTS-PROFILE-DISCOVERY-004`, `AC-AGENTS-PROFILE-DISCOVERY-004.4`, `AC-AGENTS-PROFILE-DISCOVERY-004.5`).
- `docs/specs/agents/system-design/profile-capability-discovery.md` ("Responsive behavior", "Inline selector loading feedback").
- `DESIGN.md`, `.agents/skills/mobile-parity/references/control-sizing.md`, `apps/web/LOCALIZATION.md`.

## Results

Implemented on 2026-12-10.

- `ModelConfigSelectorTrigger` accepts `isLoading`, exposes `aria-busy`/`data-loading`, applies the primary-accent border and surface tint, and renders the inline spinner plus localized short label (field) or a spinner replacing the chevron (compact).
- `ModelConfigResolutionStatus` now renders only actionable error and recovery states; the loading paragraph was removed.
- Added `agents:loadingModelOptionsShort` to every supported locale and wired the trigger loading state through workflow session configuration.
- Updated unit tests for the trigger, resolution status, workflow editor, and profile option flows; extended desktop, mobile, and onboarding Playwright specs with inline loading, `aria-busy`, `data-loading`, and control-height checks.
- The dynamic-only workflow fallback keeps the selector mounted with the current model while resolution is pending, then settles into the unavailable note on failure.
- Focused Vitest run passed: 61 tests across the selector loading, resolution status, workflow editor, profile options, profile capabilities, profile form fields, and option cache suites.
- `pnpm run i18n:check`, `pnpm run i18n:parity`, `pnpm run typecheck`, and `pnpm run lint` passed.
- `make build-backend` and `make build-web` passed.
- Playwright passed for the full desktop `agent-profile-acp.spec.ts`, the full `onboarding-agent-setup.spec.ts` (16 tests), and the full mobile-chrome `mobile-agent-profile-config-selector.spec.ts`, including zero extra `/resolve` requests with negative-assertion dwell windows, stable vertical layout, and phone-hidden secondary loading text.
