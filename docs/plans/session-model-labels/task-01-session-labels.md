---
id: "01-session-labels"
specification_version: 1
title: "Compose session labels"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SESSION-MODEL-LABELS-001
acceptance_criteria:
  - AC-UI-SESSION-MODEL-LABELS-001.1
  - AC-UI-SESSION-MODEL-LABELS-001.2
  - AC-UI-SESSION-MODEL-LABELS-001.3
system_design:
  - ../../specs/ui/system-design/session-model-labels.md
---

# Task 01: Compose session labels

## Summary

Show the selected model beside a session's purpose. Keep display logic separate
from editable values and teach spawning agents to omit the model.

## In scope

Extend the title resolver tests first and share navigation formatting across
full task, preview and mobile. Check Dockview title synchronization, both
rename initial values and the spawn tool description and prompt.

## Out of scope

Session lifecycle, message chips, persistence changes and new picker controls.

## Acceptance

- Render the correct model per session and recover from missing options.
- Replace a recognized prefix once without persisting derived text.
- Give agents purpose-only guidance while accepting existing names.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-UI-SESSION-MODEL-LABELS-001.1
and AC-UI-SESSION-MODEL-LABELS-001.2

```text
Desktop task and preview tabs
[2 Opus 5.6 · Mobile UX alternatives]
[2 Sonnet 5.6 · Mobile UX alternatives]

Phone active session and Sessions drawer
[Sonnet 5.6 · Mobile UX... v]
| 2 Sonnet 5.6 · Mobile... Running |
```

Keep status visible and preserve the full accessible name on clipped labels.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/session-tab-title.ts",
    "apps/web/components/task/use-named-session-titles.ts",
    "apps/web/components/task/chat/messages/sender-task-badge.test.tsx",
    "apps/web/components/task/preview-session-tabs.test.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.test.tsx",
    "apps/web/components/task/dockview-shared.test.tsx",
    "apps/web/components/task/session-tab-title.test.ts",
    "apps/web/components/task/session-reopen-menu.tsx",
    "apps/web/components/task/session-reopen-menu.test.tsx",
    "apps/web/components/task/session-tab.tsx",
    "apps/web/components/task/preview-session-tabs.tsx",
    "apps/web/components/session-tabs.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.tsx",
    "apps/web/components/task/dockview-shared.tsx",
    "apps/web/components/task/dockview-panel-content.tsx",
    "apps/web/components/task/task-chat-panel.tsx",
    "apps/web/components/task/use-session-rename.ts",
    "apps/web/hooks/domains/session/use-sender-task-badge-model.ts",
    "apps/web/e2e/tests/session/session-tab-rename.spec.ts",
    "apps/web/e2e/tests/kanban/preview-session-tabs.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-unicode-name.spec.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/handlers/spawn_session_test.go",
    "apps/backend/internal/mcp/server/spawn_session_tool_test.go",
    "apps/backend/internal/sysprompt/mcp_discovery_test.go",
    "apps/backend/config/prompts/kandev-context.md"
  ],
  "scenarios": [
    {
      "id": "resolve",
      "ac": [
        "AC-UI-SESSION-MODEL-LABELS-001.1",
        "AC-UI-SESSION-MODEL-LABELS-001.2"
      ],
      "owner": "01-session-labels",
      "setup": "Use Opus 5.6 · Mobile UX alternatives with no options and a stale profile",
      "action": "Hydrate Sonnet 5.6, vary config and active models, remove old option and repeat with unknown prefixes, empty names and extra separators",
      "expected": "Summary metadata supplies the model only for named sessions when no live entry exists. Live store wins. Unknown old prefixes, unnamed fallbacks and custom-first sender attribution stay intact.",
      "check": "Vitest title assertions",
      "surfaces": []
    },
    {
      "id": "switch",
      "ac": [
        "AC-UI-SESSION-MODEL-LABELS-001.1",
        "AC-UI-SESSION-MODEL-LABELS-001.2"
      ],
      "owner": "01-session-labels",
      "setup": "Open two mock sessions with one named using a known model prefix",
      "action": "Switch that model, open and cancel rename, reload and inspect preview, then rename from preview and reopen task",
      "expected": "Only the selected tab changes model including after reload; an unopened named session uses persisted model metadata in task and preview tabs and the reopen menu.",
      "check": "Chromium tab and preview assertions, persisted summary metadata for an unselected sibling, websocket payload, reload and screenshots",
      "surfaces": [
        "desktop/switched",
        "desktop/rename",
        "desktop/reloaded",
        "desktop/preview",
        "desktop/reopen"
      ]
    },
    {
      "id": "phone",
      "ac": [
        "AC-UI-SESSION-MODEL-LABELS-001.1",
        "AC-UI-SESSION-MODEL-LABELS-001.2"
      ],
      "owner": "01-session-labels",
      "setup": "Open two sessions including a long Unicode label with a recognized prefix at 360px",
      "action": "Switch model then open Sessions, select sibling and return",
      "expected": "Active trigger and row agree, Unicode suffix accessible, no overflow or hidden status",
      "check": "mobile-chrome picker assertions and screenshots",
      "surfaces": [
        "phone/active",
        "phone/drawer"
      ]
    },
    {
      "id": "guidance",
      "ac": [
        "AC-UI-SESSION-MODEL-LABELS-001.3"
      ],
      "owner": "01-session-labels",
      "setup": "Load spawn tool schema and compact prompt",
      "action": "Inspect name instructions and exercise existing named spawn",
      "expected": "Both describe purpose-only names and supplied names remain accepted",
      "check": "Go schema and prompt-budget tests, prompt inspection and named launch regression",
      "surfaces": []
    }
  ]
}
```

## Verification

The highest risk is writing a composed title back as the session name. Capture
the actual rename payload and verify after reload. Save screenshots for each
listed surface and compare with the preview. Record focused output for the
formatter and guidance checks. Inspect the compact spawn line for consistency.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/session-tab-title.test.ts components/task/preview-session-tabs.test.tsx components/task/mobile/mobile-sessions-section.test.tsx components/task/dockview-shared.test.tsx components/task/chat/messages/sender-task-badge.test.tsx components/task/session-reopen-menu.test.tsx)
(cd apps/web && pnpm exec oxlint components/task/session-tab-title.ts components/task/session-tab-title.test.ts components/task/preview-session-tabs.test.tsx components/task/mobile/mobile-sessions-section.test.tsx components/task/session-reopen-menu.tsx components/task/session-reopen-menu.test.tsx components/task/dockview-shared.tsx components/task/dockview-panel-content.tsx components/task/task-chat-panel.tsx e2e/tests/session/session-tab-rename.spec.ts)
(cd apps/web && pnpm run typecheck)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/mcp/server ./internal/mcp/handlers -run 'Test(Handle)?SpawnSession')
(cd apps/backend && go test -trimpath -tags fts5 ./internal/sysprompt -run 'TestKandevContextTemplate_IsCompactEnoughForEveryTask|TestKandevContext_RenderedSizesDeliverRecordedCompaction')
rg 'spawn_session_kandev' apps/backend/config/prompts/kandev-context.md
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project chromium tests/session/session-tab-rename.spec.ts tests/kanban/preview-session-tabs.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/session/mobile-session-unicode-name.spec.ts
git diff --check
```

