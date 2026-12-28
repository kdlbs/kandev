---
id: "01-tool-images"
specification_version: 1
title: "Preserve and display tool images"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-TASKS-TOOL-IMAGES-001
acceptance_criteria:
  - AC-TASKS-TOOL-IMAGES-001.1
  - AC-TASKS-TOOL-IMAGES-001.2
  - AC-TASKS-TOOL-IMAGES-001.3
  - AC-TASKS-TOOL-IMAGES-001.4
system_design:
  - ../../specs/tasks/system-design/tool-result-images.md
---

# Task 01: Preserve and display tool images

## Summary

Preserve typed image tool output through transport and both conversation
projection paths. Reuse normal image messages and the existing viewer.

## In scope

Image validation, binary retention, duplicate-output removal, original ownership,
replay deduplication, desktop/phone visibility and unavailable outcomes.

## Out of scope

New providers, new asset storage, audio/video, historical backfill and URI fetching.

## Acceptance

- Full incident-sized PNG reaches a persisted visible message with usable preview.
- Replay and late terminal results preserve original turn ownership exactly once.
- Invalid images fail explicitly while valid siblings and existing text remain usable.

## UI preview

UI-01 matches [the plan](plan.md#ui-preview): collapsed tool details, answer
text and image preview in arrival order within the original turn. Desktop and phone use one column; image width fits
its container. An unavailable notice replaces rejected images. AC 001.1/001.3.
Reuse existing preview interaction and focus return.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/backend/cmd/mock-agent/scenarios_tool_images.go",
    "apps/backend/internal/agent/runtime/lifecycle/image_messages.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_transition.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_plugin_claims.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/tool_images.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/tool_images_test.go",
    "apps/backend/internal/agentctl/server/process/image_delivery.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/tool_images_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/image_messages.go",
    "apps/backend/internal/orchestrator/image_messages_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_images.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_tool_images_test.go",
    "apps/web/components/task/chat/messages/agent-message-content.tsx",
    "apps/web/components/task/chat/messages/rich-blocks.tsx",
    "apps/web/e2e/tests/session/mobile-tool-result-images.spec.ts",
    "apps/web/e2e/tests/session/tool-result-images.helpers.ts",
    "apps/web/e2e/tests/session/tool-result-images.spec.ts",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agent/runtime/lifecycle/image_messages_test.go"
  ],
  "scenarios": [
    {
      "id": "projection",
      "ac": [
        "AC-TASKS-TOOL-IMAGES-001.1",
        "AC-TASKS-TOOL-IMAGES-001.2",
        "AC-TASKS-TOOL-IMAGES-001.3",
        "AC-TASKS-TOOL-IMAGES-001.4"
      ],
      "owner": "01-tool-images",
      "setup": "Typed PNG tool result matching incident envelope; duplicate and late terminal updates; invalid sibling and text controls",
      "action": "Prepare, journal and project; replay then independently read stored messages",
      "expected": "Complete image once in original turn; no successor-turn effects; explicit invalid outcome and preserved text",
      "check": "Focused Go TestToolImages adapter emission, process journal, sqlite projection and legacy orchestrator tests",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "conversation",
      "ac": [
        "AC-TASKS-TOOL-IMAGES-001.1",
        "AC-TASKS-TOOL-IMAGES-001.2",
        "AC-TASKS-TOOL-IMAGES-001.3",
        "AC-TASKS-TOOL-IMAGES-001.4"
      ],
      "owner": "01-tool-images",
      "setup": "Mock tool returns typed image and a text answer in isolated app",
      "action": "Observe live image with collapsed tools, open/close preview, reload and replay; repeat invalid result on desktop and phone",
      "expected": "One visible usable image, no raw base64, preserved turn order; accessible unavailable notice",
      "check": "Managed Playwright tool-result-images.spec.ts plus UI review of captures and focus/touch behavior",
      "surfaces": [
        "desktop/image",
        "phone/image",
        "desktop/preview",
        "phone/preview",
        "desktop/unavailable",
        "phone/unavailable"
      ],
      "cadence": "focused"
    }
  ]
}
```

## Verification

First write TestToolImages regressions and establish failure before production
changes. The highest-risk failure is display budgeting silently dropping a PNG
before canonical projection; test the incident-sized binary and independent
stored-message readback, not only adapter conversion. Extend the scenario inputs
with all changed helpers and mock fixtures before recording evidence.

```bash
(cd apps/backend && go test -trimpath ./internal/agentctl/server/adapter/transport/acp ./internal/agentctl/server/process ./internal/task/repository/sqlite ./internal/orchestrator ./internal/agent/runtime/lifecycle ./cmd/mock-agent -run 'TestToolImages|TestAllToolDeliveryExistingRepresentation|TestPostedMessageProjectsVerbatimTaggedRowInStreamOrder|TestDelayedCancelCleanupLeavesSuccessorCalls|TestLateLaunchResultDoesNotRegisterShell|TestRetainedCancelledPayloadsAreBounded|TestCanonicalReceipt|TestStreamingEventsCarryActivePromptGeneration' -count=1)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/session/tool-result-images.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/session/mobile-tool-result-images.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

