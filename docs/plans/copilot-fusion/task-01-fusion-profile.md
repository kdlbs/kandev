---
id: "01-fusion-profile"
specification_version: 1
title: "Support Fusion launch preferences"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-COPILOT-FUSION-001
acceptance_criteria:
  - AC-AGENTS-COPILOT-FUSION-001.1
  - AC-AGENTS-COPILOT-FUSION-001.2
  - AC-AGENTS-COPILOT-FUSION-001.3
  - AC-AGENTS-COPILOT-FUSION-001.4
system_design:
  - ../../specs/agents/system-design/copilot-fusion.md
---

# Support Fusion launch preferences

## Summary

Let a Copilot ACP profile request an observed tier at launch without
registering a new model. Keep requested and effective settings distinct.

## Inputs

[Requirements](../../specs/agents/requirements/copilot-fusion.md),
[design](../../specs/agents/system-design/copilot-fusion.md) and the
[runtime observations](plan.md#technical-approach). Use the existing
long-context profile fixture and `copilotplugins` compatibility runner.

## In scope

1. Start with failing help parser and final argv tests. Exercise an unfamiliar
   safe tier, malformed text, duplicate IDs, a changed active runtime, stale
   responses, unavailable CLI, and provider rejection. Extend the authorized
   profile response only. Bound help output and never persist it.
2. Use the existing tokenized flag list and profile validation. Test
   conflicting custom arguments, explicit model overrides, inherited effort,
   and unrelated flags. Verify preview, probe and actual child argv agree.
3. Add the profile-specific localized control, contextual recovery and
   documentation. Reuse the existing profile draft and refresh mechanism.
   Extend input tracking below for any additional implementation files.

## Out of scope

Shared model options, automatic prompt probes, provider configuration writes,
runtime upgrades and switching the active session tier.

## Acceptance

1. Only applicable profiles expose observed choices. Unavailable discovery
   and removal never destroy a saved preference or unrelated custom flags.
2. Select, change, discard, reload and recover inside Start model on desktop
   and phone. Ordinary selections remove the preset. No stale effort is sent.
3. Real execution distinguishes routing from successful initialization;
   rejection remains visible without silent substitution by Kandev.

## ASCII UI preview

[UI-01](plan.md#ascii-ui-preview), 001.1-001.4. One inline setting.

```text
Desktop: [Copilot Fusion / High v] [Agent v]
         Fusion tier              Learn more
         [ Standard | High | Max ]
Phone:   Start model picker
         Copilot Fusion
         [ Standard | High | Max ]
Recovery after closing the picker:
         [Copilot Fusion / High v] [Agent v]
         High unavailable. [Remove Fusion]
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/copilotplugins/fusion.go",
    "apps/backend/internal/agent/copilotplugins/fusion_test.go",
    "apps/backend/internal/agent/copilotplugins/runner.go",
    "apps/backend/internal/agent/hostutility/copilot_plugins.go",
    "apps/backend/internal/agent/hostutility/copilot_plugins_test.go",
    "apps/backend/internal/agent/hostutility/profile_capability_cache.go",
    "apps/backend/internal/agent/hostutility/types.go",
    "apps/backend/internal/agent/settings/cliflags/copilot_fusion.go",
    "apps/backend/internal/agent/settings/handlers/profile_handlers.go",
    "apps/backend/internal/agent/settings/controller/profile_discovery.go",
    "apps/backend/internal/agent/settings/controller/profile_discovery_test.go",
    "apps/backend/internal/agent/settings/controller/profile_crud.go",
    "apps/backend/internal/agent/settings/dto/dto.go",
    "apps/backend/internal/agent/settings/cliflags/tokenise.go",
    "apps/backend/internal/agent/copilotplugins/compatibility.go",
    "apps/backend/internal/agent/hostutility/profile_probe.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go",
    "apps/backend/internal/agent/runtime/lifecycle/copilot_fusion_test.go",
    "apps/web/lib/types/http-agents.ts",
    "apps/web/hooks/domains/settings/use-profile-model-capabilities.ts",
    "apps/web/hooks/domains/settings/use-profile-model-options.ts",
    "apps/web/components/settings/profile-model-options.test.tsx",
    "apps/web/components/settings/agent-profile-page.tsx",
    "apps/web/components/model-config-selector.tsx",
    "apps/web/components/settings/profile-model-fields.tsx",
    "apps/web/components/settings/profile-model-fields.test.tsx",
    "apps/web/components/settings/profile-form-fields.tsx",
    "apps/web/components/settings/profile-form-fields.test.tsx",
    "apps/web/components/settings/profile-capabilities-row.tsx",
    "apps/web/components/settings/cli-flags-field-model.ts",
    "apps/web/components/settings/cli-flags-field.tsx",
    "apps/web/components/settings/copilot-fusion-field.tsx",
    "apps/web/src/locales/_verbatim.json",
    "apps/web/src/locales/en/agents.json",
    "apps/web/src/locales/fr/agents.json",
    "apps/web/src/locales/ja/agents.json",
    "apps/web/src/locales/ko/agents.json",
    "apps/web/src/locales/pt-pt/agents.json",
    "apps/web/src/locales/zh-cn/agents.json",
    "apps/web/src/locales/zh-hk/agents.json",
    "apps/web/src/locales/zh-tw/agents.json",
    "apps/web/src/locales/pseudo/agents.json",
    "apps/web/e2e/tests/settings/copilot-profile-fusion.spec.ts",
    "apps/web/e2e/tests/settings/copilot-profile-fusion-helpers.ts",
    "apps/web/e2e/tests/settings/mobile-copilot-profile-fusion.spec.ts",
    "docs/public/agents-and-profiles.md"
  ],
  "scenarios": [
    {
      "id": "launch",
      "owner": "01-fusion-profile",
      "ac": ["AC-AGENTS-COPILOT-FUSION-001.1","AC-AGENTS-COPILOT-FUSION-001.3","AC-AGENTS-COPILOT-FUSION-001.4"],
      "risk": "high",
      "cadence": "early",
      "setup": "Use a recording Copilot runtime with controlled help output and a saved effort.",
      "action": "Probe, preview and launch Off and selected profiles. Change the runtime and repeat with malformed help, competing arguments and a rejected tier.",
      "expected": "Only current candidates appear. Exactly one complete request reaches the selected launch. Off is unchanged. Conflicts and rejection never become successful fallback.",
      "check": "Focused Go tests below with child argv and returned discovery data.",
      "surfaces": []
    },
    {
      "id": "profile",
      "owner": "01-fusion-profile",
      "ac": ["AC-AGENTS-COPILOT-FUSION-001.1","AC-AGENTS-COPILOT-FUSION-001.2","AC-AGENTS-COPILOT-FUSION-001.3","AC-AGENTS-COPILOT-FUSION-001.4"],
      "setup": "Use the mock Copilot profile with a concrete model, effort and unrelated flag.",
      "action": "Select Standard with Space and change to High with ArrowRight after refresh on desktop, or tap High on phone. Save and reload. Remove the advertised tier, check model, mode and refresh alignment, then remove Fusion and save.",
      "expected": "UI-01 shows inline tiers and localized recovery. Selecting a normal model removes Fusion. API readback matches preview, unrelated flags survive and shared catalogs do not change.",
      "check": "Vitest and both Playwright commands below with UI review and saved profile readback.",
      "surfaces": ["desktop","phone"]
    },
    {
      "id": "routing",
      "owner": "01-fusion-profile",
      "ac": ["AC-AGENTS-COPILOT-FUSION-001.3","AC-AGENTS-COPILOT-FUSION-001.4"],
      "verification_kind": "hosted",
      "prerequisites": ["Eligible signed-in Copilot CLI and authorization for one billable smoke prompt"],
      "setup": "Use a disposable Kandev instance, clean workspace and a supported requested tier.",
      "action": "Start a new task through that profile with the prompt Reply only OK. Inspect only the corresponding provider routing events.",
      "expected": "Copilot explicitly records Fusion routing for that turn. Auto alone is insufficient. A missing signal or denied access remains an evidence gap.",
      "check": "Record CLI version, requested tier and sanitized provider event types for this turn, not raw frames or account data.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the root. Retain test reports, child argv from fixtures and
[UI review](../../../.agents/skills/qa/references/ui-review.md) captures
of Off, requested and unavailable states. Check keyboard operation, field
wrapping, no horizontal overflow and phone tap targets. Perform `routing`
only with its prerequisite; do not use the developer's running instance.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Test(CopilotFusion|CopilotPluginSupportedProfileProcesses|FetchProfileDynamicModels|CopilotPluginProfileProbeFailureReason|CopilotPluginSupportedLaunchPaths|.*PassthroughOnlyCLIFlag.*|.*ResolveProfileLaunchTokens.*|CreateProfileEndpoint|UpdateProfileEndpoint)' ./internal/agent/{copilotplugins,hostutility,settings/controller,settings/handlers,runtime/lifecycle})
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm test components/settings/{profile-model-fields,profile-form-fields,profile-model-options,cli-flags-field}.test.tsx components/model-config-selector{,-loading}.test.tsx)
(cd apps/web && pnpm run i18n:check && pnpm run i18n:parity && pnpm run typecheck)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings components/settings/{agent-profile-page,profile-model-fields,profile-model-fields.test,profile-capabilities-row,cli-flags-field,copilot-fusion-field}.tsx components/model-config-selector.tsx components/settings/cli-flags-field-model.ts lib/types/http-agents.ts hooks/domains/settings/use-profile-model-capabilities.ts e2e/tests/settings/*copilot-profile-fusion*.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/settings/copilot-profile-fusion.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project mobile-chrome tests/settings/mobile-copilot-profile-fusion.spec.ts)
git diff --check
```

## Files likely touched

Profile discovery DTO and controller, launch validation and tests, profile
editor, flag helpers, catalogs, browser specs and profile docs in Scenarios.

## Dependencies

None. Coordinate overlapping profile editor changes sequentially.

## Risks

Help can change or list policy-disabled tiers. A successful Auto handshake
is not a routing receipt. Do not report either as verified execution.

## Parallelism

Sequential.

## Results

Before implementation, the Go tests observed missing discovery and accepted
conflicting model flags. The initial profile test found no Fusion choice.
After the change, the picker regression lives in profile-model-fields.test.tsx.
The mobile test initially measured the background trigger after opening a
modal; it now measures before opening. With a long catalog the desktop
footer clipped at 720px. A full-visibility regression failed, then passed
after constraining the popover to its available height. The disabled-preset
control now uses a fresh fixture per conflict. Typecheck, targeted Oxlint,
catalog parity, i18n checks, spec validation and diff checks passed.

The follow-up Chromium regression initially lost focus on Standard and
reported misaligned refresh, mode and recovery controls (red.log). The
corrected runs used the listed commands with checked build reuse and
CAPTURE_PR_ASSETS=1. The profile and adjacent browser cases passed on both
projects. The phone check scrolls recovery into view before verifying its
full hit area. The Go checks used -trimpath.

On 2026-12-23 the isolated Kandev profile probe returned `auth_required`
without a prompt. The signed-in Copilot CLI 1.0.129 then received the one
authorized `Reply only OK` prompt through acpdbg (ACP v1), using
`--model fusion --fusion-tier high --reasoning-effort none`. The CLI
recorded `fusionSelected: true`, `session.fusion_resolved` and
`session.fusion_completed` for the same turn. The `hydrafusion` router used
the single pattern, one request to `gpt-6-luna`, outcome `completed`, and
reply `OK`. ACP reported `auto` and `end_turn`. This confirms provider
routing but does not replace the end-to-end Kandev scenario.

The retry used the installed CLI's existing login and a fresh Kandev data
directory and synthetic repository. Profile discovery returned the three
tiers with `auto` selected. Kandev dispatched one live prompt. Copilot
resolved and completed the same turn with `hydrafusion` and the critique
pattern, and the single Kandev turn returned `OK`. The disposable backend
was stopped.

```json
[
  {
    "id":"launch","attempt":1,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "digest":"e8c3b52a12fbaeab6834cf8c303c58ebf5227b6c903ee6c92c8a22351a75c579",
    "observed":"Focused Go command passed on dirty inputs. The managed CLI supplied tier candidates separately from Auto, cache reuse preserved IDs, malformed lists were rejected, launch applied one preset and incompatible arguments failed.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-fusion/go-final.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-fusion/go-final.log":"e9e112d3a0ac3361a38a6a88adaa418c0c6ce19e6d6cc25e2fd7ece326a6e27a"},
    "verdict":"pass"
  },
  {
    "id":"profile","attempt":1,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "digest":"e8c3b52a12fbaeab6834cf8c303c58ebf5227b6c903ee6c92c8a22351a75c579",
    "observed":"68 Vitest cases and both targeted browser journeys passed with CAPTURE_PR_ASSETS=1 and checked build reuse. Mocked discovery, real profile persistence and preview. Saved High survived reload, an unavailable tier could be removed, and selecting Auto removed only the preset.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-fusion/web-final.log","~/.cache/kdev-control/runs/4fb9af35-fusion/desktop-verified.log","~/.cache/kdev-control/runs/4fb9af35-fusion/phone-verified.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-fusion/web-final.log":"9e9ec3fb400971d4fb8760788a663a58be8269936bca021a153b1ebbc75d0c80",
      "~/.cache/kdev-control/runs/4fb9af35-fusion/desktop-verified.log":"9f0c17b67c13b8be2f7786fa0f9915d114422b589b2a6b876696cfb2738d11b1",
      "~/.cache/kdev-control/runs/4fb9af35-fusion/phone-verified.log":"ddb583ffae076fb6d9a5def5fb65e81458ecc67af65a8cf89621636604b21ed3",
      "~/.cache/kdev-control/runs/4fb9af35-fusion/copilot-profile-fusion--tier-selected.png":"97e59558c8caf8150383c48688548a8f485eda7cbea7355aab00627820fe4431",
      "~/.cache/kdev-control/runs/4fb9af35-fusion/mobile-copilot-profile-fusion--tier-selected.png":"e85b018d8df3baf66800bef821e00fd548564f8d35fc29d5b373230a000a7979"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-fusion/copilot-profile-fusion--tier-selected.png","simplicity_verdict":"pass","simplicity":"One picker for model and tier; no separate form control.","visual_verdict":"pass","visual":"28px controls match. Full tier help fits under the scrolling model list."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-fusion/mobile-copilot-profile-fusion--tier-selected.png","simplicity_verdict":"pass","simplicity":"One tap selects High within the existing sheet.","visual_verdict":"pass","visual":"44px controls match, all tiers fit and help clears the bottom edge."}
    }
  },
  {
    "id":"launch","attempt":2,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "resolution":"Repeated launch checks after the shared profile inputs changed.",
    "digest":"44410bcdf62690ed41ae7f5e92bbb25faca4bb41c829f491b1ed01ed43046acd",
    "observed":"Focused discovery, validation and launch tests passed across all four packages on the corrected working tree.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-qa-fixes/go.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-qa-fixes/go.log":"cefc7151f75fee2d106d31eca8a83174126ca6c79c233cb6043b2f86055e5b72"},
    "verdict":"pass"
  },
  {
    "id":"profile","attempt":2,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "resolution":"Kept the focused tier mounted during discovery and moved recovery out of the model field into a shared grid row.",
    "digest":"44410bcdf62690ed41ae7f5e92bbb25faca4bb41c829f491b1ed01ed43046acd",
    "observed":"70 Vitest cases passed. In Chromium, Space selected Standard, focus survived refresh and ArrowRight selected High. On both viewports recovery rendered below mode and did not displace Refresh. Mocked discovery and real profile save, reload and removal passed.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-qa-fixes/web.log","~/.cache/kdev-control/runs/4fb9af35-qa-fixes/desktop-final.log","~/.cache/kdev-control/runs/4fb9af35-qa-fixes/phone-final.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-qa-fixes/web.log":"037eaba867708f2ae604cced7627520503282feff29c77c45d8f53a1c1dc4ae5",
      "~/.cache/kdev-control/runs/4fb9af35-qa-fixes/desktop-final.log":"7c6eaaf7d7b18bfd9febd8b0f887b7e69d951872ad6627fc222da2cfb395e45e",
      "~/.cache/kdev-control/runs/4fb9af35-qa-fixes/phone-final.log":"c93746ae9110293b19247c0d43bb82c2ef9900b3c0ddf4e532ef32486e6dd99b",
      "~/.cache/kdev-control/runs/4fb9af35-qa-fixes/desktop-aligned.png":"efa7aafecf4ed1af49bc3bab56faaf9e57a94260523c0c02988b1dd59eda74a2",
      "~/.cache/kdev-control/runs/4fb9af35-qa-fixes/phone-aligned.png":"c763d32a7678bde6a29d41ec9d2f21e53b0e5ff79939778bc40395c5e8a6e15c"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-qa-fixes/desktop-aligned.png","simplicity_verdict":"pass","simplicity":"Arrow navigation continues without returning to the picker.","visual_verdict":"pass","visual":"Model, mode and refresh share a baseline above the recovery row."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-qa-fixes/phone-aligned.png","simplicity_verdict":"pass","simplicity":"The removal action stays with its explanation.","visual_verdict":"pass","visual":"Refresh stays beside model, mode stacks below and the full recovery action fits after scrolling."}
    }
  },
  {
    "id":"routing","attempt":1,"revision":"472190ae320a33c4dcbeba884ae8aedf833df4d3",
    "digest":"44410bcdf62690ed41ae7f5e92bbb25faca4bb41c829f491b1ed01ed43046acd",
    "proof_kind":"hosted",
    "observed":"Disposable Kandev profile discovery succeeded with the host Copilot CLI login. CLI 1.0.129 confirmed Fusion High routing and completion on the same live turn, and Kandev persisted the OK reply.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-fusion-live/result.json"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-fusion-live/result.json":"bf5fa8969b36c517f2f4a5dd1d0926c25d26a76131b2bb40c09053a5e042a4e5"},
    "verdict":"pass"
  },
  {
    "id":"launch","attempt":3,"revision":"0b300d90cd29bc7b35213a4fa4e71a439d1de61a",
    "resolution":"Retested the working-tree merge with main.",
    "digest":"87463a0209a4e1d30bac4f00109a9eac324c2b41fd97fa7c14746384a823ffd6",
    "observed":"The focused Go discovery, profile and launch tests passed.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-pr-candidate/go.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-pr-candidate/go.log":"f4693f93194cf2ff93484b0bc4a5185165872903809d8a0f031deb32bbaac9d6"},
    "verdict":"pass"
  },
  {
    "id":"profile","attempt":3,"revision":"0b300d90cd29bc7b35213a4fa4e71a439d1de61a",
    "resolution":"Retested the shared picker after reconciling the upstream chat summary.",
    "digest":"87463a0209a4e1d30bac4f00109a9eac324c2b41fd97fa7c14746384a823ffd6",
    "observed":"Unit and browser batches passed with the upstream chat label and the profile tier controls.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-pr-candidate/unit.log","~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/e2e.log","~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/e2e.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/unit.log":"ed8e00555bbbec86517a2500217095a94574f62053bac57cbbada0e52c3579b6",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/e2e.log":"52b49824e1d2e47b9fa2a0f9705c0bc10903c43330b21d603815c7428cbbfad1",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/e2e.log":"c7febb40831399b62af06676ddb624764f765718ccf2f9308c8ebb57e2b5e07a",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/copilot-profile-fusion--tier-selected.png":"cf59e77825f601bbfed5099a9ad48a8599ff9ba6d10f773bcec818b46468d7b3",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/mobile-copilot-profile-fusion--tier-selected.png":"f8ff752eab0fde64dee7b5df217c080fd8d792a99be1bf04c8c8f39722b5ba30"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-pr-candidate/desktop/copilot-profile-fusion--tier-selected.png","simplicity_verdict":"pass","simplicity":"Tier choice remains in the picker.","visual_verdict":"pass","visual":"The selected tier and menu footer fit above the field."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-pr-candidate/phone/mobile-copilot-profile-fusion--tier-selected.png","simplicity_verdict":"pass","simplicity":"The tier remains a direct tap.","visual_verdict":"pass","visual":"The tier control fits in the phone drawer."}
    }
  },
  {
    "id":"routing","attempt":2,"revision":"0b300d90cd29bc7b35213a4fa4e71a439d1de61a",
    "resolution":"Reconciled the live result with the integrated source diff. The profile discovery, Copilot command, ACP adapter, and pin are unchanged; upstream recovery is gated on resume, not a new local task.",
    "digest":"87463a0209a4e1d30bac4f00109a9eac324c2b41fd97fa7c14746384a823ffd6",
    "proof_kind":"hosted",
    "observed":"The earlier live Kandev result remains applicable to the unchanged fresh Copilot launch and routing path. No additional prompt was sent for the upstream UI merge.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-fusion-live/result.json","~/.cache/kdev-control/runs/4fb9af35-pr-candidate/go.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-fusion-live/result.json":"bf5fa8969b36c517f2f4a5dd1d0926c25d26a76131b2bb40c09053a5e042a4e5",
      "~/.cache/kdev-control/runs/4fb9af35-pr-candidate/go.log":"f4693f93194cf2ff93484b0bc4a5185165872903809d8a0f031deb32bbaac9d6"
    },
    "verdict":"pass"
  },
  {
    "id":"launch","attempt":4,"revision":"4984e75a2e14e8c40a860c4c0fef7c5b5dc25d51",
    "resolution":"Fixed the static lint finding, removed credentials from syntax-only help, qualified the Windows npm shim, and separated retained reconstruction from fresh-launch validation.",
    "digest":"e47777779921210712e5965a4a90bb82dc7a1c71228b9afe252009e427b4171b",
    "observed":"Changed-package Go lint reported zero issues. All five focused Go packages passed, including managed token isolation, Windows launcher qualification, retained process reconstruction and replacement validation.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-fixup/go.log","~/.cache/kdev-control/runs/4fb9af35-fixup/lint.log"],
    "sha256":{"~/.cache/kdev-control/runs/4fb9af35-fixup/go.log":"9476878bfceb7fc4b01eca91a51578a293fef855394becac6cb2ebaec1154b91","~/.cache/kdev-control/runs/4fb9af35-fixup/lint.log":"e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"},
    "verdict":"pass"
  },
  {
    "id":"profile","attempt":4,"revision":"4984e75a2e14e8c40a860c4c0fef7c5b5dc25d51",
    "resolution":"Preserved unrelated profile options when Fusion reports none and added causal probe waits in the browser journey.",
    "digest":"e47777779921210712e5965a4a90bb82dc7a1c71228b9afe252009e427b4171b",
    "observed":"110 focused frontend tests, six desktop browser cases and ten phone cases passed. Typecheck and i18n checks passed.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-fixup/unit.log","~/.cache/kdev-control/runs/4fb9af35-fixup/desktop/e2e.log","~/.cache/kdev-control/runs/4fb9af35-fixup/phone/e2e.log"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-fixup/unit.log":"98ade824a92cb83d65bc8ce54f5af1bd5ffb69d5accc38e83582b30a6a7671d4",
      "~/.cache/kdev-control/runs/4fb9af35-fixup/desktop/e2e.log":"6c3a006484603bce6b880a1d618f2bf15d7e76deb1cf7961cac90ab00f1cc26a",
      "~/.cache/kdev-control/runs/4fb9af35-fixup/phone/e2e.log":"5b799352514f61c8be79197a46a09faef834e9a07a11b6c71f4f16df1b260993",
      "~/.cache/kdev-control/runs/4fb9af35-fixup/desktop/copilot-profile-fusion--tier-selected.png":"b0e451094a2ab75e9ab9d20335b5321ed84217704460088ef5a91df985f8096c",
      "~/.cache/kdev-control/runs/4fb9af35-fixup/phone/mobile-copilot-profile-fusion--tier-selected.png":"fe562a1c80ad229acaf4124fd11a05bd937040069625131935feef0047dc1a6d"
    },
    "verdict":"pass",
    "review":{
      "desktop":{"capture":"~/.cache/kdev-control/runs/4fb9af35-fixup/desktop/copilot-profile-fusion--tier-selected.png","simplicity_verdict":"pass","simplicity":"Tier choice remains in the picker.","visual_verdict":"pass","visual":"The selection and help fit in the existing picker."},
      "phone":{"capture":"~/.cache/kdev-control/runs/4fb9af35-fixup/phone/mobile-copilot-profile-fusion--tier-selected.png","simplicity_verdict":"pass","simplicity":"The selected tier remains a direct tap.","visual_verdict":"pass","visual":"The same controls fit in the phone drawer."}
    }
  },
  {
    "id":"routing","attempt":3,"revision":"4984e75a2e14e8c40a860c4c0fef7c5b5dc25d51",
    "resolution":"Confirmed the authorized live launch arguments are unchanged. Retested fresh command construction and verified credential-free syntax help with the same CLI pin.",
    "digest":"e47777779921210712e5965a4a90bb82dc7a1c71228b9afe252009e427b4171b",
    "proof_kind":"hosted",
    "observed":"The prior hosted turn confirmed hydrafusion routing. The remediation changes help discovery and guards, not the valid preset argv or provider protocol. The syntax-only smoke check passed without sending another prompt.",
    "evidence":["~/.cache/kdev-control/runs/4fb9af35-fusion-live/result.json","~/.cache/kdev-control/runs/4fb9af35-fixup/go.log","~/.cache/kdev-control/runs/4fb9af35-fixup/syntax-help.txt"],
    "sha256":{
      "~/.cache/kdev-control/runs/4fb9af35-fusion-live/result.json":"bf5fa8969b36c517f2f4a5dd1d0926c25d26a76131b2bb40c09053a5e042a4e5",
      "~/.cache/kdev-control/runs/4fb9af35-fixup/go.log":"9476878bfceb7fc4b01eca91a51578a293fef855394becac6cb2ebaec1154b91",
      "~/.cache/kdev-control/runs/4fb9af35-fixup/syntax-help.txt":"cf2324eeb62721efc5b93ad7596558e7e5525477cdf3be38a43c43c9c51f1eb1"
    },
    "verdict":"pass"
  }
]
```
