---
id: "01-chat-trigger"
specification_version: 1
title: "Chat model trigger"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001
system_design:
  - ../../specs/ui/system-design/acp-model-configuration-summary.md
acceptance_criteria:
  - AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.4
  - AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.5
  - AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.6
---

# Task 01: Chat model trigger

## Summary

Derive the two label parts during render and style them inside the existing trigger. Extend the existing selector and browser checks before replacing the old behavior.

## In scope

Replace the chat-only changed summary with model and optional muted effort. Shorten OpenCode display names only in the button. Preserve picker and tooltip fidelity.

## Out of scope

Backend, stored values, profile summaries, session titles, message attribution and picker redesign.

## Acceptance

- Render the model and unique current thinking value independently of defaults and provider wording.
- Strip only a valid first spaced connector prefix from OpenCode display names. Keep exact identities in actions.
- Preserve full details, fallback annotations, placeholder, loading state and phone access.

## ASCII UI preview

### UI-01: Task composer, desktop and phone

```text
Before   [icon  GPT-6.3 Astra / medium / 1.1M / Allow All  v]
After    [icon  GPT-6.3 Astra  medium  v]
Phone    [icon  DeepSeek V4.1...  Max  v]
Unknown effort   [icon  Gemini Helium  v]
```

For AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.4, AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.5, AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.6, keep one button and equal typography. Use muted effort after the model. Names and spacing are illustrative. Truncate within the phone button and keep neighboring actions visible. Activate to see the full name and settings. Verify the closed row and open controls at 1280 and 390 CSS pixels.

[Combined preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/model-config-selector.tsx",
    "apps/web/components/task/model-selector.tsx",
    "apps/web/components/model-config-selector.test.tsx",
    "apps/web/components/model-config-selector-chat.test.tsx",
    "apps/web/components/task/model-selector.test.ts",
    "apps/web/e2e/tests/chat/model-selector-error.spec.ts",
    "apps/web/e2e/tests/chat/mobile-model-selector.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-step-proceed.spec.ts"
  ],
  "scenarios": [
    {
      "id": "summary",
      "ac": [
        "AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.4",
        "AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.5"
      ],
      "owner": "01-chat-trigger",
      "setup": "Mock agent with default Medium and changed unrelated settings",
      "action": "Change effort, reorder and remove the option, supply duplicate categories then restore and reload",
      "expected": "Only the current unique effort appears muted at matching size and weight. Missing or ambiguous effort clears and later recovers. No slash separators or unrelated values.",
      "check": "Selector rerender tests and managed desktop and phone checks with computed styles and screenshots",
      "surfaces": [
        "desktop",
        "phone"
      ]
    },
    {
      "id": "connector",
      "ac": [
        "AC-UI-ACP-MODEL-CONFIGURATION-SUMMARY-001.6"
      ],
      "owner": "01-chat-trigger",
      "setup": "OpenCode flat options with matching long model names under two connectors and an internal slash",
      "action": "Inspect closed label, open picker and switch connector. Repeat with another agent and unmatched names",
      "expected": "Only first OpenCode prefix disappears. Full names and distinct submitted IDs survive. Model truncates without losing Max or adjacent actions.",
      "check": "Rendered selector fixture at both widths with callback assertions, screenshots and overflow inspection",
      "surfaces": [
        "desktop",
        "phone"
      ]
    }
  ]
}
```

## Verification

Run the summary and connector checks above during implementation. Capture desktop focus tooltip and phone picker plus closed states. Use controlled options for connector collisions without live credentials. Retain baseline persistence assertions and all-values profile tests. Check changed files and batch browser runs on stable inputs.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/model-config-selector.test.tsx components/model-config-selector-chat.test.tsx components/task/model-selector.test.ts)
(cd apps/web && pnpm exec oxlint components/model-config-selector.tsx components/task/model-selector.tsx components/model-config-selector.test.tsx components/model-config-selector-chat.test.tsx components/task/model-selector.test.ts e2e/tests/chat/{model-selector-error,mobile-model-selector}.spec.ts e2e/tests/workflow/workflow-step-proceed.spec.ts)
(cd apps/web && pnpm e2e:run --host --shards 1 --project chromium tests/chat/model-selector-error.spec.ts tests/workflow/workflow-step-proceed.spec.ts)
(cd apps/web && pnpm e2e:raw --project=mobile-chrome tests/chat/mobile-model-selector.spec.ts)
```

## Files likely touched

- `apps/web/components/model-config-selector.tsx`
- `apps/web/components/task/model-selector.tsx`
- `apps/web/components/model-config-selector.test.tsx`
- `apps/web/components/model-config-selector-chat.test.tsx`
- `apps/web/components/task/model-selector.test.ts`
- `apps/web/e2e/tests/chat/model-selector-error.spec.ts`
- `apps/web/e2e/tests/chat/mobile-model-selector.spec.ts`
- `apps/web/e2e/tests/workflow/workflow-step-proceed.spec.ts`

## Dependencies

None.

## Risks

Two connectors can look identical when collapsed. Switch between matching names and assert the emitted ID and full picker name. Missing categories should produce a model alone. Check narrow widths for clipped effort and displaced actions.

## Parallelism

One order owns both shared selector and chat caller.

## Inputs

Use the linked design and the existing mock agent's thought_level category.

## Results

The initial Vitest run exposed the old labels. The raw browser run lacked local binaries, so the managed runner built the fixtures. Desktop and phone checks used simulated providers.