Use the managed runner's supported argument spelling after checking its help;
record the exact executed command. Browser coverage uses a mock provider, not
a paid image-generation service. Inspect captures and record simplicity and
visual-quality verdicts, keyboard focus return, touch preview and clipping.
No mandatory local proof is deferred to CI. Routine broader CI remains separate.

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_tools.go`
- `apps/backend/internal/agentctl/types/streams/tool_display_prepare.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_projection.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/task/service/service_messages.go`
- `apps/web/components/task/chat/messages/rich-blocks.tsx`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_tool_images_test.go`
- `apps/backend/internal/agentctl/server/process/tool_images_test.go`
- `apps/web/e2e/tests/session/tool-result-images.spec.ts`

- Existing mock-agent scenario definitions and message metadata adapters as needed.

## Dependencies

None. Read scoped AGENTS, ACP protocol, bounded delivery and message storage
contracts before implementation. Install workspace dependencies for browser work.

## Risks

Generic display budgets must not be bypassed globally. Reuse existing image
limits and payload externalization; avoid duplicating image bytes in previews.
Do not fabricate current-turn ownership for a delayed result.

## Parallelism

sequential

## Inputs

The paired requirement/design, observed ACP image envelope and existing image
viewer. No private prompt or original generated image is committed in fixtures.

## Results

PR 6321 follow-up: Backend Static Checks reported three repeated string
literals and one redundant type conversion. Reuse constants, check the user
role once, and use the mock tool ID as returned. Focused lifecycle and ACP
regressions passed and the mock command compiled. The browser receipts below
cover the original rendering change. This follow-up does not alter rendering.

Baseline regressions failed for missing adapter image emission, missing canonical
persistence and reduced journal capacity. The first browser run exposed a
retired tool generation changing on repeated completion; preserving original
generation fixed duplicate images. Visual review then found the empty-text
placeholder; the final desktop and phone captures verify its removal.
Tests use an isolated mock provider and emulated phone, not a physical device
or paid image service. Public docs need no changes: this repairs existing chat
image behavior without changing commands, configuration or terminology.
Broader CI and independent review remain PR responsibilities.

