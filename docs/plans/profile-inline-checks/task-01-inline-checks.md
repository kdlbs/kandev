---
id: "01-inline-checks"
specification_version: 1
title: "Render inline profile checks"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PROFILE-DISCOVERY-003
acceptance_criteria:
  - AC-AGENTS-PROFILE-DISCOVERY-003.2
  - AC-AGENTS-PROFILE-DISCOVERY-003.3
  - AC-AGENTS-PROFILE-DISCOVERY-003.4
  - AC-AGENTS-PROFILE-DISCOVERY-003.5
  - AC-AGENTS-PROFILE-DISCOVERY-003.6
  - AC-AGENTS-PROFILE-DISCOVERY-003.7
  - AC-AGENTS-PROFILE-DISCOVERY-003.8
system_design:
  - ../../specs/agents/system-design/profile-capability-discovery.md
---

# Render inline profile checks

## Summary

Give the full profile editor stable, readable model and mode controls while
discovery runs. Keep recovery and permission risks visible near their controls.

## Inputs

Read [profile editor refresh](../../specs/agents/requirements/profile-capability-discovery.md#req-agents-profile-discovery-003-profile-editor-refresh-behavior)
and [responsive behavior](../../specs/agents/system-design/profile-capability-discovery.md#responsive-behavior).
Use the existing `ModelConfigTriggerLoading` and mobile profile selector as
visual references. Preserve the shared trigger's option-resolution contract.

## In scope

1. Extend the existing form and browser cases first. Hold discovery for a
   saved profile, an empty selection and a refresh. Distinguish `discoveryState`
   from `configIsLoading`. Keep controls unavailable during discovery without
   lowering label opacity. Retain matching labels or identifiers, not defaults
   inferred from unrelated providers. Preserve absent mode and Pi behavior.
2. In `profile-capabilities-row.tsx` group each localized hint with its field.
   Keep refresh aligned with triggers, not the bottom of a wrapped hint.
   Keep status data attributes observable; suppress redundant loading and
   ready prose only here. Retry must refresh the current draft. Keep command
   access, stale, missing-model, auth, install and policy recovery distinct.
3. In `PermissionToggleRow`, keep the safety explanation and label association.
   Add the checked badge without changing the switch's accessible name.
   Translate new text in all agents catalogs; regenerate derived locales.

## Out of scope

No changes to provider data, probing, permissions, model routing, shared
picker defaults or compact setup. No Fusion or connector changes.

## Acceptance

1. Full discovery shows readable values or skeletons, localized checking text
   and spinners instead of chevrons, with busy semantics and reduced motion.
   Model-only resolution never blocks an unrelated mode field.
2. On desktop and phone, ready fields show their own help. Failure exposes
   retry, preserves edits, and does not claim an unsaved value is saved.
3. The neutral permission row keeps the amber triangle and safety explanation
   in both states. Only the enabled state shows the high-risk badge.

## ASCII UI preview

[UI-01 to UI-03](plan.md#ascii-ui-preview), AC 003.2-003.8. Keep refresh
beside the model on phone. On desktop align it after the two fields.

```text
Desktop: [Model  Checking... o] [Mode  Checking... o] [Refresh]
Ready:   [Model             v] [Mode             v] [Refresh]
          Model hint            Mode hint
Phone:   [Model  Checking... o] [Refresh]
         [Mode   Checking... o]
Failure: Couldn't check options. [Retry]
Both:    ! Auto-approve all permissions [High risk] (on)
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/settings/profile-capabilities-row.tsx",
    "apps/web/components/settings/profile-capability-helpers.tsx",
    "apps/web/components/settings/profile-model-options.test.tsx",
    "apps/web/components/settings/profile-capability-status.tsx",
    "apps/web/components/settings/profile-permission-toggles.tsx",
    "apps/web/components/settings/profile-model-fields.tsx",
    "apps/web/components/settings/profile-form-fields.tsx",
    "apps/web/components/settings/profile-form-fields.test.tsx",
    "apps/web/components/settings/profile-capability-status.test.tsx",
    "apps/web/components/settings/model-discovery-note.tsx",
    "apps/web/components/settings/model-config-resolution-status.tsx",
    "apps/web/components/model-config-selector.tsx",
    "apps/web/components/model-config-selector-loading.test.tsx",
    "apps/web/hooks/domains/settings/use-profile-model-capabilities.ts",
    "apps/web/hooks/domains/settings/use-profile-capability-discovery.ts",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/e2e/helpers/profile-capability-discovery.ts",
    "apps/web/e2e/tests/settings/profile-capability-discovery.spec.ts",
    "apps/web/e2e/tests/settings/mobile-profile-capability-discovery.spec.ts"
  ],
  "scenarios": [
    {
      "id": "state-boundaries",
      "owner": "01-inline-checks",
      "ac": ["AC-AGENTS-PROFILE-DISCOVERY-003.2","AC-AGENTS-PROFILE-DISCOVERY-003.3","AC-AGENTS-PROFILE-DISCOVERY-003.6","AC-AGENTS-PROFILE-DISCOVERY-003.7"],
      "setup": "Render saved and unselected profiles with deferred discovery, including a provider without modes.",
      "action": "Resolve discovery, resolve only model options, edit launch settings, fail and retry with the edited draft.",
      "expected": "Unknown values alone use skeletons. No invented modes or false mode progress. Stale and specific recovery paths remain actionable. Draft survives.",
      "check": "Focused Vitest command below, including shared selector controls.",
      "surfaces": []
    },
    {
      "id": "profile-states",
      "owner": "01-inline-checks",
      "ac": ["AC-AGENTS-PROFILE-DISCOVERY-003.2","AC-AGENTS-PROFILE-DISCOVERY-003.3","AC-AGENTS-PROFILE-DISCOVERY-003.4","AC-AGENTS-PROFILE-DISCOVERY-003.5","AC-AGENTS-PROFILE-DISCOVERY-003.6","AC-AGENTS-PROFILE-DISCOVERY-003.7","AC-AGENTS-PROFILE-DISCOVERY-003.8"],
      "setup": "Use the profile discovery fixture with saved model and mode. Hold the probe response, also exercise a blank selection.",
      "action": "Inspect loading, release to ready, toggle approval on and off, force a transient refresh failure then retry by keyboard or tap.",
      "expected": "Inline progress, legible values or skeletons, aligned controls, contextual hints without ready prose, one recovery action per failure and retained values. Risk badge follows only the switch.",
      "check": "Run both targeted Playwright commands. Inspect UI-01 to UI-03 and retain viewport captures for checking, ready and recovery plus the toggle states.",
      "surfaces": ["desktop","phone"]
    }
  ]
}
```

## Verification

From the repository root. Record the failing regression first. For the
[UI review](../../../.agents/skills/qa/references/ui-review.md), compare
selector positions, label contrast, warning visibility and focused retry.
Measure 28px desktop controls and at least 44px phone/coarse targets. Verify
no horizontal overflow, including with long names. Keep reports and captures.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/settings/{profile-model-options,profile-form-fields,profile-capability-status,profile-model-fields,profile-capability-helpers,mode-combobox}.test.tsx components/model-config-selector{,-loading}.test.tsx)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/model-config-selector.tsx components/settings/{profile-model-options.test,profile-capabilities-row,profile-capability-helpers,profile-capability-status,profile-permission-toggles,profile-model-fields,model-discovery-note}.tsx e2e/helpers/profile-capability-discovery.ts e2e/tests/settings/{,mobile-}profile-capability-discovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/profile-capability-discovery.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-profile-capability-discovery.spec.ts)
git diff --check
```

## Files likely touched

Profile capabilities row, status, permission toggles, agents catalogs,
form tests and the two discovery specs listed above. Reuse the existing
hooks, status and discovery helper contracts.

## Dependencies

None.

## Risks

Changing shared status defaults would affect onboarding. A failed refresh
can retain a previous successful response; use discovery state, not the
presence of models, when deciding whether the fields are ready.

## Parallelism

Sequential.

## Results

The initial form run lacked `aria-busy` and showed a placeholder instead
of checking. The focused Vitest run now passes, including the option-only
control. Changed-file Oxlint, typecheck, both i18n commands and diff checks
passed. A stale generated locale required a fresh backend build before the
browser batch. The final managed runs used checked build reuse, one shard,
and PR capture on each project with the chat and Fusion regressions.

```json
[
  {
    "id":"state-boundaries","attempt":1,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "digest":"61c999a5f6a0bccb73c823f4e912e7a06015cf38b3e2e1c5b367b1fe41476188",
    "observed":"Vitest on working-tree inputs passed. Deferred checks retained the draft, showed skeletons only for missing values, allowed retry and left mode alone during option resolution.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-profile-chat/unit.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-profile-chat/unit.log":"daa1c2c58d47f64c6729b549b3ef0632ecfe06e56493fa7cbab841b4f70a295a"},
    "verdict":"pass"
  },
  {
    "id":"profile-states","attempt":1,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "digest":"61c999a5f6a0bccb73c823f4e912e7a06015cf38b3e2e1c5b367b1fe41476188",
    "observed":"Both profile discovery specs passed on working-tree inputs. The held probe displayed checking in place. Keyboard and touch retry restored choices and field hints. Only the enabled permission switch showed High risk.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-profile-chat/desktop/e2e.log","~/.cache/kdev-control/runs/4fb9af35-profile-chat/phone/e2e.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-profile-chat/desktop/e2e.log":"50b17a9d2a2c3973fcaf6fecfdab1079db3f699fc3bd88c0c68fe3dfc9492b4e",
      "~/.cache/kdev-control/runs/4fb9af35-profile-chat/phone/e2e.log":"c3fac9882374a2b304bdcc67b0c045ba9c83d11e86c582a985732bc0c985ca2e",
      "~/.cache/kdev-control/runs/4fb9af35-profile-chat/desktop/profile-capability-discovery--ready-high-risk.png":"e1b7e7a2cf5fc44aed5c5751a70f634b02e5f4b8cc895aea8657bbcf791f73f6",
      "~/.cache/kdev-control/runs/4fb9af35-profile-chat/phone/mobile-profile-capability-discovery--ready-high-risk.png":"d57b9e60879b0b8c5c6840e435226c6c8eadb2e30e7785dfe6f6018f021d9d42"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-profile-chat/desktop/profile-capability-discovery--ready-high-risk.png","simplicity_verdict":"pass","simplicity":"Each field owns its hint and the header owns commands.","visual_verdict":"pass","visual":"Aligned 28px fields and neutral permission row with clear amber risk label."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-profile-chat/phone/mobile-profile-capability-discovery--ready-high-risk.png","simplicity_verdict":"pass","simplicity":"Stacked controls keep each hint close to its selection.","visual_verdict":"pass","visual":"44px controls fit, the warning wraps and Retry remains reachable."}
    }
  },
  {
    "id":"state-boundaries","attempt":2,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "resolution":"Repeated the profile and shared-picker tests after the Fusion focus and layout changes.",
    "digest":"2c07baa614d87bd7f3087d04329fb307471a4a78cc1fb599c131144a301c73a5",
    "observed":"83 focused browser and utility tests passed with the final profile and Fusion controls.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-release/unit.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-release/unit.log":"7d43a3d9099b47fc677ea447790e7ec9e5f0bc43374b00d9bc29ccd955d0109d"},
    "verdict":"pass"
  },
  {
    "id":"profile-states","attempt":2,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "resolution":"Reran the profile discovery browser journeys and adjacent Copilot paths for both viewports.",
    "digest":"2c07baa614d87bd7f3087d04329fb307471a4a78cc1fb599c131144a301c73a5",
    "observed":"Six desktop and ten phone cases passed with checking, field hints, retries, commands and the High risk state intact.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-release/desktop/e2e.log","~/.cache/kdev-control/runs/4fb9af35-release/phone/e2e.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-release/desktop/e2e.log":"442fd3684a1290376b5260e6d8175e5f895bf2dbcf5fb911c91c30663dd9258e",
      "~/.cache/kdev-control/runs/4fb9af35-release/phone/e2e.log":"f2618a0ff21347b0b26e8ac5106c2798b911d98c98c5c8cc50901f5666f6214c",
      "~/.cache/kdev-control/runs/4fb9af35-release/desktop/profile-capability-discovery--ready-high-risk.png":"e1b7e7a2cf5fc44aed5c5751a70f634b02e5f4b8cc895aea8657bbcf791f73f6",
      "~/.cache/kdev-control/runs/4fb9af35-release/phone/mobile-profile-capability-discovery--ready-high-risk.png":"d57b9e60879b0b8c5c6840e435226c6c8eadb2e30e7785dfe6f6018f021d9d42"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-release/desktop/profile-capability-discovery--ready-high-risk.png","simplicity_verdict":"pass","simplicity":"Commands and field hints remain adjacent to their controls.","visual_verdict":"pass","visual":"The aligned fields and neutral warning row match earlier QA captures."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-release/phone/mobile-profile-capability-discovery--ready-high-risk.png","simplicity_verdict":"pass","simplicity":"The stacked fields keep the order and hints clear.","visual_verdict":"pass","visual":"The risk label and descriptions still fit within the phone layout."}
    }
  },
  {
    "id":"state-boundaries","attempt":3,"revision":"0b300d90cd29bc7b35213a4fa4e71a439d1de61a",
    "resolution":"Reran after merging upstream model summaries.",
    "digest":"34c0e51a5e8e4a9b724a72aeed42d6cbb72f0e37ac5ae01707ede7dcb6437d2b",
    "observed":"109 focused tests passed in the integrated working tree.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-pr-candidate/unit.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-pr-candidate/unit.log":"ed8e00555bbbec86517a2500217095a94574f62053bac57cbbada0e52c3579b6"},
    "verdict":"pass"
  },
  {
    "id":"profile-states","attempt":3,"revision":"0b300d90cd29bc7b35213a4fa4e71a439d1de61a",
    "resolution":"Repeated desktop and phone profile journeys on the integrated working tree.",
    "digest":"34c0e51a5e8e4a9b724a72aeed42d6cbb72f0e37ac5ae01707ede7dcb6437d2b",
    "observed":"Both browser batches passed and recreated the same profile settings captures.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/e2e.log","~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/e2e.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/e2e.log":"52b49824e1d2e47b9fa2a0f9705c0bc10903c43330b21d603815c7428cbbfad1",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/e2e.log":"c7febb40831399b62af06676ddb624764f765718ccf2f9308c8ebb57e2b5e07a",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/profile-capability-discovery--ready-high-risk.png":"e1b7e7a2cf5fc44aed5c5751a70f634b02e5f4b8cc895aea8657bbcf791f73f6",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/mobile-profile-capability-discovery--ready-high-risk.png":"d57b9e60879b0b8c5c6840e435226c6c8eadb2e30e7785dfe6f6018f021d9d42"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/profile-capability-discovery--ready-high-risk.png","simplicity_verdict":"pass","simplicity":"Commands and field hints stay beside their controls.","visual_verdict":"pass","visual":"Capture matches the previously inspected desktop state."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/mobile-profile-capability-discovery--ready-high-risk.png","simplicity_verdict":"pass","simplicity":"Stacked fields stay easy to scan.","visual_verdict":"pass","visual":"Capture matches the previously inspected phone state."}
    }
  },
  {
    "id":"state-boundaries","attempt":4,"revision":"4984e75a2e14e8c40a860c4c0fef7c5b5dc25d51",
    "resolution":"Retested profile options after the Fusion reconciliation fix.",
    "digest":"e4ed2b9a65fea51ab20c973229dfde0bfe829a8bccd2132f2a35e43bbf5552ee",
    "observed":"110 focused tests passed, including unrelated Fusion option preservation and ordinary model reconciliation.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-fixup/unit.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-fixup/unit.log":"98ade824a92cb83d65bc8ce54f5af1bd5ffb69d5accc38e83582b30a6a7671d4"},
    "verdict":"pass"
  },
  {
    "id":"profile-states","attempt":4,"revision":"4984e75a2e14e8c40a860c4c0fef7c5b5dc25d51",
    "resolution":"Added a fine-pointer regression on both sides of the responsive breakpoint.",
    "digest":"e4ed2b9a65fea51ab20c973229dfde0bfe829a8bccd2132f2a35e43bbf5552ee",
    "observed":"The full profile browser batch passed. At 767px, model and mode remained stacked with 44px controls. At 769px, the fields aligned in a row with 28px controls.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-fixup/desktop/e2e.log","~/.cache/kdev-control/runs/4fb9af35-fixup/phone/e2e.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-fixup/desktop/e2e.log":"6c3a006484603bce6b880a1d618f2bf15d7e76deb1cf7961cac90ab00f1cc26a",
      "~/.cache/kdev-control/runs/4fb9af35-fixup/phone/e2e.log":"5b799352514f61c8be79197a46a09faef834e9a07a11b6c71f4f16df1b260993",
      "~/.cache/kdev-control/runs/4fb9af35-fixup/desktop/profile-capability-discovery--ready-high-risk.png":"e1b7e7a2cf5fc44aed5c5751a70f634b02e5f4b8cc895aea8657bbcf791f73f6",
      "~/.cache/kdev-control/runs/4fb9af35-fixup/phone/mobile-profile-capability-discovery--ready-high-risk.png":"d57b9e60879b0b8c5c6840e435226c6c8eadb2e30e7785dfe6f6018f021d9d42"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-fixup/desktop/profile-capability-discovery--ready-high-risk.png","simplicity_verdict":"pass","simplicity":"Commands and field hints stay beside their controls.","visual_verdict":"pass","visual":"The capture matches the previous desktop verification."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-fixup/phone/mobile-profile-capability-discovery--ready-high-risk.png","simplicity_verdict":"pass","simplicity":"Stacked fields stay easy to scan.","visual_verdict":"pass","visual":"The capture matches the previous phone verification."}
    }
  }
]
```
