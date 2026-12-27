---
id: "01-container-profile-selection"
specification_version: 1
title: "Select compatible container agent profiles"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
acceptance_criteria:
  - AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1
  - AC-AGENTS-REMOTE-AUTH-ADMISSION-002.2
  - AC-AGENTS-REMOTE-AUTH-ADMISSION-002.3
requirements:
  - REQ-AGENTS-REMOTE-AUTH-ADMISSION-002
system_design:
  - ../../specs/agents/system-design/remote-auth-admission.md
---

# Task 01: Select compatible container agent profiles

## Summary

With Local Docker and no executor methods, the current helper returned `no-spec` for dynamic and `no-creds` for a configured Codex profile. It looks up the synthetic family and ignores profile environment entries. Boot hydration currently restores creation time only.

## In scope

Agents owns method declarations. Extend AgentProfileOption with minimal binding metadata and enabled route IDs. Share projection between toAgentProfileOption and hydrateSelectorProfileOptions, preserving revision and sort rules. Pass the scoped inventory through every isAgentConfiguredOnExecutor caller, including Quick Chat defaults, disabled reasons and submit checks. Resolve dynamic IDs before family lookup. Check all enabled targets separately, rejecting empty sets, invalid targets and conflicting bindings before any positive route. Preserve loading and feature gates.

| Family and executor | Evidence | Expected |
| --- | --- | --- |
| Claude OAuth or Codex key on managed Docker | Catalog env key, unit and mock Codex browser | Profile alone qualifies, unrelated key fails |
| Dynamic on remote | Mixed candidate unit and Docker fallback | All enabled concrete targets qualify independently |
| Local, file, methods-less or plugin-owned | Existing compatibility controls | Preserve existing routes and reject malformed managed selections |

## Out of scope

No new credential transport, provider authentication, routing policy, layout or copy. No new executor types or real-provider parity claims.

## Acceptance

- Fresh load and refresh produce the same choices without exposing credential values.
- All consumers reject conflicting or incomplete routes and recover after correction.
- A selected dynamic route switches mock accounts without losing workspace changes.

## ASCII UI preview

UI-01 covers AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1 through .3. Create task, expanded agent list on desktop and phone.

```text
Before                    Eligible / restored       Conflict (all blocked)
Local Docker              Local Docker              Local Docker
  No compatible profiles    First                     No compatible profiles
                            Second
                            Two accounts
                          [Create task]
```

Only membership changes. Labels and order illustrate seed data. Keep existing list scrolling, phone sheet and primary action. Session selection also filters. Handoff and Quick Chat keep their existing disabled states. Verify UI-01 in the Docker scenario.