```json
[
  {
    "id": "projection",
    "attempt": 1,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
    "digest": "9ea5511c42298db1a5faeaa2c49052399e4bb1576e34f09d65c48511d24e0ab3",
    "observed": "Focused Go tests pass for incident-sized delivery, replay identity, original-turn persistence, unavailable images and adjacent cancellation/text behavior.",
    "evidence": [
      ".tmp/tool-images-proof/go-final.log"
    ],
    "verdict": "pass",
    "proof_environment": "local",
    "simulated_provider": true,
    "sha256": {
      ".tmp/tool-images-proof/go-final.log": "9d36b466aa7bcab3b6ea5e83325130d6f66850e54eb1a50c8f2c4542b8c0d7da"
    }
  },
  {
    "id": "conversation",
    "attempt": 1,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
    "digest": "9ea5511c42298db1a5faeaa2c49052399e4bb1576e34f09d65c48511d24e0ab3",
    "observed": "Managed chromium and mobile-chrome journeys pass: exactly one image and unavailable notice live and after reload, answer text retained, no base64 or empty label, keyboard/touch preview and focus restoration. Existing chat suite: 47 tests pass.",
    "evidence": [
      ".tmp/tool-images-proof/desktop-final.log",
      ".tmp/tool-images-proof/phone-final.log",
      ".tmp/tool-images-proof/web-test.log"
    ],
    "verdict": "pass",
    "proof_environment": "local",
    "simulated_provider": true,
    "sha256": {
      ".tmp/tool-images-proof/desktop-final.log": "4358affb726e77dd48fbf0fdc47f5f448c784a1b28ada96e1708e87faa725c92",
      ".tmp/tool-images-proof/phone-final.log": "3866e22466521c4edeeabaf79ca99d5a252074b4037ed81653d0a8663c1c14a1",
      ".tmp/tool-images-proof/web-test.log": "8863b7c0c1470d47304c955c9ec72524abe8fa1be65413231a7eafeb2d8175c8",
      ".tmp/tool-images-proof/desktop-final/tool-result-images--image.png": "215aa243dfdc951aa8791ce9b48183140a923d677c21996de7c1022e7c5407c8",
      ".tmp/tool-images-proof/desktop-final/tool-result-images--unavailable.png": "05356d0ca82ce45720dd8984e7ba7c6c4a367f5264ab44d84047016899927402",
      ".tmp/tool-images-proof/desktop-final/tool-result-images--preview.png": "5ede6ac6bef92d1b356d6a980ff06bf479a9625cddc57e1c3f01de96865e7efc",
      ".tmp/tool-images-proof/phone-final/mobile-tool-result-images--image.png": "210abd3180b7ad2f81671e6f076a450094e691a9afa802c33b9ef3574bdb9361",
      ".tmp/tool-images-proof/phone-final/mobile-tool-result-images--unavailable.png": "210abd3180b7ad2f81671e6f076a450094e691a9afa802c33b9ef3574bdb9361",
      ".tmp/tool-images-proof/phone-final/mobile-tool-result-images--preview.png": "fadad1573d070e7d158201ee858b204e85e23bc0c80d83001765dc6085c26bb8"
    },
    "review": {
      "desktop/image": {
        "capture": ".tmp/tool-images-proof/desktop-final/tool-result-images--image.png",
        "simplicity_verdict": "pass",
        "simplicity": "Image is directly visible without expanding tool details; one activation opens preview.",
        "visual_verdict": "pass",
        "visual": "Image fits the conversation width with no horizontal overflow or empty-text placeholder."
      },
      "desktop/unavailable": {
        "capture": ".tmp/tool-images-proof/desktop-final/tool-result-images--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "A distinct failure notice leaves the successful sibling usable.",
        "visual_verdict": "pass",
        "visual": "Readable notice uses the existing image card and does not obscure the successful image."
      },
      "desktop/preview": {
        "capture": ".tmp/tool-images-proof/desktop-final/tool-result-images--preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing close and fit controls are discoverable; dismissal returns focus to the image.",
        "visual_verdict": "pass",
        "visual": "Full image is visible with reachable close and sizing controls; no clipping or obstruction."
      },
      "phone/image": {
        "capture": ".tmp/tool-images-proof/phone-final/mobile-tool-result-images--image.png",
        "simplicity_verdict": "pass",
        "simplicity": "Image is directly visible without expanding tool details; one activation opens preview.",
        "visual_verdict": "pass",
        "visual": "Image fits the conversation width with no horizontal overflow or empty-text placeholder."
      },
      "phone/unavailable": {
        "capture": ".tmp/tool-images-proof/phone-final/mobile-tool-result-images--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "A distinct failure notice leaves the successful sibling usable.",
        "visual_verdict": "pass",
        "visual": "Readable notice uses the existing image card and does not obscure the successful image."
      },
      "phone/preview": {
        "capture": ".tmp/tool-images-proof/phone-final/mobile-tool-result-images--preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing close and fit controls are discoverable; dismissal returns focus to the image.",
        "visual_verdict": "pass",
        "visual": "Full image is visible with reachable close and sizing controls; no clipping or obstruction."
      }
    }
  },
  {
    "id": "projection",
    "attempt": 2,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
    "digest": "4ffed9032ddd5d0481a3b0ce5003aac4c03d17a88617c45ed9165e06b19bf00f",
    "observed": "Rechecked after replacing the direct lifecycle import with its public runtime type alias. Focused Go tests pass for incident-sized delivery, replay identity, original-turn persistence, unavailable images and adjacent cancellation/text behavior.",
    "evidence": [
      ".tmp/tool-images-proof/go-final-2.log"
    ],
    "verdict": "pass",
    "proof_environment": "local",
    "simulated_provider": true,
    "sha256": {
      ".tmp/tool-images-proof/go-final-2.log": "daddee33795ed8d58222bebb33d57fadc1bfb9dba92ac77abf19eb3d8a6afe64"
    },
    "resolution": "Use the public runtime facade alias as required by architecture lint; focused tests and both browser journeys were rerun against the corrected candidate."
  },
  {
    "id": "conversation",
    "attempt": 2,
    "revision": "38849ea3141c92f55678bb7a506dfedbca44d000+dirty",
    "digest": "4ffed9032ddd5d0481a3b0ce5003aac4c03d17a88617c45ed9165e06b19bf00f",
    "observed": "Rechecked after replacing the direct lifecycle import with its public runtime type alias. Managed chromium and mobile-chrome journeys pass: exactly one image and unavailable notice live and after reload, answer text retained, no base64 or empty label, keyboard/touch preview and focus restoration. Existing chat suite: 47 tests pass.",
    "evidence": [
      ".tmp/tool-images-proof/desktop-final-2.log",
      ".tmp/tool-images-proof/phone-final-2.log",
      ".tmp/tool-images-proof/web-test.log"
    ],
    "verdict": "pass",
    "proof_environment": "local",
    "simulated_provider": true,
    "sha256": {
      ".tmp/tool-images-proof/desktop-final-2.log": "8fcbe989077e2b73e93da879f40d9213d65018f0eee47b951e450e04635d539b",
      ".tmp/tool-images-proof/phone-final-2.log": "b8df89b9b3c1ab0685b7567aa4184eb12709bb5bc33c6b8cae4ad79dbfb0a676",
      ".tmp/tool-images-proof/web-test.log": "8863b7c0c1470d47304c955c9ec72524abe8fa1be65413231a7eafeb2d8175c8",
      ".tmp/tool-images-proof/desktop-final-2/tool-result-images--image.png": "316f068b960a957ca5caea4f9e8cae2ac33aedaddfe7752b7dca35501348cb3b",
      ".tmp/tool-images-proof/desktop-final-2/tool-result-images--unavailable.png": "93ef8dc8b2ecfeefd33ccc86bb4c329efd612eef62b368c2f8f98749841e4ecb",
      ".tmp/tool-images-proof/desktop-final-2/tool-result-images--preview.png": "5ede6ac6bef92d1b356d6a980ff06bf479a9625cddc57e1c3f01de96865e7efc",
      ".tmp/tool-images-proof/phone-final-2/mobile-tool-result-images--image.png": "7aab221aeaf16431fee62a68a5ad8a38152384232afb55a9f152d16aff7d3619",
      ".tmp/tool-images-proof/phone-final-2/mobile-tool-result-images--unavailable.png": "152b934f916b75d238fc10242c7bc439e99dc16e289e2ac3e1976b810c15bcad",
      ".tmp/tool-images-proof/phone-final-2/mobile-tool-result-images--preview.png": "fadad1573d070e7d158201ee858b204e85e23bc0c80d83001765dc6085c26bb8"
    },
    "review": {
      "desktop/image": {
        "capture": ".tmp/tool-images-proof/desktop-final-2/tool-result-images--image.png",
        "simplicity_verdict": "pass",
        "simplicity": "Image is directly visible without expanding tool details; one activation opens preview.",
        "visual_verdict": "pass",
        "visual": "Image fits the conversation width with no horizontal overflow or empty-text placeholder."
      },
      "desktop/unavailable": {
        "capture": ".tmp/tool-images-proof/desktop-final-2/tool-result-images--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "A distinct failure notice leaves the successful sibling usable.",
        "visual_verdict": "pass",
        "visual": "Readable notice uses the existing image card and does not obscure the successful image."
      },
      "desktop/preview": {
        "capture": ".tmp/tool-images-proof/desktop-final-2/tool-result-images--preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing close and fit controls are discoverable; dismissal returns focus to the image.",
        "visual_verdict": "pass",
        "visual": "Full image is visible with reachable close and sizing controls; no clipping or obstruction."
      },
      "phone/image": {
        "capture": ".tmp/tool-images-proof/phone-final-2/mobile-tool-result-images--image.png",
        "simplicity_verdict": "pass",
        "simplicity": "Image is directly visible without expanding tool details; one activation opens preview.",
        "visual_verdict": "pass",
        "visual": "Image fits the conversation width with no horizontal overflow or empty-text placeholder."
      },
      "phone/unavailable": {
        "capture": ".tmp/tool-images-proof/phone-final-2/mobile-tool-result-images--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "A distinct failure notice leaves the successful sibling usable.",
        "visual_verdict": "pass",
        "visual": "Readable notice uses the existing image card and does not obscure the successful image."
      },
      "phone/preview": {
        "capture": ".tmp/tool-images-proof/phone-final-2/mobile-tool-result-images--preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing close and fit controls are discoverable; dismissal returns focus to the image.",
        "visual_verdict": "pass",
        "visual": "Full image is visible with reachable close and sizing controls; no clipping or obstruction."
      }
    },
    "resolution": "Use the public runtime facade alias as required by architecture lint; focused tests and both browser journeys were rerun against the corrected candidate."
  },
  {
    "id": "projection",
    "attempt": 3,
    "revision": "1969294d22c46e2924b5cd5daf1b72e848c38e6e+dirty",
    "digest": "1e6fbf215d990483e6eb71137f65d67231c9c081465bffbd30fe38be620ca3f5",
    "observed": "Rechecked with the publication work order present. Focused Go tests pass for incident-sized delivery, replay identity, original-turn persistence, unavailable images and adjacent cancellation/text behavior.",
    "evidence": [
      ".tmp/tool-images-proof/go-final-3.log"
    ],
    "verdict": "pass",
    "proof_environment": "local",
    "simulated_provider": true,
    "sha256": {
      ".tmp/tool-images-proof/go-final-3.log": "7ae63ed793e180ca573072113f47299abd29e0e982ab4340ea09368947830447"
    },
    "resolution": "Refresh the complete package after adding the PR-number-specific release highlight and publication work order. Product source is unchanged."
  },
  {
    "id": "conversation",
    "attempt": 3,
    "revision": "1969294d22c46e2924b5cd5daf1b72e848c38e6e+dirty",
    "digest": "1e6fbf215d990483e6eb71137f65d67231c9c081465bffbd30fe38be620ca3f5",
    "observed": "Rechecked with the publication work order present. Managed chromium and mobile-chrome journeys pass: exactly one image and unavailable notice live and after reload, answer text retained, no base64 or empty label, keyboard/touch preview and focus restoration. Existing chat suite: 47 tests pass.",
    "evidence": [
      ".tmp/tool-images-proof/desktop-final-3.log",
      ".tmp/tool-images-proof/phone-final-3.log",
      ".tmp/tool-images-proof/web-test.log"
    ],
    "verdict": "pass",
    "proof_environment": "local",
    "simulated_provider": true,
    "sha256": {
      ".tmp/tool-images-proof/desktop-final-3.log": "2a0ac7d3bd6375a8c09b51f0462f56be984ebbaf0af5270dd4ddf024bb61c635",
      ".tmp/tool-images-proof/phone-final-3.log": "ed1046a323913034030a1a60bef1851c140c376a077cefae4130f59af3ed9e09",
      ".tmp/tool-images-proof/web-test.log": "8863b7c0c1470d47304c955c9ec72524abe8fa1be65413231a7eafeb2d8175c8",
      ".tmp/tool-images-proof/desktop-final-3/tool-result-images--image.png": "1f83b321fe59cd88fc7328f6dfad8454df7914f6ca8cdd7680c5ef298131e41d",
      ".tmp/tool-images-proof/desktop-final-3/tool-result-images--unavailable.png": "67920199a45cae45dd21e8152d465e59ea1765beb78f387e78cf9a837e19c650",
      ".tmp/tool-images-proof/desktop-final-3/tool-result-images--preview.png": "5ede6ac6bef92d1b356d6a980ff06bf479a9625cddc57e1c3f01de96865e7efc",
      ".tmp/tool-images-proof/phone-final-3/mobile-tool-result-images--image.png": "c5128bf42e7c90f47ae502dfd52be8b0558e1a1bb6627d03bc5405555dcec466",
      ".tmp/tool-images-proof/phone-final-3/mobile-tool-result-images--unavailable.png": "c5128bf42e7c90f47ae502dfd52be8b0558e1a1bb6627d03bc5405555dcec466",
      ".tmp/tool-images-proof/phone-final-3/mobile-tool-result-images--preview.png": "fadad1573d070e7d158201ee858b204e85e23bc0c80d83001765dc6085c26bb8"
    },
    "review": {
      "desktop/image": {
        "capture": ".tmp/tool-images-proof/desktop-final-3/tool-result-images--image.png",
        "simplicity_verdict": "pass",
        "simplicity": "Image is directly visible without expanding tool details; one activation opens preview.",
        "visual_verdict": "pass",
        "visual": "Image fits the conversation width with no horizontal overflow or empty-text placeholder."
      },
      "desktop/unavailable": {
        "capture": ".tmp/tool-images-proof/desktop-final-3/tool-result-images--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "A distinct failure notice leaves the successful sibling usable.",
        "visual_verdict": "pass",
        "visual": "Readable notice uses the existing image card and does not obscure the successful image."
      },
      "desktop/preview": {
        "capture": ".tmp/tool-images-proof/desktop-final-3/tool-result-images--preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing close and fit controls are discoverable; dismissal returns focus to the image.",
        "visual_verdict": "pass",
        "visual": "Full image is visible with reachable close and sizing controls; no clipping or obstruction."
      },
      "phone/image": {
        "capture": ".tmp/tool-images-proof/phone-final-3/mobile-tool-result-images--image.png",
        "simplicity_verdict": "pass",
        "simplicity": "Image is directly visible without expanding tool details; one activation opens preview.",
        "visual_verdict": "pass",
        "visual": "Image fits the conversation width with no horizontal overflow or empty-text placeholder."
      },
      "phone/unavailable": {
        "capture": ".tmp/tool-images-proof/phone-final-3/mobile-tool-result-images--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "A distinct failure notice leaves the successful sibling usable.",
        "visual_verdict": "pass",
        "visual": "Readable notice uses the existing image card and does not obscure the successful image."
      },
      "phone/preview": {
        "capture": ".tmp/tool-images-proof/phone-final-3/mobile-tool-result-images--preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing close and fit controls are discoverable; dismissal returns focus to the image.",
        "visual_verdict": "pass",
        "visual": "Full image is visible with reachable close and sizing controls; no clipping or obstruction."
      }
    },
    "resolution": "Refresh the complete package after adding the PR-number-specific release highlight and publication work order. Product source is unchanged."
  },
  {
    "id": "projection",
    "attempt": 4,
    "revision": "a55221440fadf797125bbd004c0bf523372640b8+dirty",
    "digest": "0fec355dee8c5373cb847682341bfcf8cb12fc5ad1c24955941ba872db380ab2",
    "observed": "Image delivery, persistence, replay, original ownership and committed-receipt regressions pass, together with adjacent canonical receipt and cancellation checks.",
    "evidence": [
      ".tmp/tool-images-proof/go-final-4.log"
    ],
    "verdict": "pass",
    "proof_environment": "local",
    "simulated_provider": true,
    "sha256": {
      ".tmp/tool-images-proof/go-final-4.log": "37a9caaea7395026fcc83e7a78341accc5c4dbec22252c3fcdc7dfb1288ee853"
    },
    "resolution": "Address review finding 5068235461: preserve the committed conversation receipt in stream event data. The focused regression first failed with a nil receipt; both browser journeys now require the image in session.conversation.changed operations."
  },
  {
    "id": "conversation",
    "attempt": 4,
    "revision": "a55221440fadf797125bbd004c0bf523372640b8+dirty",
    "digest": "0fec355dee8c5373cb847682341bfcf8cb12fc5ad1c24955941ba872db380ab2",
    "observed": "Desktop and emulated phone receive committed image deltas. One valid image and unavailable sibling survive replay/reload; keyboard/touch preview and focus restoration pass. Existing unchanged chat suite retains 47 passing cases.",
    "evidence": [
      ".tmp/tool-images-proof/desktop-final-4.log",
      ".tmp/tool-images-proof/phone-final-4.log",
      ".tmp/tool-images-proof/web-test.log"
    ],
    "verdict": "pass",
    "proof_environment": "local",
    "simulated_provider": true,
    "sha256": {
      ".tmp/tool-images-proof/desktop-final-4.log": "03d517e5353d7f0bd268dbe40eaab7804c26a57eaffac9c56d251df2f4a01160",
      ".tmp/tool-images-proof/phone-final-4.log": "317a922502ed4db778d987fc5c0da9f470d79b197c535c8ad5efe79b5e568e0a",
      ".tmp/tool-images-proof/web-test.log": "8863b7c0c1470d47304c955c9ec72524abe8fa1be65413231a7eafeb2d8175c8",
      ".tmp/tool-images-proof/desktop-final-4/tool-result-images--image.png": "a1ccbf4b9efd5e0c9f8a993d287244744a402f2835a793b9dc10f459aef8ed72",
      ".tmp/tool-images-proof/desktop-final-4/tool-result-images--unavailable.png": "da9529ffff09e131802b52d3624ddb25891ef51a924e90c2fa938f24ca977643",
      ".tmp/tool-images-proof/desktop-final-4/tool-result-images--preview.png": "5ede6ac6bef92d1b356d6a980ff06bf479a9625cddc57e1c3f01de96865e7efc",
      ".tmp/tool-images-proof/phone-final-4/mobile-tool-result-images--image.png": "bcb52170310a4ca73ac5f561a63f60da89425eab925495e192bdf756a5664434",
      ".tmp/tool-images-proof/phone-final-4/mobile-tool-result-images--unavailable.png": "c5128bf42e7c90f47ae502dfd52be8b0558e1a1bb6627d03bc5405555dcec466",
      ".tmp/tool-images-proof/phone-final-4/mobile-tool-result-images--preview.png": "fadad1573d070e7d158201ee858b204e85e23bc0c80d83001765dc6085c26bb8"
    },
    "review": {
      "desktop/image": {
        "capture": ".tmp/tool-images-proof/desktop-final-4/tool-result-images--image.png",
        "simplicity_verdict": "pass",
        "simplicity": "Image is directly visible without expanding tool details; one activation opens preview.",
        "visual_verdict": "pass",
        "visual": "Image fits the conversation width with no horizontal overflow or empty-text placeholder."
      },
      "desktop/unavailable": {
        "capture": ".tmp/tool-images-proof/desktop-final-4/tool-result-images--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "A distinct failure notice leaves the successful sibling usable.",
        "visual_verdict": "pass",
        "visual": "Readable notice uses the existing image card and does not obscure the successful image."
      },
      "desktop/preview": {
        "capture": ".tmp/tool-images-proof/desktop-final-4/tool-result-images--preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing close and fit controls are discoverable; dismissal returns focus to the image.",
        "visual_verdict": "pass",
        "visual": "Full image is visible with reachable close and sizing controls; no clipping or obstruction."
      },
      "phone/image": {
        "capture": ".tmp/tool-images-proof/phone-final-4/mobile-tool-result-images--image.png",
        "simplicity_verdict": "pass",
        "simplicity": "Image is directly visible without expanding tool details; one activation opens preview.",
        "visual_verdict": "pass",
        "visual": "Image fits the conversation width with no horizontal overflow or empty-text placeholder."
      },
      "phone/unavailable": {
        "capture": ".tmp/tool-images-proof/phone-final-4/mobile-tool-result-images--unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "A distinct failure notice leaves the successful sibling usable.",
        "visual_verdict": "pass",
        "visual": "Readable notice uses the existing image card and does not obscure the successful image."
      },
      "phone/preview": {
        "capture": ".tmp/tool-images-proof/phone-final-4/mobile-tool-result-images--preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Existing close and fit controls are discoverable; dismissal returns focus to the image.",
        "visual_verdict": "pass",
        "visual": "Full image is visible with reachable close and sizing controls; no clipping or obstruction."
      }
    },
    "resolution": "Address review finding 5068235461: preserve the committed conversation receipt in stream event data. The focused regression first failed with a nil receipt; both browser journeys now require the image in session.conversation.changed operations."
  }
]
```
