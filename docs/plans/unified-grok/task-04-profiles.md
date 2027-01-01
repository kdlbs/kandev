---
id: "04-profiles"
specification_version: 1
title: "Offer migration and refresh model options"
status: done
wave: 3
depends_on: ["01-runtime", "03-terminal"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-GROK-001
  - REQ-AGENTS-GROK-002
  - REQ-AGENTS-GROK-003
acceptance_criteria:
  - AC-AGENTS-GROK-001.1
  - AC-AGENTS-GROK-001.2
  - AC-AGENTS-GROK-002.1
  - AC-AGENTS-GROK-002.2
  - AC-AGENTS-GROK-003.2
system_design:
  - ../../specs/agents/system-design/unified-grok.md
---

# Offer migration and refresh model options

## Summary

The draft copies only supported model choices, sign-in refreshes options, and saving creates a separate profile with safe defaults.

## In scope

Use the concrete settings routes, installed-agent-card, agent-profiles-section and SettingsSaveProvider. Implement grok-profile-migration.ts with Go parser parity fixtures, omission labels and no secret values. Probe before save after sign-in. Wire Retry through RuntimeUpdateGuidanceSurface to the authorized POST and test failure TTL bypass. Preserve the virtual router. In dialect_grok.go distinguish advertised typed controls from synthesized options. Test set_config_option success, method-not-found fallback, legacy set_model, incompatible error formatting without retry, and removal of fast and reasoning_effort. Install frozen dependencies once before web checks in a fresh worktree.

Implement UI-01, all locales and public setup guidance. Exercise cancellation, retry, unsupported variants, stale catalog responses and successful profile creation. Use the linked design and expand scenario inputs for any additional touched files before collecting proof.

## Out of scope

Automatic upgrades, copying secrets and unrelated provider behavior.

## Acceptance

- The draft copies only supported model choices, sign-in refreshes options, and saving creates a separate profile with safe defaults.
- Exercise the failure and recovery case described under Risks.

## ASCII UI preview

UI-01. Setup and Settings > Agents. Desktop and phone use the same vertical order. On phone stack actions, keep the body scrollable and the save action reachable. Reuse localized controls. Labels and spacing are illustrative. Keep the warning before Save and automatic approval off by default.

```text
Grok (recommended)      [Set up]
  Update guidance
  Checking... / 2.0.25 current / Unknown [Retry]
  Update available      [View instructions]
Cursor (legacy)         [Create Grok profile]

New Grok profile (separate page)
  Account               [Sign in]
  Model                 [grok-4.7 v]
  Reasoning             [High v]
  Fast                  [ ]
  CLI passthrough       [ ]
  Always approve tools  [ ]
  Review omitted Cursor settings
  [Cancel]              [Save profile]
```

Show only the applicable status, authentication and supported option rows. When a model is unavailable show a labelled replacement selector and disable save until valid. Verify in the integrated settings journey.

[Combined preview](plan.md#ascii-ui-preview) covers AC-AGENTS-GROK-001.1, AC-AGENTS-GROK-001.2, AC-AGENTS-GROK-002.1, AC-AGENTS-GROK-002.2, AC-AGENTS-GROK-003.2.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/agents/grok_acp.go",
    "apps/backend/internal/agent/agents/grok_acp_test.go",
    "apps/backend/internal/agentctl/acpcompat/grok.go",
    "apps/backend/internal/agentctl/acpcompat/grok_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_advertised_options.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok_typed_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/meta_convert.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/model_apply_test.go",
    "apps/backend/internal/agentctl/server/utility/acp_executor.go",
    "apps/backend/internal/agentctl/server/utility/acp_probe_legacy_grok_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/web/app/settings/agents/[agentId]/agent-draft.ts",
    "apps/web/app/settings/agents/[agentId]/agent-save-helpers.ts",
    "apps/web/app/settings/agents/[agentId]/agent-setup-parts.tsx",
    "apps/web/app/settings/agents/[agentId]/page.tsx",
    "apps/web/app/settings/agents/page.tsx",
    "apps/web/components/onboarding/step-agents.tsx",
    "apps/web/components/settings/agent-lifecycle-badge.tsx",
    "apps/web/components/settings/agent-profile-page.tsx",
    "apps/web/components/settings/agent-runtime-policies.test.tsx",
    "apps/web/components/settings/agent-runtime-policies.tsx",
    "apps/web/components/settings/agent-runtime-update-guidance-surface.tsx",
    "apps/web/components/settings/agent-runtime-update-manager.tsx",
    "apps/web/components/settings/agents/agent-profiles-section.tsx",
    "apps/web/components/settings/grok-migration-panel.test.tsx",
    "apps/web/components/settings/grok-migration-panel.tsx",
    "apps/web/components/settings/grok-profile-migration.test.ts",
    "apps/web/components/settings/grok-profile-migration.ts",
    "apps/web/components/settings/installed-agent-card.tsx",
    "apps/web/components/settings/profile-capabilities-row.tsx",
    "apps/web/components/settings/profile-capability-helpers.tsx",
    "apps/web/components/settings/profile-form-fields.tsx",
    "apps/web/components/settings/profile-model-fields.tsx",
    "apps/web/e2e/helpers/grok-acp-fixture.mjs",
    "apps/web/e2e/tests/settings/mobile-unified-grok.spec.ts",
    "apps/web/e2e/tests/settings/unified-grok-helpers.ts",
    "apps/web/e2e/tests/settings/unified-grok.spec.ts",
    "apps/web/hooks/domains/settings/use-grok-selection.ts",
    "apps/web/lib/api/domains/agent-update-api.test.ts",
    "apps/web/lib/api/domains/agent-update-api.ts",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "profiles",
      "ac": [
        "AC-AGENTS-GROK-001.1",
        "AC-AGENTS-GROK-001.2",
        "AC-AGENTS-GROK-002.1",
        "AC-AGENTS-GROK-002.2",
        "AC-AGENTS-GROK-003.2"
      ],
      "owner": "04-profiles",
      "setup": "Seed a Cursor variant with force enabled, an expired Grok login and two models with different option sets.",
      "action": "Implement UI-01, all locales and public setup guidance. Exercise cancellation, retry, unsupported variants, stale catalog responses and successful profile creation. Use the concrete settings routes, installed-agent-card, agent-profiles-section and SettingsSaveProvider. Implement grok-profile-migration.ts with Go parser parity fixtures, omission labels and no secret values. Probe before save after sign-in. Wire Retry through RuntimeUpdateGuidanceSurface to the authorized POST and test failure TTL bypass. Preserve the virtual router. In dialect_grok.go distinguish advertised typed controls from synthesized options. Test set_config_option success, method-not-found fallback, legacy set_model, incompatible error formatting without retry, and removal of fast and reasoning_effort. Install frozen dependencies once before web checks in a fresh worktree.",
      "expected": "The draft copies only supported model choices, sign-in refreshes options, and saving creates a separate profile with safe defaults.",
      "check": "(cd apps/backend && go test -trimpath -run 'Grok' ./internal/agentctl/acpcompat ./internal/agentctl/server/adapter/transport/acp)\n(cd apps/web && pnpm exec vitest run components/settings/grok-profile-migration.test.ts components/settings/agent-runtime-policies.test.tsx lib/api/domains/agent-update-api.test.ts) Inspect labelled focus, clipping, target sizes and recovery against UI-01. Retain sanitized captures per state and test output.",
      "surfaces": [
        "desktop/draft",
        "desktop/unavailable",
        "phone/draft",
        "phone/unavailable"
      ],
      "cadence": "early",
      "risk": "high"
    }
  ]
}
```

## Verification

Seed a Cursor variant with force enabled, an expired Grok login and two models with different option sets. Implement UI-01, all locales and public setup guidance. Exercise cancellation, retry, unsupported variants, stale catalog responses and successful profile creation. The draft copies only supported model choices, sign-in refreshes options, and saving creates a separate profile with safe defaults. Preserve evidence of both outcomes including the failure described below.

```bash
(cd apps/backend && go test -trimpath -run 'Grok' ./internal/agentctl/acpcompat ./internal/agentctl/server/adapter/transport/acp)
(cd apps/web && pnpm exec vitest run components/settings/grok-profile-migration.test.ts components/settings/agent-runtime-policies.test.tsx lib/api/domains/agent-update-api.test.ts)
```

## Files likely touched

- `apps/web/components/onboarding/step-agents.tsx`
- `apps/backend/internal/agentctl/acpcompat/grok.go`
- `apps/backend/internal/agentctl/acpcompat/grok_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_grok_test.go`
- `docs/public/agents-and-profiles.md`
- `apps/backend/internal/agent/agents/grok_acp.go`
- `apps/backend/internal/agent/agents/grok_acp_test.go`
- `apps/web/app/settings/agents/page.tsx`
- `apps/web/app/settings/agents/[agentId]/page.tsx`
- `apps/web/app/settings/agents/[agentId]/agent-save-helpers.ts`
- `apps/web/lib/api/domains/agent-update-api.ts`
- `apps/web/lib/api/domains/agent-update-api.test.ts`
- `apps/web/components/settings/installed-agent-card.tsx`
- `apps/web/components/settings/agents/agent-profiles-section.tsx`
- `apps/web/components/settings/agent-profile-page.tsx`
- `apps/web/components/settings/profile-form-fields.tsx`
- `apps/web/components/settings/grok-profile-migration.ts`
- `apps/web/components/settings/grok-profile-migration.test.ts`
- `apps/web/components/settings/agent-runtime-update-manager.tsx`
- `apps/web/components/settings/agent-runtime-update-guidance-surface.tsx`
- `apps/web/components/settings/agent-runtime-policies.tsx`
- `apps/web/components/settings/agent-runtime-policies.test.tsx`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/model_apply_test.go`
- `apps/web/src/locales/en/agents.json`
- `apps/web/src/locales/fr/agents.json`
- `apps/web/src/locales/ja/agents.json`
- `apps/web/src/locales/ko/agents.json`
- `apps/web/src/locales/pseudo/agents.json`
- `apps/web/src/locales/pt-pt/agents.json`
- `apps/web/src/locales/zh-cn/agents.json`
- `apps/web/src/locales/zh-hk/agents.json`
- `apps/web/src/locales/zh-tw/agents.json`