[Full preview](plan.md#ascii-ui-preview)

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/e2e/tests/chat/quick-chat-helpers.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/helpers/layout-assertions.ts",
    "apps/web/e2e/helpers/docker.ts",
    "apps/web/e2e/pages/kanban-page.ts",
    "apps/web/e2e/pages/mobile-kanban-page.ts",
    "apps/web/e2e/fixtures/docker-probe.ts",
    "apps/web/lib/api/domains/agent-profile-normalize.ts",
    "apps/web/lib/ws/handlers/agents.ts",
    "apps/web/lib/state/slices/settings/settings-slice.ts",
    "apps/web/components/task-create-dialog-computed.test.ts",
    "apps/web/components/task/handoff-profile-menu-items.test.ts",
    "apps/web/lib/state/slices/settings/types.test.ts",
    "apps/web/lib/state/hydration/hydrator.test.ts",
    "apps/web/hooks/domains/kanban/use-change-workflow.test.ts",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/helpers/session.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/lib/agent-executor-compat.ts",
    "apps/web/lib/agent-executor-compat.test.ts",
    "apps/web/lib/state/slices/settings/types.ts",
    "apps/web/lib/settings/agent-profile-selector-order.ts",
    "apps/web/lib/settings/agent-profile-selector-order.test.ts",
    "apps/web/lib/state/hydration/hydrator.ts",
    "apps/web/lib/state/hydration/default-state-merges.ts",
    "apps/web/components/task-create-dialog-computed.ts",
    "apps/web/components/task/handoff-profile-menu-items.tsx",
    "apps/web/components/quick-chat/use-quick-chat-environment.ts",
    "apps/web/hooks/domains/session/use-compatible-agent-profiles.ts",
    "apps/web/e2e/tests/docker/dynamic-profile-accounts.spec.ts",
    "apps/web/e2e/fixtures/docker-test-base.ts",
    "apps/web/e2e/helpers/api-client.ts"
  ],
  "scenarios": [
    {
      "id": "container-profile-selection-boundary",
      "owner": "01-container-profile-selection",
      "ac": [
        "AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1",
        "AC-AGENTS-REMOTE-AUTH-ADMISSION-002.2",
        "AC-AGENTS-REMOTE-AUTH-ADMISSION-002.3"
      ],
      "setup": "Seed remote methods, profile-only literal and secret, same and different method bindings, malformed config and mixed enabled routes.",
      "action": "Add \u201caccepts profile credentials and checks every enabled candidate\u201d to agent-executor-compat.test.ts. Compare hydrated and live options, remove one candidate, disable its route, then disable routing.",
      "expected": "The predicate accepts matching keys, rejects conflicts even alongside a file, and excludes missing, nested, disabled and empty targets. Disabled routes do not veto a valid sibling.",
      "check": "Run both Vitest files below. Assert boot and update equality, no literal retention, and existing local and plugin controls.",
      "cadence": "early",
      "risk": "high",
      "surfaces": []
    },
    {
      "id": "container-profile-selection-docker",
      "owner": "01-container-profile-selection",
      "ac": [
        "AC-AGENTS-REMOTE-AUTH-ADMISSION-002.1",
        "AC-AGENTS-REMOTE-AUTH-ADMISSION-002.2",
        "AC-AGENTS-REMOTE-AUTH-ADMISSION-002.3"
      ],
      "setup": "Enable dynamic routing with mock codex-acp, mock-fast and mock-smart using distinct synthetic OPENAI_API_KEY secrets. Seed Local Docker without auth and a conflicting variant.",
      "action": "Reload and select Docker in Create task. Compare session, handoff and Quick Chat availability. Switch to conflict and back. Launch Two accounts, write a sentinel, send /e2e:dynamic-fallback-delivery.",
      "expected": "Both concrete choices and Two accounts return after correction. The successor answers once in the same container with its own account and intact sentinel.",
      "check": "Run the containers spec below. Check distinct mock account markers by boolean equality inside the fixture without emitting keys. Read back container ID, sentinel and reply after reload. Capture UI-01 at 1280x800 and 390x844 for eligible, conflict and restored states. Review keyboard, touch, clipping, focus and scroll against the repository UI review.",
      "cadence": "focused",
      "risk": "standard",
      "surfaces": [
        "desktop/eligible",
        "desktop/conflict",
        "desktop/restored",
        "phone/eligible",
        "phone/conflict",
        "phone/restored"
      ]
    }
  ]
}
```

## Verification

A file match could hide a conflict or stale boot data could re-enable an invalid candidate. Test both before launch. Run the boundary regression first and retain its failing assertion and passing rerun. Use a Docker host with Chromium and reachable fixture networking. Skips leave the order open. Retain sanitized output and observations for each scenario.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run lib/agent-executor-compat.test.ts lib/settings/agent-profile-selector-order.test.ts)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:raw --project=containers tests/docker/dynamic-profile-accounts.spec.ts)
git diff --check
```

## Files likely touched

- `apps/web/lib/agent-executor-compat.ts`
- `apps/web/lib/agent-executor-compat.test.ts`
- `apps/web/lib/state/slices/settings/types.ts`
- `apps/web/lib/settings/agent-profile-selector-order.ts`
- `apps/web/lib/settings/agent-profile-selector-order.test.ts`
- `apps/web/lib/state/hydration/hydrator.ts`
- `apps/web/lib/state/hydration/default-state-merges.ts`
- `apps/web/components/task-create-dialog-computed.ts`
- `apps/web/components/task/handoff-profile-menu-items.tsx`
- `apps/web/components/quick-chat/use-quick-chat-environment.ts`
- `apps/web/hooks/domains/session/use-compatible-agent-profiles.ts`
- `apps/web/e2e/tests/docker/dynamic-profile-accounts.spec.ts`
- `apps/web/e2e/fixtures/docker-test-base.ts`
- `apps/web/e2e/helpers/api-client.ts`