## Files likely touched

See scenario inputs. Focus edits on the title helper, task and preview tabs,
mobile sessions section, MCP tool and prompt, and their targeted tests.

## Dependencies

None.

## Risks

A preview with unloaded model state may show a stale profile. Verify saved
name fallback before model data arrives. Preserve sender labels independently.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/ui/requirements/session-model-labels.md) and
[design](../../specs/ui/system-design/session-model-labels.md), existing mock
agent fixtures and rename tests.

## Results

```json
[
  {
    "id": "resolve",
    "attempt": 1,
    "revision": "893ffb59076d + working tree",
    "digest": "unrecorded-before-fix",
    "observed": "Vitest initially showed the saved name without the live model in both new cases.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-red"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-red": "ed93b2e3e7f15dc6a148b1b09b7688e833144eef2c327918569887420d2508e7"
    }
  },
  {
    "id": "resolve",
    "attempt": 2,
    "revision": "893ffb59076d + working tree",
    "digest": "unrecorded-before-fix",
    "observed": "The preview fixture lacked the model slices.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-unit"
    ],
    "verdict": "fail",
    "resolution": "Added live title composition and exercised the preview.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-unit": "21b960fab4cfac4d5eef59901294fc16fbf683f018a429d1d803ffa3b01e34e7"
    }
  },
  {
    "id": "resolve",
    "attempt": 3,
    "revision": "893ffb59076d + working tree",
    "digest": "46b8c5308285ca47cd745edc25db0d68189356fbcd29b767ea274b3ec3ad087a",
    "observed": "79 focused tests passed including title fallback, prefix handling, Unicode and custom-first sender attribution. Type check passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/tests.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/types.log"
    ],
    "verdict": "pass",
    "resolution": "Supplied empty model slices in the preview fixture and verified fallback.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/tests.log": "e3d8472101eb48bc1a23a2038156b84ff61932e2c898275cb5737fd0d0808d75",
      "~/.cache/kdev-control/runs/session-labels-fd549329/types.log": "f0763481044d25481100f29efd0dd062e49efe08593640a29e295d2aae191b24"
    }
  },
  {
    "id": "guidance",
    "attempt": 1,
    "revision": "893ffb59076d + working tree",
    "digest": "unrecorded-before-fix",
    "observed": "Tool description omitted prefix guidance.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-go-red"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-go-red": "b0e449c8a099e74145948882d63528e8a9c4cb8c452fd605a018d11c89341b0a"
    }
  },
  {
    "id": "guidance",
    "attempt": 2,
    "revision": "893ffb59076d + working tree",
    "digest": "46b8c5308285ca47cd745edc25db0d68189356fbcd29b767ea274b3ec3ad087a",
    "observed": "Go tests for the server and handlers passed. The compact prompt and tool parameter request a purpose without a model prefix.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/go.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/prompt"
    ],
    "verdict": "pass",
    "resolution": "Updated both instructions and retained existing named launch behavior.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/go.log": "af009bc47b53bbafc1acc4be8599849ae0adf8324b2b61975aef6426b7399240",
      "~/.cache/kdev-control/runs/session-labels-fd549329/prompt": "0a9130c7aeb8d7acdf9402ccba6b606e8cdf608ab2ae16d62fe972d197fcfb7e"
    }
  },
  {
    "id": "switch",
    "attempt": 1,
    "revision": "893ffb59076d + working tree",
    "digest": "unrecorded-before-fix",
    "observed": "The browser assertions passed, but the narrow preview showed only a few letters of the purpose.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-e",
      "~/.cache/kdev-control/runs/session-labels-fd549329/preview-before.png"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-e": "b6e8be694555a8f2f20f457590175f5bd799a44a6a595af4f0c160030db8b472",
      "~/.cache/kdev-control/runs/session-labels-fd549329/preview-before.png": "59041196ebdf2308e47f27c44d2871b42267b955acb22d073e21128efbd6ac89"
    }
  },
  {
    "id": "phone",
    "attempt": 1,
    "revision": "893ffb59076d + working tree",
    "digest": "unrecorded-before-fix",
    "observed": "Touch assertions passed. The first active capture included the dismissing model picker.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-m",
      "~/.cache/kdev-control/runs/session-labels-fd549329/active-before.png"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/sml-m": "285824a6eaf91cc6d1502b8c2dd783b3b1d8406586c3a31e37694bb960bd96ec",
      "~/.cache/kdev-control/runs/session-labels-fd549329/active-before.png": "5ca22ed89ed57874d2209806d6da713a05a9d486e1b3148d9d3c9a36cfb7bb57"
    }
  },
  {
    "id": "switch",
    "attempt": 2,
    "revision": "893ffb59076d + working tree",
    "digest": "46b8c5308285ca47cd745edc25db0d68189356fbcd29b767ea274b3ec3ad087a",
    "observed": "Chromium verified a live change, untouched sibling, original rename input, no rename on cancel or reload, and the explicit preview edit after reopening.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/desktop.log"
    ],
    "verdict": "pass",
    "resolution": "Used the existing wide tab option for named previews.",
    "review": {
      "desktop/switched": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png",
        "simplicity_verdict": "pass",
        "simplicity": "The model picker updates the tab directly.",
        "visual_verdict": "pass",
        "visual": "The new model leads the purpose alongside the separate sibling."
      },
      "desktop/rename": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png",
        "simplicity_verdict": "pass",
        "simplicity": "Rename opens in place with the original saved value selected.",
        "visual_verdict": "pass",
        "visual": "Focus stays in the input and the adjacent tab remains distinct."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload restores the selection without a rename.",
        "visual_verdict": "pass",
        "visual": "The tab text remains stable alongside the sibling."
      },
      "desktop/preview": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "An inline edit updates the preview without leaving the board.",
        "visual_verdict": "pass",
        "visual": "The wider tab shows the model and Renamed Preview with the Plan control clear."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/desktop.log": "7e323d380e5e0f5d2fc4c20ece15c8ec81f5096df99bd768900ddd01188c5dda",
      "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png": "cff48378da160699af7b5ac7ef488fb19761a9de3f22d1ce7c6e6f2cc605ede8",
      "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png": "0a4ad4cbd6c01a7a3865f40c76e4a5e9dc7f0c1a7dd3fa0920a439510c61757f",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png": "37dd4508e0911fe1c9a058d148eb94dfab53b92d27ae2361be801657a8aa6e1a",
      "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png": "5e63f0471bb1dd2a0c7ade6dceedc8c06efb94d4cdd608a69809d6b19d497c90"
    }
  },
  {
    "id": "phone",
    "attempt": 2,
    "revision": "893ffb59076d + working tree",
    "digest": "46b8c5308285ca47cd745edc25db0d68189356fbcd29b767ea274b3ec3ad087a",
    "observed": "Mobile Chromium at 360px switched to Mock Smart, selected a sibling and returned. Both full Unicode labels remained in the DOM without document overflow.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/phone.log"
    ],
    "verdict": "pass",
    "resolution": "Waited for dismissal and finite animations before capturing the active label.",
    "review": {
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "The picker closes back to the updated active session.",
        "visual_verdict": "pass",
        "visual": "The model and start of the Unicode name fit beside the count and chevron."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Direct row taps switch sessions in both directions.",
        "visual_verdict": "pass",
        "visual": "Long names truncate within rows, keeping state and menu controls visible."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/phone.log": "7afa69d13554b31a2eff4c6f85e14afebf72760968576c97b5faba0e9e3c5a59",
      "~/.cache/kdev-control/runs/session-labels-fd549329/active.png": "1835f8344c07e31a81691b7604fac0e287fedd01fc29753916bbf88935c1e863",
      "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone.png": "22ee01dc6165ccad75ae18499dd87761203dd8a3393f8097d57cc9e1668d325f"
    }
  },
  {
    "id": "resolve",
    "attempt": 4,
    "revision": "893ffb59076d + working tree",
    "digest": "0579567311a40a9d09326b32f7548e2554671ecdaf0b74811cd112b1efd318ce",
    "observed": "100 focused frontend tests passed. Metadata-only selection was covered with an empty live model store, live model state remained authoritative, unnamed panel labels stayed profile based, preview rename kept the saved raw purpose, the phone picker and reopen menu showed summary-derived labels, and unknown prior prefixes stayed intact.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-unit.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-typecheck.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-oxlint-result.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-spec-validation.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-format-check.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-diff-check.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-unit.log": "63144a7ae492424a115953495483eaefcbac77839a8e2492009e14f2a09af123",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-typecheck.log": "f0763481044d25481100f29efd0dd062e49efe08593640a29e295d2aae191b24",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-oxlint-result.log": "06536f30b6703d716d96f7a1663d7c1aaddc33326493b998cb046bcc02deb1ac",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-spec-validation.log": "8199108e1012b9867c7591433a298698a0f852ab9484d8bedd5d93349dbb9b81",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-format-check.log": "d8afdbaa7a7be95057614ee9debbc8de0310060c4cc81777fb252ef12faf4c98",
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-diff-check.log": "1220446829d1e63a819c6fb6b8fdb18e5d3c249bd335a78b8f743351081e604a"
    },
    "resolution": "Added the review regression coverage and reran the scenario on the final candidate."
  },
  {
    "id": "guidance",
    "attempt": 3,
    "revision": "893ffb59076d + working tree",
    "digest": "0579567311a40a9d09326b32f7548e2554671ecdaf0b74811cd112b1efd318ce",
    "observed": "Focused Go server and handler tests passed. The tool schema and compact prompt guide new names to omit model prefixes.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-go.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/prompt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-go.log": "af009bc47b53bbafc1acc4be8599849ae0adf8324b2b61975aef6426b7399240",
      "~/.cache/kdev-control/runs/session-labels-fd549329/prompt": "0a9130c7aeb8d7acdf9402ccba6b606e8cdf608ab2ae16d62fe972d197fcfb7e"
    },
    "resolution": "Added the review regression coverage and reran the scenario on the final candidate."
  },
  {
    "id": "switch",
    "attempt": 3,
    "revision": "893ffb59076d + working tree",
    "digest": "0579567311a40a9d09326b32f7548e2554671ecdaf0b74811cd112b1efd318ce",
    "observed": "The seeded sibling model had an ID but no human display name, so the unloaded tab rendered mock-smart. This exposed that the fixture needed the summary current-model display name to exercise the intended persisted metadata contract.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/first-unopened-session-failure.log"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/first-unopened-session-failure.log": "e9d34e205041189b32f13b376a0910106720b5e14d73fb7ecc053d3946606ae7"
    },
    "resolution": "Added the review regression coverage and reran the scenario on the final candidate."
  },
  {
    "id": "switch",
    "attempt": 4,
    "revision": "893ffb59076d + working tree",
    "digest": "0579567311a40a9d09326b32f7548e2554671ecdaf0b74811cd112b1efd318ce",
    "observed": "10 Chromium tests passed. The named sibling was never selected and had model state only in persisted summary metadata. After reload, its tab and reopen menu showed Mock Smart · Background analysis. The active session switch left the sibling unchanged, rename still opened the raw saved value, cancel sent no rename, and the active label survived reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-desktop-e2e.log"
    ],
    "verdict": "pass",
    "resolution": "Seeded current_model_id and its display name together in the summary metadata.",
    "review": {
      "desktop/switched": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png",
        "simplicity_verdict": "pass",
        "simplicity": "The model switch updates the active session while the sibling remains visible.",
        "visual_verdict": "pass",
        "visual": "Both names stay readable in their tabs after the model changes."
      },
      "desktop/rename": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png",
        "simplicity_verdict": "pass",
        "simplicity": "The rename field starts from the saved purpose without the derived model label.",
        "visual_verdict": "pass",
        "visual": "The editable value is concise and distinct from the visible tab label."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both model labels recover after reload.",
        "visual_verdict": "pass",
        "visual": "The active and unopened session labels remain readable side by side."
      },
      "desktop/preview": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The preview tab uses the model and saved purpose.",
        "visual_verdict": "pass",
        "visual": "The named tab width leaves the purpose legible beside Plan."
      },
      "desktop/reopen": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/reopen-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reopen menu agrees with the unopened sibling tab.",
        "visual_verdict": "pass",
        "visual": "Model and purpose are visible in the menu beside the existing session controls."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-desktop-e2e.log": "46cc0ab6e37a8faa7e59fd2ee54878d17843cbfeb8a75d7a9e75ed0988125f0c",
      "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png": "b3c9cadb44e3bb51651046b230118746d8ba6c5e673d3485371646c94b425cda",
      "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png": "5033e4b62d94097a9cd7075a6bf13731b8c5071a42a54138b8ccf35523eb05a1",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png": "6eef2fdc68fe6bc63a93ab1b18254b734d9c6180fd00ced14db48f92156efd15",
      "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png": "5c4cb9920f76ce7fd5d59216786d531e7e7860afe9e89a2d3c5ee268f25003d8",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reopen-menu.png": "0d5aa56701a00f65c3abcfd09d5f21823cfd700fc572604128b9644a7d68c09b"
    }
  },
  {
    "id": "phone",
    "attempt": 3,
    "revision": "893ffb59076d + working tree",
    "digest": "0579567311a40a9d09326b32f7548e2554671ecdaf0b74811cd112b1efd318ce",
    "observed": "One mobile Chromium test passed at 360 px. The active picker label updated after model change, Unicode content stayed present, both sessions remained selectable, and document width stayed within the viewport.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-phone-e2e.log"
    ],
    "verdict": "pass",
    "review": {
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/active.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active session label updates after the picker closes.",
        "visual_verdict": "pass",
        "visual": "The model and start of the long name fit beside the session controls."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both sessions remain directly selectable from the drawer.",
        "visual_verdict": "pass",
        "visual": "Long labels clip within their rows while state and actions remain visible."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/final-phone-e2e.log": "6f68e8f515a806b14285975782568985bfed74484f70929e3b7d6751fa6bfa11",
      "~/.cache/kdev-control/runs/session-labels-fd549329/active.png": "1835f8344c07e31a81691b7604fac0e287fedd01fc29753916bbf88935c1e863",
      "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone.png": "22ee01dc6165ccad75ae18499dd87761203dd8a3393f8097d57cc9e1668d325f"
    },
    "resolution": "Added the review regression coverage and reran the scenario on the final candidate."
  },
  {
    "id": "resolve",
    "attempt": 5,
    "revision": "893ffb59076d + working tree",
    "digest": "7797d2dfd422b6bf7dd72b5e3f4a4a749b1192e25fd8c842fc5d394ef978152f",
    "observed": "101 focused frontend tests passed. Metadata-only selection was covered with an empty store; a live entry with an empty current model ID stayed authoritative and used its live config value. Unnamed panel titles and unknown historical prefixes remained unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-unit.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-typecheck.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-oxlint.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-diff-check.log"
    ],
    "verdict": "pass",
    "resolution": "Kept persisted model IDs out of the fallback whenever a live model entry exists and added the empty-ID regression case.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-unit.log": "e84845cd1b7060985ec723f70a8dc73509a020fc59262c61cf48a4b8dc1984b3",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-typecheck.log": "f0763481044d25481100f29efd0dd062e49efe08593640a29e295d2aae191b24",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-oxlint.log": "88d31bc677e586240ce45889555ad2baa51a230138ae072010b43c9f18f526a5",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-diff-check.log": "1f5095a40bcceeca03a69a7891cd54a8ff03264b84a5439b7074fe7c810b2247"
    }
  },
  {
    "id": "switch",
    "attempt": 5,
    "revision": "893ffb59076d + working tree",
    "digest": "7797d2dfd422b6bf7dd72b5e3f4a4a749b1192e25fd8c842fc5d394ef978152f",
    "observed": "10 Chromium tests passed against the final selector. The never-opened named sibling resolved from persisted summary metadata after reload, and the tab and reopen menu showed the same model and purpose. Rename continued to start from the raw saved purpose.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reopen-menu.png"
    ],
    "verdict": "pass",
    "resolution": "Reran the desktop tab and preview coverage after the live-entry precedence fix.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-desktop-e2e.log": "372bd11b808e68902dfd17c0151385d608155c32d5d84cff6168c1a9bb96cb5e",
      "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png": "b3c9cadb44e3bb51651046b230118746d8ba6c5e673d3485371646c94b425cda",
      "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png": "5033e4b62d94097a9cd7075a6bf13731b8c5071a42a54138b8ccf35523eb05a1",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png": "6eef2fdc68fe6bc63a93ab1b18254b734d9c6180fd00ced14db48f92156efd15",
      "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png": "5c4cb9920f76ce7fd5d59216786d531e7e7860afe9e89a2d3c5ee268f25003d8",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reopen-menu.png": "0d5aa56701a00f65c3abcfd09d5f21823cfd700fc572604128b9644a7d68c09b"
    },
    "review": {
      "desktop/switched": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png",
        "simplicity_verdict": "pass",
        "simplicity": "The model switch updates the active session while the sibling remains visible.",
        "visual_verdict": "pass",
        "visual": "Both names stay readable in their tabs after the model changes."
      },
      "desktop/rename": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png",
        "simplicity_verdict": "pass",
        "simplicity": "The rename field starts from the saved purpose without the derived model label.",
        "visual_verdict": "pass",
        "visual": "The editable value is concise and distinct from the visible tab label."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload restores the selection without a rename.",
        "visual_verdict": "pass",
        "visual": "The active and unopened session labels remain readable side by side."
      },
      "desktop/preview": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "An inline edit updates the preview without leaving the board.",
        "visual_verdict": "pass",
        "visual": "The wider tab shows the model and purpose with Plan clear."
      },
      "desktop/reopen": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/reopen-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reopen menu agrees with the unopened sibling tab.",
        "visual_verdict": "pass",
        "visual": "Model and purpose are visible beside existing session controls."
      }
    }
  },
  {
    "id": "phone",
    "attempt": 4,
    "revision": "893ffb59076d + working tree",
    "digest": "7797d2dfd422b6bf7dd72b5e3f4a4a749b1192e25fd8c842fc5d394ef978152f",
    "observed": "One mobile Chromium test passed at 360 px. The active label and Unicode session rows remained selectable and within the viewport.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-phone-e2e.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/active-current.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone-current.png"
    ],
    "verdict": "pass",
    "resolution": "Reran mobile Chromium and saved fresh active and drawer captures.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-phone-e2e.log": "c98493970ada6741eea1bd4d7693b2f56e39df78db206615db1f311f36449364",
      "~/.cache/kdev-control/runs/session-labels-fd549329/active-current.png": "1835f8344c07e31a81691b7604fac0e287fedd01fc29753916bbf88935c1e863",
      "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone-current.png": "22ee01dc6165ccad75ae18499dd87761203dd8a3393f8097d57cc9e1668d325f"
    },
    "review": {
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/active-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active session label updates after the picker closes.",
        "visual_verdict": "pass",
        "visual": "The model and start of the long name fit beside the session controls."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both sessions remain directly selectable from the drawer.",
        "visual_verdict": "pass",
        "visual": "Long labels clip within their rows while state and actions remain visible."
      }
    }
  },
  {
    "id": "guidance",
    "attempt": 4,
    "revision": "893ffb59076d + working tree",
    "digest": "7797d2dfd422b6bf7dd72b5e3f4a4a749b1192e25fd8c842fc5d394ef978152f",
    "observed": "Focused Go server and handler tests passed. The tool schema and compact prompt guide new names to omit model prefixes while allowing supplied names.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-go.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-prompt.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed the focused server and prompt checks on the final candidate.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-go.log": "af009bc47b53bbafc1acc4be8599849ae0adf8324b2b61975aef6426b7399240",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-prompt.log": "9bbea397e777a9a44710881fe8e73764efa6610f163d3d3afd956e90f1bb6129"
    }
  },
  {
    "id": "resolve",
    "attempt": 6,
    "revision": "893ffb59076d + working tree",
    "digest": "a9b98ab42d4ee5aa3cf9d75a4595de44796f7d29c12b2966780abb818364ad9d",
    "observed": "101 focused frontend tests passed after extracting repeated model fixture constants and moving the state helper out of the describe callback. Typecheck, changed-file lint, formatting and diff checks passed; the live empty-model-ID regression still expects the live config value.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-unit.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-typecheck.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-oxlint.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-format.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-diff.log"
    ],
    "verdict": "pass",
    "resolution": "Adjusted only test fixture structure to satisfy the web lint hook; selector behavior is unchanged.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-unit.log": "b86785fff1dac3763a6534a062e974aae7456eac7a0882a31b8d83e6aa871869",
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-typecheck.log": "f0763481044d25481100f29efd0dd062e49efe08593640a29e295d2aae191b24",
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-oxlint.log": "88d31bc677e586240ce45889555ad2baa51a230138ae072010b43c9f18f526a5",
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-format.log": "4da84c43feb923ce8f9a36e297bf1bc578ab8f6e505c0c332faf408f40c97cff",
      "~/.cache/kdev-control/runs/session-labels-fd549329/commit-diff.log": "b3586af618c7fa73702ae18d8bbcd9e4b577671380cf8a88cf3cfce193f5ca5e"
    }
  },
  {
    "id": "switch",
    "attempt": 6,
    "revision": "893ffb59076d + working tree",
    "digest": "a9b98ab42d4ee5aa3cf9d75a4595de44796f7d29c12b2966780abb818364ad9d",
    "observed": "10 Chromium cases passed on the same product and E2E candidate. The named unloaded sibling used persisted metadata after reload, and the task tab, preview tab and reopen menu showed model and purpose.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-desktop-e2e.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reopen-menu.png"
    ],
    "verdict": "pass",
    "resolution": "This prior pass predates the PR fixup's causal model-change wait; attempt 7 covers the corrected desktop E2E.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-desktop-e2e.log": "372bd11b808e68902dfd17c0151385d608155c32d5d84cff6168c1a9bb96cb5e",
      "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png": "b3c9cadb44e3bb51651046b230118746d8ba6c5e673d3485371646c94b425cda",
      "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png": "5033e4b62d94097a9cd7075a6bf13731b8c5071a42a54138b8ccf35523eb05a1",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png": "6eef2fdc68fe6bc63a93ab1b18254b734d9c6180fd00ced14db48f92156efd15",
      "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png": "5c4cb9920f76ce7fd5d59216786d531e7e7860afe9e89a2d3c5ee268f25003d8",
      "~/.cache/kdev-control/runs/session-labels-fd549329/reopen-menu.png": "0d5aa56701a00f65c3abcfd09d5f21823cfd700fc572604128b9644a7d68c09b"
    },
    "review": {
      "desktop/switched": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/switched.png",
        "simplicity_verdict": "pass",
        "simplicity": "The model switch updates the active session while the sibling remains visible.",
        "visual_verdict": "pass",
        "visual": "Both names stay readable in their tabs after the model changes."
      },
      "desktop/rename": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/rename.png",
        "simplicity_verdict": "pass",
        "simplicity": "The rename field starts from the saved purpose without the derived model label.",
        "visual_verdict": "pass",
        "visual": "The editable value is concise and distinct from the visible tab label."
      },
      "desktop/reloaded": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Reload restores the selection without a rename.",
        "visual_verdict": "pass",
        "visual": "The active and unopened session labels remain readable side by side."
      },
      "desktop/preview": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "An inline edit updates the preview without leaving the board.",
        "visual_verdict": "pass",
        "visual": "The wider tab shows the model and purpose with Plan clear."
      },
      "desktop/reopen": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/reopen-menu.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reopen menu agrees with the unopened sibling tab.",
        "visual_verdict": "pass",
        "visual": "Model and purpose are visible beside existing session controls."
      }
    }
  },
  {
    "id": "phone",
    "attempt": 5,
    "revision": "893ffb59076d + working tree",
    "digest": "a9b98ab42d4ee5aa3cf9d75a4595de44796f7d29c12b2966780abb818364ad9d",
    "observed": "One mobile Chromium case passed on the same product and E2E candidate. The active label and Unicode drawer rows remained selectable and within the viewport.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-phone-e2e.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/active-current.png",
      "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone-current.png"
    ],
    "verdict": "pass",
    "resolution": "This prior pass predates the PR fixup's causal model-change wait and reload assertion; attempt 6 covers the updated phone E2E.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-phone-e2e.log": "c98493970ada6741eea1bd4d7693b2f56e39df78db206615db1f311f36449364",
      "~/.cache/kdev-control/runs/session-labels-fd549329/active-current.png": "1835f8344c07e31a81691b7604fac0e287fedd01fc29753916bbf88935c1e863",
      "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone-current.png": "22ee01dc6165ccad75ae18499dd87761203dd8a3393f8097d57cc9e1668d325f"
    },
    "review": {
      "phone/active": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/active-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "The active session label updates after the picker closes.",
        "visual_verdict": "pass",
        "visual": "The model and start of the long name fit beside the session controls."
      },
      "phone/drawer": {
        "capture": "~/.cache/kdev-control/runs/session-labels-fd549329/unicode-session-phone-current.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both sessions remain directly selectable from the drawer.",
        "visual_verdict": "pass",
        "visual": "Long labels clip within their rows while state and actions remain visible."
      }
    }
  },
  {
    "id": "guidance",
    "attempt": 5,
    "revision": "893ffb59076d + working tree",
    "digest": "a9b98ab42d4ee5aa3cf9d75a4595de44796f7d29c12b2966780abb818364ad9d",
    "observed": "Focused Go server and handler tests passed. The tool schema and compact prompt continue to ask agents for purpose-only session names while accepting explicit names.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-go.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-prompt.log"
    ],
    "verdict": "pass",
    "resolution": "This prior pass covered schema and wording but omitted prompt-size tests; attempt 6 records both budget checks.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-go.log": "af009bc47b53bbafc1acc4be8599849ae0adf8324b2b61975aef6426b7399240",
      "~/.cache/kdev-control/runs/session-labels-fd549329/current-prompt.log": "9bbea397e777a9a44710881fe8e73764efa6610f163d3d3afd956e90f1bb6129"
    }
  },
  {
    "id": "resolve",
    "attempt": 7,
    "revision": "39dd75e48a1b54d095801ee7918b74ceb369bb3c + PR fixup working tree",
    "digest": "b727ba6a408e7c5775372b6c013b5315eb54d4219f41956b4bd09e1f3254e0e1",
    "observed": "The focused frontend suite passed 97 tests. Provider-restored metadata uses the provider model, ignores a saved override when the current ID is empty, and live store state stays authoritative. Typecheck passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-frontend-unit.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-typecheck.log"
    ],
    "verdict": "pass",
    "resolution": "The navigation fallback now uses the same policy-aware projection as session hydration.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-frontend-unit.log": "027b952f51f56ba138e70223ddf0d4fee79a5c252f744684ccdb44b1e9df0b79",
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-typecheck.log": "f0763481044d25481100f29efd0dd062e49efe08593640a29e295d2aae191b24"
    }
  },
  {
    "id": "switch",
    "attempt": 7,
    "revision": "39dd75e48a1b54d095801ee7918b74ceb369bb3c + PR fixup working tree",
    "digest": "b727ba6a408e7c5775372b6c013b5315eb54d4219f41956b4bd09e1f3254e0e1",
    "observed": "Ten Chromium E2E cases passed. The test waits for the model-change response before checking the title and verifies labels after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-desktop-e2e.log"
    ],
    "verdict": "pass",
    "resolution": "The model-change response is now a causal gate for the title assertion.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-desktop-e2e.log": "4c200d8d7e825562134c5cf84b481cd71f3e925bcb3aa47fa7f044ec136e6f0d"
    }
  },
  {
    "id": "phone",
    "attempt": 6,
    "revision": "39dd75e48a1b54d095801ee7918b74ceb369bb3c + PR fixup working tree",
    "digest": "b727ba6a408e7c5775372b6c013b5315eb54d4219f41956b4bd09e1f3254e0e1",
    "observed": "One mobile Chromium case passed at 360px. It waits for the model-change response and verifies the active pill and session row after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-phone-e2e.log"
    ],
    "verdict": "pass",
    "resolution": "The mobile model label is now checked against persisted state after a page reload.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-phone-e2e.log": "09194b9d655469b10e3200ef244a2a070fc88a18f1761f72bcf258dbe130c9f2"
    }
  },
  {
    "id": "guidance",
    "attempt": 6,
    "revision": "39dd75e48a1b54d095801ee7918b74ceb369bb3c + PR fixup working tree",
    "digest": "b727ba6a408e7c5775372b6c013b5315eb54d4219f41956b4bd09e1f3254e0e1",
    "observed": "Spawn schema tests passed. Both prompt budget tests passed with a 2,788-byte template and 5,047-byte ordinary rendered prompt, within the 2,800 and 5,064 byte limits.",
    "evidence": [
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-spawn-tests.log",
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-prompt-budget.log"
    ],
    "verdict": "pass",
    "resolution": "The compact prompt now uses a shorter purpose-only naming instruction and the work order covers both prompt budgets.",
    "sha256": {
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-spawn-tests.log": "7c833634c76ba744ea107f4e0eccf08f101494bf8735b8f655591ff9b8dd783b",
      "~/.cache/kdev-control/runs/session-labels-fd549329/pr-fixup-prompt-budget.log": "17041a52c24b52ace0e8b3559c18ab1007880512b10c835cb047ef5257e33bbf"
    }
  }
]
```

## PR fixup base check

At fixup intake, the PR head was `39dd75e48a1b54d095801ee7918b74ceb369bb3c`,
the recorded base was `239e4319da85858de251588806d26590bbc7a733`, and live `main`
was `b9efeb3b2f00756df7952d5b18d15c96116e5a5a`. Both recorded-base and live-base
`merge-tree` checks were conflict-free. Both sides changed `server.go`, but the
base changed `step_complete_kandev` guidance while this PR changes the separate
`spawn_session_kandev` name guidance; no shared contract is affected.