```json
[
  {
    "id": "summary",
    "attempt": 1,
    "revision": "5292bb9219 + local chat selector changes",
    "digest": "be4f116be0666b37419f4fe59a37afe2decdca645f56e9f0eba4324083bd5a6f",
    "observed": "The old trigger included fast mode and slashes. The updated trigger shows a single muted thinking level including defaults, clears ambiguity and recovers after option replacement. Desktop and mobile Chrome exercised the mock agent.",
    "evidence": [
      "/root/.cache/kdev-control/runs/chat-58920/green.txt",
      "/root/.cache/kdev-control/runs/chat-58920/preview-log.txt",
      "/root/.cache/kdev-control/runs/chat-58920/red.txt",
      "/root/.cache/kdev-control/runs/chat-58920/managed.txt",
      "/root/.cache/kdev-control/runs/chat-58920/mobile.txt",
      "/root/.cache/kdev-control/runs/chat-58920/summarytooltip.png",
      "/root/.cache/kdev-control/runs/chat-58920/summaryphoneopen.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/chat-58920/green.txt": "f621e094f82c1fdc814b641bae4987ff9a80a2446f8504ce5c95ebb1b6afb7bf",
      "/root/.cache/kdev-control/runs/chat-58920/preview-log.txt": "61becae8932c076fbac2598d1261283d79aec43ec1b878d1960fffe42b0ebd06",
      "/root/.cache/kdev-control/runs/chat-58920/red.txt": "b5448898e5a3d3eb0a7b288745cbcc241614f9f49de07b3d7d00c6a8f1dc3767",
      "/root/.cache/kdev-control/runs/chat-58920/managed.txt": "157dcc6e2904426233b8fc05aac6b458da6d3814111ec9f21eb422b1f589acf7",
      "/root/.cache/kdev-control/runs/chat-58920/mobile.txt": "c635fe7ca50c4311813583472273bb3e456ff46ca14a9ba2dafe27bbb563143a",
      "/root/.cache/kdev-control/runs/chat-58920/summarytooltip.png": "05cb9485e90f2bb16998b1386314d5439e7c800c4fbc12719c890140bbf50183",
      "/root/.cache/kdev-control/runs/chat-58920/summaryphoneopen.png": "dacbe258faf9e6b1cc263e7740d4ab9ca77eb59fea8538aaa72ebf3bbd68743f",
      "/root/.cache/kdev-control/runs/chat-58920/summarydesktop.png": "ea83c7c154689b8c365e556dc3edbb9509ab7e770eecd4e1b5b3a87d875f8d36",
      "/root/.cache/kdev-control/runs/chat-58920/summaryphone.png": "650f80e28cde084b34b646c9109f19868b7996ec5ea537ffff980725935a9d4a"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/chat-58920/summarydesktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same button opens the full model settings. Focus reveals all values.",
        "visual_verdict": "pass",
        "visual": "Muted effort shares the model baseline, size and weight. The chevron remains visible."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/chat-58920/summaryphone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same button opens the full picker by touch.",
        "visual_verdict": "pass",
        "visual": "Muted effort shares the model baseline, size and weight. The chevron remains visible."
      }
    }
  },
  {
    "id": "connector",
    "attempt": 1,
    "revision": "5292bb9219 + local chat selector changes",
    "digest": "be4f116be0666b37419f4fe59a37afe2decdca645f56e9f0eba4324083bd5a6f",
    "observed": "The old trigger retained the connector. The updated isolated selector retained the internal slash and submitted Other on both click and touch. The shared picker kept both qualified names.",
    "evidence": [
      "/root/.cache/kdev-control/runs/chat-58920/green.txt",
      "/root/.cache/kdev-control/runs/chat-58920/preview-log.txt",
      "/root/.cache/kdev-control/runs/chat-58920/red.txt",
      "/root/.cache/kdev-control/runs/chat-58920/connectortooltip.png",
      "/root/.cache/kdev-control/runs/chat-58920/connectorphoneopen.png"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/chat-58920/green.txt": "f621e094f82c1fdc814b641bae4987ff9a80a2446f8504ce5c95ebb1b6afb7bf",
      "/root/.cache/kdev-control/runs/chat-58920/preview-log.txt": "61becae8932c076fbac2598d1261283d79aec43ec1b878d1960fffe42b0ebd06",
      "/root/.cache/kdev-control/runs/chat-58920/red.txt": "b5448898e5a3d3eb0a7b288745cbcc241614f9f49de07b3d7d00c6a8f1dc3767",
      "/root/.cache/kdev-control/runs/chat-58920/connectortooltip.png": "4eb516f74827ca936417a6fc0ed77534e23afacc97791244aa38678ffc022360",
      "/root/.cache/kdev-control/runs/chat-58920/connectorphoneopen.png": "e35608240836ce0e53a090e6896400ec40a29fb850679fadaf3b5f4513c18d8b",
      "/root/.cache/kdev-control/runs/chat-58920/connectordesktop.png": "a5cd3c79770edb088e55268f5c2443c277c7020c114e3c3585c4af7ad353dddb",
      "/root/.cache/kdev-control/runs/chat-58920/connectorphone.png": "f8449330bb2b0bc606e018a55a7aa642641edbedcdcabb7f5cae66759f743e00"
    },
    "verdict": "pass",
    "review": {
      "desktop": {
        "capture": "/root/.cache/kdev-control/runs/chat-58920/connectordesktop.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same button opens the full model settings. Focus reveals all values.",
        "visual_verdict": "pass",
        "visual": "Muted effort shares the model baseline, size and weight. The chevron remains visible."
      },
      "phone": {
        "capture": "/root/.cache/kdev-control/runs/chat-58920/connectorphone.png",
        "simplicity_verdict": "pass",
        "simplicity": "The same button opens the full picker by touch.",
        "visual_verdict": "pass",
        "visual": "The model truncates independently and Max remains readable."
      }
    }
  }
]
```