## Dependencies

None.

## Risks

A file match could hide a conflict or stale boot data could re-enable an invalid candidate. Test both before launch.

## Parallelism

Sequential.

## Inputs

[AGENTS-REMOTE-AUTH-ADMISSION-002](../../specs/agents/requirements/remote-auth-admission.md) and the linked design. Use the existing fixtures listed in Scenarios.

## Resume

```json
{
  "progress": "Updated selectors, hydration, credentials, dynamic candidate checks and Docker account coverage.",
  "files": "See Scenarios inputs and git diff for this order.",
  "evidence": "Vitest initially rejected a configured profile and lacked boot evidence. A subsequent regression exposed missing boot kind. All 141 tests in seven focused suites now pass including boot, live update, conflict and disabled route coverage. Typecheck and web build passed. Real Docker and Chromium with mock accounts. Verified session, handoff and Quick Chat availability. Fallback retained the container and uncommitted sentinel, switched accounts and produced one reply after reload.",
  "remaining": "No implementation work remaining.",
  "next": "Hosted checks and review for the updated PR."
}
```

## Results

```json
[
  {
    "id": "container-profile-selection-boundary",
    "attempt": 1,
    "revision": "27b524f6603d52a85a460ad5ed0b9e2627ca63c1 + working tree",
    "digest": "301c5b2efe06dc2c6d9e515b648e7775efa54a1a4c948d46de296fd8c25335ef",
    "observed": "Vitest initially rejected a configured profile and lacked boot evidence. A subsequent regression exposed missing boot kind. All 141 tests in seven focused suites now pass including boot, live update, conflict and disabled route coverage. Typecheck and web build passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6299/red",
      "/root/.cache/kdev-control/runs/k6299/boot-red",
      "/root/.cache/kdev-control/runs/k6299/focused",
      "/root/.cache/kdev-control/runs/k6299/types",
      "/root/.cache/kdev-control/runs/k6299/web-build-final"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6299/red": "375c2117a951f5994a27fbbfd0450e8c1d4da4fec171a7eb6f45890cba025aa6",
      "/root/.cache/kdev-control/runs/k6299/boot-red": "bcaf7384ccea755faea29c59cf34fc47ef860ab7adab979f7089286e3cea936c",
      "/root/.cache/kdev-control/runs/k6299/focused": "23674c554de211a623ad8b933691be824ae44aadb215b6a7d6a289e8babcfed7",
      "/root/.cache/kdev-control/runs/k6299/types": "8c3f15326ab4eaec7f902f6733bf499d40951f7dfce2ef7a198552d929c9427a",
      "/root/.cache/kdev-control/runs/k6299/web-build-final": "6dcda7456f45b0c81b8c5a130675fac8da29d55912cbe77ff18d7ff172294172"
    },
    "verdict": "pass"
  },
  {
    "id": "container-profile-selection-boundary",
    "attempt": 2,
    "resolution": "Reran all seven suites and typecheck after changing browser form setup and button readiness.",
    "revision": "27b524f6603d52a85a460ad5ed0b9e2627ca63c1 + working tree",
    "digest": "e6691ac6008e90bda486ef8af5c89fedf00261ddce71b2fb07a54d4343bc9b12",
    "observed": "Vitest initially rejected a configured profile and lacked boot evidence. A subsequent regression exposed missing boot kind. All 141 tests in seven focused suites now pass including boot, live update, conflict and disabled route coverage. Typecheck and web build passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6299/red",
      "/root/.cache/kdev-control/runs/k6299/boot-red",
      "/root/.cache/kdev-control/runs/k6299/focused",
      "/root/.cache/kdev-control/runs/k6299/typecheck-final",
      "/root/.cache/kdev-control/runs/k6299/web-build-final",
      "/root/.cache/kdev-control/runs/k6299/browser-1"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6299/red": "375c2117a951f5994a27fbbfd0450e8c1d4da4fec171a7eb6f45890cba025aa6",
      "/root/.cache/kdev-control/runs/k6299/boot-red": "bcaf7384ccea755faea29c59cf34fc47ef860ab7adab979f7089286e3cea936c",
      "/root/.cache/kdev-control/runs/k6299/focused": "e37c64c6be5c9d56f259ffa6b1de3e6bded40854d171205ac773713e8070bde2",
      "/root/.cache/kdev-control/runs/k6299/typecheck-final": "8c3f15326ab4eaec7f902f6733bf499d40951f7dfce2ef7a198552d929c9427a",
      "/root/.cache/kdev-control/runs/k6299/web-build-final": "6dcda7456f45b0c81b8c5a130675fac8da29d55912cbe77ff18d7ff172294172",
      "/root/.cache/kdev-control/runs/k6299/browser-1": "3799bfb5bd974f980ce2f768c2d538dd7a8de3e92def6d1017c8dc4b80d72667"
    },
    "verdict": "pass"
  },
  {
    "id": "container-profile-selection-docker",
    "attempt": 1,
    "revision": "27b524f6603d52a85a460ad5ed0b9e2627ca63c1 + working tree",
    "digest": "e6691ac6008e90bda486ef8af5c89fedf00261ddce71b2fb07a54d4343bc9b12",
    "observed": "Real Docker and Chromium with mock accounts. Verified session, handoff and Quick Chat availability. Fallback retained the container and uncommitted sentinel, switched accounts and produced one reply after reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6299/docker-summary"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6299/docker-summary": "79974830c22fd1eb3fe09ad2ced43be8ef943da57295447a1a103a885c23e50c",
      "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-eligible.png": "54724fc8a53043dea96d4985076647c9d3ad825a9da8a2f5bebcfb23c1353ddb",
      "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-conflict.png": "1e87638eef18b1ba28b3d24b3dfa3612380b9d442f63c38c89a6b26f42f20c15",
      "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-restored.png": "16cc8c2a94a9b59411e0cb6ddb71fa2c3cbf514989d2396aa2797b2850cb391c",
      "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-eligible.png": "fb6932d50275ffdc4746bfaaa8863f593b41610056aaa80836a66548d9c48cad",
      "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-conflict.png": "b6a6dc242ce1094bc72234320bec53a069ba11bd0c5749fd5a7933b27939ecaa",
      "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-restored.png": "c1bc4ebe41bf4634b2bab2075c040ceab1eff0a839f671ad32f5412553d5d74c"
    },
    "verdict": "pass",
    "review": {
      "desktop/eligible": {
        "capture": "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both account names and Two accounts are visible in one menu.",
        "visual_verdict": "pass",
        "visual": "Focus outline and checkmark are clear. List fits below search with Start task still visible alongside."
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "First fixture account remains selected while Second and Two accounts are hidden.",
        "visual_verdict": "pass",
        "visual": "Focus outline and checkmark are clear. List fits below search with Start task still visible alongside."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Second and Two accounts return without disturbing the first selection.",
        "visual_verdict": "pass",
        "visual": "Focus outline and checkmark are clear. List fits below search with Start task still visible alongside."
      },
      "phone/eligible": {
        "capture": "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both account names and Two accounts are visible in one menu.",
        "visual_verdict": "pass",
        "visual": "Stacked 390px view keeps the selected label and focus ring intact. Rows fit above the actions without horizontal clipping."
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "First fixture account remains selected while Second and Two accounts are hidden.",
        "visual_verdict": "pass",
        "visual": "Stacked 390px view keeps the selected label and focus ring intact. Rows fit above the actions without horizontal clipping."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/k6299/docker-3/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Second and Two accounts return without disturbing the first selection.",
        "visual_verdict": "pass",
        "visual": "Stacked 390px view keeps the selected label and focus ring intact. Rows fit above the actions without horizontal clipping."
      }
    }
  },
  {
    "id": "container-profile-selection-boundary",
    "attempt": 3,
    "revision": "18d5d836c07c337ed33a8e3cc877d55146ad043e + working tree",
    "digest": "3f5dd73ceaf033ee41b190f712bb3db5642261856b37159b34ed4247ef076e43",
    "resolution": "Addressed PR review feedback and reran affected verification.",
    "observed": "Focused web tests and typecheck pass. A newer profile revision updates the enabled flag alongside credential evidence.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6299/pr-6305/web",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/types",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/web-build"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6299/pr-6305/web": "35c5a162b735c28ce5ecee7b8570ec89a198ad24e3ec116ed6037df08a103893",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/types": "8c3f15326ab4eaec7f902f6733bf499d40951f7dfce2ef7a198552d929c9427a",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/web-build": "f9a26d39146261916bed4ea6ab4ec56038402b9997e5b35d6b0f4f746eb60ba1"
    },
    "verdict": "pass"
  },
  {
    "id": "container-profile-selection-docker",
    "attempt": 2,
    "revision": "18d5d836c07c337ed33a8e3cc877d55146ad043e + working tree",
    "digest": "3f5dd73ceaf033ee41b190f712bb3db5642261856b37159b34ed4247ef076e43",
    "resolution": "Addressed PR review feedback and reran affected verification.",
    "observed": "The Docker fallback test passed against the revised source, including the correlated message acknowledgment, preservation of the uncommitted file and one reply after reload.",
    "evidence": [
      "/root/.cache/kdev-control/runs/k6299/pr-6305/docker-summary"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/k6299/pr-6305/docker-summary": "30004f69521feb4e860ded563b335be32342049b8220d2fad2d103db6737c302",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-eligible.png": "54724fc8a53043dea96d4985076647c9d3ad825a9da8a2f5bebcfb23c1353ddb",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-conflict.png": "15ab8c895fb72e734d54276521bb6ba4aad2851f0523e0c73bf73c561827884f",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-restored.png": "2f323543a5a0d9a1f9bb3ace25ec7ac32f46229d9c10558271e6dd10681830ab",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-eligible.png": "fb6932d50275ffdc4746bfaaa8863f593b41610056aaa80836a66548d9c48cad",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-conflict.png": "514de6096bc504277a4930e59d62dc1c649bcd4b37e5ce9b90191013b8184f1d",
      "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-restored.png": "72d52dca29ededb357facf0ac5014310f4cef851b29874fb2ac81ae94453b33f"
    },
    "verdict": "pass",
    "review": {
      "desktop/eligible": {
        "capture": "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both account names and Two accounts are visible in one menu.",
        "visual_verdict": "pass",
        "visual": "Focus outline and checkmark are clear. List fits below search with Start task still visible alongside."
      },
      "desktop/conflict": {
        "capture": "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "First fixture account remains selected while Second and Two accounts are hidden.",
        "visual_verdict": "pass",
        "visual": "Focus outline and checkmark are clear. List fits below search with Start task still visible alongside."
      },
      "desktop/restored": {
        "capture": "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/desktop-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Second and Two accounts return without disturbing the first selection.",
        "visual_verdict": "pass",
        "visual": "Focus outline and checkmark are clear. List fits below search with Start task still visible alongside."
      },
      "phone/eligible": {
        "capture": "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-eligible.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both account names and Two accounts are visible in one menu.",
        "visual_verdict": "pass",
        "visual": "Stacked 390px view keeps the selected label and focus ring intact. Rows fit above the actions without horizontal clipping."
      },
      "phone/conflict": {
        "capture": "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-conflict.png",
        "simplicity_verdict": "pass",
        "simplicity": "First fixture account remains selected while Second and Two accounts are hidden.",
        "visual_verdict": "pass",
        "visual": "Stacked 390px view keeps the selected label and focus ring intact. Rows fit above the actions without horizontal clipping."
      },
      "phone/restored": {
        "capture": "/root/.cache/kdev-control/runs/k6299/pr-6305/browser/docker-dynamic-profile-acc-62582-s-within-the-same-container-containers/phone-restored.png",
        "simplicity_verdict": "pass",
        "simplicity": "Second and Two accounts return without disturbing the first selection.",
        "visual_verdict": "pass",
        "visual": "Stacked 390px view keeps the selected label and focus ring intact. Rows fit above the actions without horizontal clipping."
      }
    }
  }
]
```