## Dependencies

01-runtime, 03-terminal

## Risks

Delayed responses can overwrite a selection. Resolve requests out of order and verify current values and disabled save for invalid models.

## Parallelism

sequential

## Inputs

Use the linked design, the scenario fixtures and existing adjacent tests.

## Results

Backend and web implementation completed with public docs updated (`docs/public/agents-and-profiles.md`). During Task 05 E2E verification, three follow-up web fixes were landed (`grok-migration-panel.tsx` Cancel guard bypass, `installed-agent-card.tsx` `refreshModelsOnDone` for `grok-acp`, and `profile-capability-helpers.tsx` one-shot migration draft auto-probe); `oxlint`, `pnpm run typecheck`, `grok-migration-panel.test.tsx`, `profile-capability-status.test.tsx`, and both desktop/mobile E2E journeys passed.

```json
[
  {
    "id": "profiles",
    "attempt": 1,
    "revision": "e26a97c8b120 with working tree inputs",
    "digest": "9462df1fc4769c44646b0a141c721224915045befa1ef6292a56267630725ddb",
    "observed": "Focused Grok ACP and web regressions passed. The desktop and phone journeys exercised safe migration, sign-in refresh and the disabled save action for an unavailable source model.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/backend.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/web-unit.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/web-types.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop.log",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/backend.log": "05b0b6e67b9b8c3dfae4b34bde6b87663c5239e1fd240d9b9f3d44b9a4e0c606",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/web-unit.log": "3c0170ca976055037b2416c3fc9d426af3d88a1120a30eb81a54098a41de205a",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/web-types.log": "743f36eaad6aa79d0b656ce029061741aa58d4d70f4d67fb220226eb98b8cb5a",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop.log": "9215ccd31ac4847316b3cad31373971233596cc57544afc421b9e6e86d4830ba",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone.log": "60444bf5b0f496a5c2d9b6d3d2c7ae5f685a3161a9d604ba6a3e052b49f06134",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--draft.png": "c91bf18524eafef772b050b3c59e5f237911533d2762293716c44ceeb5acab7a",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--unavailable.png": "3afb2ab97a68c599d80c18307746984d1676a51b2d66e3ebffd32be6e0e3a348",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--draft.png": "c5bc570c36ed4b8ecb65f4360ac598f2e7d3db6ab0867f99dc06ae54f513cbfe",
      "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--unavailable.png": "d635484eeca622af8410babd0d4d7a3891d99a620bf74065df5b48c8a8a3cdfe"
    },
    "review": {
      "desktop/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--draft.png",
        "simplicity": "The draft explains the omitted settings and offers cancellation before saving.",
        "visual": "The warning and form are stacked, and the footer remains distinct from the scrollable body.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/unavailable": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-desktop/unified-grok--unavailable.png",
        "simplicity": "The alert tells the user to select a replacement. A named draft stayed unsavable while the model was missing.",
        "visual": "The alert wraps within its panel and the disabled save action remains visible.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--draft.png",
        "simplicity": "The draft explains the omitted settings and offers cancellation before saving.",
        "visual": "The warning and form are stacked, and the footer remains distinct from the scrollable body.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/unavailable": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-handoff.uAVr9l/final-phone/mobile-unified-grok--unavailable.png",
        "simplicity": "The alert tells the user to select a replacement. A named draft stayed unsavable while the model was missing.",
        "visual": "The alert wraps within its panel and the disabled save action remains visible.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "profiles",
    "attempt": 2,
    "revision": "97e2816cd455",
    "digest": "3ac6a5b5a903883d95df3ad44e4e6ed148814066d9394d1734f8f476f8598657",
    "observed": "Grok ACP, legacy probe, migration, picker and recovery regressions passed, with typecheck and both journeys.",
    "verdict": "pass",
    "resolution": "Rechecked after the PR 6282 review fixes.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/profiles.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/web-types.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--unavailable.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--unavailable.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/profiles.log": "bbde7d90438db6cd03480413c902d706b102abc84e3ed41f9f04f326c5106e72",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/web-types.log": "743f36eaad6aa79d0b656ce029061741aa58d4d70f4d67fb220226eb98b8cb5a",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop.log": "f5d31cb78bb819a198110224d1b3a2a3be52016d632c9a8f23dde3f6c3dfc92f",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone.log": "69f7a89eac02494ff95fd7ba200b379a75d86105be6af550b3e8b04d16d4ad14",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png": "2553d4428792beb83d4c426986fd3ab8516b0d533f88ad77b1e93dafb8d537c6",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--unavailable.png": "30fc1233943a84a3788f236a547acab386bfab45d4a89d66c651473c71d44cf7",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png": "251150d1250c89cd54665f48f49b84bdc21756c9d92e2bda78032adbc4c6d1c1",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--unavailable.png": "a013e2d566d107fae6d046c79f0a4c2588f02702cba0ca345f2b9257ae33ff1b"
    },
    "review": {
      "desktop/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel. Model choice waits for sign-in.",
        "visual": "The blank picker shows a placeholder. The floating save bar is separate from Cancel.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/unavailable": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--unavailable.png",
        "simplicity": "The alert asks for a replacement, the picker is blank and Save is disabled. The journey then chose Grok 4.7, saved and read it back.",
        "visual": "The alert wraps in its panel. The floating save bar overlays the model row until the page scrolls.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel.",
        "visual": "The sticky save bar covers the lower edge of Cancel until the page scrolls. Cancel stayed tappable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/unavailable": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--unavailable.png",
        "simplicity": "Scrolled to the picker it shows a placeholder and Save is disabled. The journey then chose Grok 4.7, saved and read it back.",
        "visual": "The picker and save bar are both reachable with no horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "profiles",
    "attempt": 3,
    "revision": "92b75e6c71ef",
    "digest": "7a4c9bd1f4933d20f6f90c64e5bc50c2f49af81a420ffd68f1a559c552d4c24a",
    "observed": "Grok ACP and migration tests, typecheck and both journeys passed on the rebased tree.",
    "verdict": "pass",
    "resolution": "Rechecked after rebasing onto main, which changed backend inputs. Kept the earlier visual review: its captures predate the rebase and no web input changed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/profiles.log",
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/web-types.log",
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/desktop.log",
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/mobile.log",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--unavailable.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--unavailable.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/profiles.log": "79b940458d100a7cdb2030d7abd750369270ac807d506dc3b6243aaeaf2472d1",
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/web-types.log": "743f36eaad6aa79d0b656ce029061741aa58d4d70f4d67fb220226eb98b8cb5a",
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/desktop.log": "605f1e836c2ed85412a56463c69508c81b88871d93546cda30f773eb8c386ff1",
      "/root/.cache/kdev-control/runs/unified-grok-rebase.TznivT/mobile.log": "ce522135ce23b7a6ae4e15e1c4b7e293c4fcef072ba0222b25571e8c25bb36c3",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png": "2553d4428792beb83d4c426986fd3ab8516b0d533f88ad77b1e93dafb8d537c6",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--unavailable.png": "30fc1233943a84a3788f236a547acab386bfab45d4a89d66c651473c71d44cf7",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png": "251150d1250c89cd54665f48f49b84bdc21756c9d92e2bda78032adbc4c6d1c1",
      "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--unavailable.png": "a013e2d566d107fae6d046c79f0a4c2588f02702cba0ca345f2b9257ae33ff1b"
    },
    "review": {
      "desktop/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel. Model choice waits for sign-in.",
        "visual": "The blank picker shows a placeholder. The floating save bar is separate from Cancel.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/unavailable": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-desktop/unified-grok--unavailable.png",
        "simplicity": "The alert asks for a replacement, the picker is blank and Save is disabled. The journey then chose Grok 4.7, saved and read it back.",
        "visual": "The alert wraps in its panel. The floating save bar overlays the model row until the page scrolls.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/draft": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--draft.png",
        "simplicity": "The draft lists omitted settings and offers Cancel.",
        "visual": "The sticky save bar covers the lower edge of Cancel until the page scrolls. Cancel stayed tappable.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/unavailable": {
        "capture": "/root/.cache/kdev-control/runs/unified-grok-fixup.e65mFx/final-phone/mobile-unified-grok--unavailable.png",
        "simplicity": "Scrolled to the picker it shows a placeholder and Save is disabled. The journey then chose Grok 4.7, saved and read it back.",
        "visual": "The picker and save bar are both reachable with no horizontal overflow.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  }
]
```
