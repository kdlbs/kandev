---
id: "01-reject-missing-files"
specification_version: 1
title: "Reject missing files before publication"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-RICH-OUTPUT-FILES-001
  - REQ-AGENTS-RICH-OUTPUT-FILES-002
acceptance_criteria:
  - AC-AGENTS-RICH-OUTPUT-FILES-001.3
  - AC-AGENTS-RICH-OUTPUT-FILES-001.6
  - AC-AGENTS-RICH-OUTPUT-FILES-002.1
  - AC-AGENTS-RICH-OUTPUT-FILES-002.2
  - AC-AGENTS-RICH-OUTPUT-FILES-002.3
system_design:
  - ../../specs/agents/system-design/rich-output-file-references.md
---

# Task 01: Reject missing files before publication

## Summary

Move the existence check before CSV reads and publication, and return an error
instead of a warning. The error tells the agent where paths start.

## In scope

- The handler order, the error text, and removal of the warning code.
- The Codex mock scenario and its browser helper.

## Out of scope

- The artifacts folder, tool guidance, and documentation (Task 02).

## Acceptance

- A missing file gives a tool error, and the publisher receives no card, in
  publication and legacy modes.
- Existing files and undetermined checks publish exactly as before.
- The error names the elements and the starting directory, with no host path.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/mcp/server/rich_output.go",
    "apps/backend/internal/mcp/server/rich_output_files.go",
    "apps/backend/internal/mcp/server/rich_output_files_test.go",
    "apps/backend/internal/mcp/server/rich_output_test.go",
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go",
    "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts",
    "apps/web/e2e/tests/chat/codex-rich-output.spec.ts",
    "apps/web/e2e/tests/chat/mobile-codex-rich-output.spec.ts"
  ],
  "scenarios": [
    {
      "id": "reject-before-publish",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-FILES-001.3",
        "AC-AGENTS-RICH-OUTPUT-FILES-002.1",
        "AC-AGENTS-RICH-OUTPUT-FILES-002.2",
        "AC-AGENTS-RICH-OUTPUT-FILES-002.3"
      ],
      "owner": "01-reject-missing-files",
      "setup": "Missing, existing and undetermined files; no, one and several named repositories; publication and legacy modes; a CSV chart beside a missing file",
      "action": "Call the tool handler and inspect the result, the publisher and the backend requests",
      "expected": "Only a known missing file gives an error; then no card is published and no CSV is read; the text has no absolute path",
      "check": "Focused Go TestRichOutputFiles tests in mcp/server",
      "surfaces": []
    },
    {
      "id": "deleted-after-publish",
      "ac": ["AC-AGENTS-RICH-OUTPUT-FILES-001.6"],
      "owner": "01-reject-missing-files",
      "setup": "The Codex mock scenario writes both images, publishes, then deletes one",
      "action": "Open the task and reload it",
      "expected": "After reload, one card shows its image and the other shows the missing-file message",
      "check": "Managed Playwright Codex rich output specs plus UI review",
      "surfaces": ["desktop/deleted-file", "phone/deleted-file"]
    }
  ]
}
```

## Verification

The most likely failure is a card published before the error. Assert that the
publisher received no card, not only that the result is an error.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/backend && go test -trimpath ./internal/mcp/server ./cmd/mock-agent -run 'RichOutput' -count=1)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/chat/codex-rich-output.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-codex-rich-output.spec.ts)
```

## Files likely touched

- The scenario inputs above.

## Dependencies

None.

## Risks

- The Codex page can load the second image before the scenario deletes it. Assert
  the missing-file message only after reload.

## Parallelism

`sequential`

## Inputs

- [Existence check](../../specs/agents/system-design/rich-output-file-references.md#existence-check).
- `rich_output.go`: `showRichOutputHandler`, the order to change.
- `rich_output_files.go`: `richOutputMissingFileWarning`, `appendRichOutputWarning`.
- `rich_output_files_test.go`: `fakeRichOutputFilePublisher` records cards and checks.
- `scenarios_codex_rich_output.go`: `emitCodexRichOutputUpdateFirst` previews
  `missing-codex-preview.png`.
- `codex-rich-output-helpers.ts`: `checkCodexRichOutput` expects the message on each
  pass of its reload loop.

## Results

```json
[
  {
    "id": "reject-before-publish",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty)",
    "digest": "bc6e6a2f7ed45fa2413e73fc575f24d855eb37b3690f37a31d755806bfb7677b",
    "observed": "Focused Go RichOutput tests pass: known missing files return a tool error before CSV/backend work or publication; existing and undetermined checks remain accepted.",
    "evidence": [
      "apps/backend/internal/mcp/server/rich_output_files_test.go"
    ],
    "sha256": {
      "apps/backend/internal/mcp/server/rich_output_files_test.go": "e905f6d7c2dc88dba5dc90936d4d041f5ba32117b8a51bc6c4c89a5425698e8c"
    },
    "verdict": "pass"
  },
  {
    "id": "deleted-after-publish",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty)",
    "digest": "bc6e6a2f7ed45fa2413e73fc575f24d855eb37b3690f37a31d755806bfb7677b",
    "observed": "Managed Playwright chromium and mobile-chrome Codex rich-output specs pass; both generated previews publish, one is removed, and the missing-file state appears after reload.",
    "evidence": [
      "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts",
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go"
    ],
    "sha256": {
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go": "5649526522ffc8db19811f740fba69ce1184f2f4d4b4250e24196a16406f7b9c",
      "apps/web/.pr-assets-history/plan-review-evidence/01-desktop-deleted-file.png": "e76cb8c2813445b11a6d5a2a71eefdc38090d10e856d732f4ffa8266c62dd6a5",
      "apps/web/.pr-assets-history/plan-review-evidence/01-phone-deleted-file.png": "fc04ba2fdc98789a8c89389715597c95a42fb0a28446b95316510cc906d0665f",
      "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts": "bb55dd91cc0b681c542bc446f8247422c9a5e9a3e007d236e7816d16285e4daf"
    },
    "verdict": "pass",
    "review": {
      "desktop/deleted-file": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/01-desktop-deleted-file.png",
        "simplicity_verdict": "pass",
        "simplicity": "The preview card keeps its existing title and controls while the missing file has one clear error state.",
        "visual_verdict": "pass",
        "visual": "The available preview and missing-file message are distinct, aligned, and legible at desktop width."
      },
      "phone/deleted-file": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/01-phone-deleted-file.png",
        "simplicity_verdict": "pass",
        "simplicity": "The preview card keeps its existing controls and shows one clear missing-file state.",
        "visual_verdict": "pass",
        "visual": "Both cards and the missing-file message remain legible in the narrow chat layout."
      }
    }
  },
  {
    "id": "reject-before-publish",
    "attempt": 2,
    "revision": "bc4284cb9ea9f47822d64877b89aadd565eb3400 (dirty)",
    "digest": "abc50cbca2882db0dd31e880e57cdb25bedf8d39b0c884c22c4b19fd4d99137a",
    "observed": "QA: mcp/server suite passes. Restored exact error text for no, one and several named repositories; no card, CSV read or backend request happens before rejection.",
    "evidence": [
      "apps/backend/internal/mcp/server/rich_output_files_test.go"
    ],
    "sha256": {
      "apps/backend/internal/mcp/server/rich_output_files_test.go": "15b4cca92d368b9ffc6558e995efb8a7a4676be238e20b12f7fe21af02703af2"
    },
    "verdict": "pass",
    "resolution": "Repeated after the QA fixes changed the declared inputs."
  },
  {
    "id": "deleted-after-publish",
    "attempt": 2,
    "revision": "bc4284cb9ea9f47822d64877b89aadd565eb3400 (dirty)",
    "digest": "abc50cbca2882db0dd31e880e57cdb25bedf8d39b0c884c22c4b19fd4d99137a",
    "observed": "QA: Codex specs pass on chromium and mobile-chrome; after reload the deleted file shows the missing-file message and the other image still renders.",
    "evidence": [
      "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts"
    ],
    "sha256": {
      "apps/web/.pr-assets-history/plan-review-evidence/03-desktop-deleted-file.png": "0ca1bdd715cffc9c27794cfa0928e2f3f2cd8b40d0d918e9ba5ff6e1a2d31f0d",
      "apps/web/.pr-assets-history/plan-review-evidence/03-phone-deleted-file.png": "fc04ba2fdc98789a8c89389715597c95a42fb0a28446b95316510cc906d0665f",
      "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts": "bb55dd91cc0b681c542bc446f8247422c9a5e9a3e007d236e7816d16285e4daf"
    },
    "verdict": "pass",
    "review": {
      "desktop/deleted-file": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/03-desktop-deleted-file.png",
        "simplicity_verdict": "pass",
        "simplicity": "One card holds both files and the missing one has a single plain message.",
        "visual_verdict": "pass",
        "visual": "Message is aligned with the card content and nothing is clipped."
      },
      "phone/deleted-file": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/03-phone-deleted-file.png",
        "simplicity_verdict": "pass",
        "simplicity": "Same controls as other phone cards, with one missing-file message.",
        "visual_verdict": "pass",
        "visual": "Titles, paths and message are legible; actions wrap to their own row."
      }
    },
    "resolution": "Repeated after the QA fixes changed the declared inputs."
  },
  {
    "id": "reject-before-publish",
    "attempt": 3,
    "revision": "b7c82c7569b5ee1495c9c292e04481cdcbb12d63 (dirty)",
    "digest": "7e0bff3e9f41057ee415d02cae430e8e712b202c3c441745a711818800817401",
    "observed": "Focused RichOutput MCP tests pass: known missing files return an error before CSV reads, backend requests, or publication; existing and undetermined checks pass.",
    "evidence": [
      "apps/backend/internal/mcp/server/rich_output_files_test.go"
    ],
    "sha256": {
      "apps/backend/internal/mcp/server/rich_output_files_test.go": "15b4cca92d368b9ffc6558e995efb8a7a4676be238e20b12f7fe21af02703af2"
    },
    "verdict": "pass",
    "resolution": "Reran the focused MCP tests against the current work order inputs."
  },
  {
    "id": "deleted-after-publish",
    "attempt": 3,
    "revision": "b7c82c7569b5ee1495c9c292e04481cdcbb12d63 (dirty)",
    "digest": "7e0bff3e9f41057ee415d02cae430e8e712b202c3c441745a711818800817401",
    "observed": "Managed Chromium and mobile-chrome Codex rich-output journeys pass. After reload, the deleted file shows its missing-file state while the other preview remains available.",
    "evidence": [
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go",
      "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts",
      "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-deleted-file.png",
      "apps/web/.pr-assets-history/plan-review-evidence/05-phone-deleted-file.png"
    ],
    "sha256": {
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go": "37ee3fca865711e152417769b3676420982a4ba93544f50ede9327a0be9f540b",
      "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts": "a8cb0d6fe9c9e067d36b2eb8f6be3b77cf80e8f819ce5b42f5b4c431b0267bba",
      "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-deleted-file.png": "7dfeebd878f04bacb96429acbf7444b5da3d0c158702dbf5382e0d175ee7b24c",
      "apps/web/.pr-assets-history/plan-review-evidence/05-phone-deleted-file.png": "fc04ba2fdc98789a8c89389715597c95a42fb0a28446b95316510cc906d0665f"
    },
    "verdict": "pass",
    "review": {
      "desktop/deleted-file": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-deleted-file.png",
        "simplicity_verdict": "pass",
        "simplicity": "The missing file stays inside its existing card and the available preview remains separate.",
        "visual_verdict": "pass",
        "visual": "Both file titles and the missing-file message are readable without clipping at desktop width."
      },
      "phone/deleted-file": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/05-phone-deleted-file.png",
        "simplicity_verdict": "pass",
        "simplicity": "The two existing file cards keep their established actions and show the missing file state plainly.",
        "visual_verdict": "pass",
        "visual": "The cards and missing-file message remain legible in the narrow chat layout."
      }
    },
    "resolution": "Repeated the desktop and phone journeys with fresh captures after the mock and helper inputs changed."
  },
  {
    "id": "reject-before-publish",
    "attempt": 4,
    "revision": "15f3e305c847b3c3104348f0f7b0687a8521f79f (dirty)",
    "digest": "31d08cc5f699ea658f0211bdfa68f1c10360656d53dcf2a36948df2e6beb75eb",
    "observed": "Full mcp/server package tests pass on the corrected candidate; known missing files return a tool error before CSV reads, backend requests, or publication, while existing and undetermined files remain accepted.",
    "evidence": [
      "apps/backend/internal/mcp/server/rich_output_files_test.go"
    ],
    "sha256": {
      "apps/backend/internal/mcp/server/rich_output_files_test.go": "15b4cca92d368b9ffc6558e995efb8a7a4676be238e20b12f7fe21af02703af2"
    },
    "verdict": "pass",
    "resolution": "Reran after reviewer corrections changed the declared MCP and guidance inputs."
  },
  {
    "id": "deleted-after-publish",
    "attempt": 4,
    "revision": "15f3e305c847b3c3104348f0f7b0687a8521f79f (dirty)",
    "digest": "31d08cc5f699ea658f0211bdfa68f1c10360656d53dcf2a36948df2e6beb75eb",
    "observed": "Fresh managed chromium and mobile-chrome Codex rich-output cases pass. After reload, each shows the deleted preview as unavailable while the generated preview remains visible.",
    "evidence": [
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go",
      "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts",
      "apps/web/e2e/tests/chat/codex-rich-output.spec.ts",
      "apps/web/e2e/tests/chat/mobile-codex-rich-output.spec.ts",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-codex-preview.png",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-deleted-file.png",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-codex-preview.png",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-deleted-file.png"
    ],
    "sha256": {
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go": "37ee3fca865711e152417769b3676420982a4ba93544f50ede9327a0be9f540b",
      "apps/web/e2e/tests/chat/codex-rich-output-helpers.ts": "a8cb0d6fe9c9e067d36b2eb8f6be3b77cf80e8f819ce5b42f5b4c431b0267bba",
      "apps/web/e2e/tests/chat/codex-rich-output.spec.ts": "a3108f798221d6009258af80f73750393d5ed79a0c62cdd5ed0fbdccf7189fcf",
      "apps/web/e2e/tests/chat/mobile-codex-rich-output.spec.ts": "335dae8f1116f9da5c74af170431285f88bfc592bb34cd464ec600c6eb0cf33e",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-codex-preview.png": "83b3a365930e9e5e21997f23921e58fd57b481f0c2167fba84d47217a4de5a20",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-deleted-file.png": "83b3a365930e9e5e21997f23921e58fd57b481f0c2167fba84d47217a4de5a20",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-codex-preview.png": "2454282362d48c5e01506239729e59b8bffd79ee88f70854f9f6881b71946c5e",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-deleted-file.png": "fc04ba2fdc98789a8c89389715597c95a42fb0a28446b95316510cc906d0665f"
    },
    "verdict": "pass",
    "resolution": "Reran both Codex browser specs after reviewer corrections changed shared inputs.",
    "review": {
      "desktop/deleted-file": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-deleted-file.png",
        "simplicity_verdict": "pass",
        "simplicity": "The generated preview stays available beside one clear missing-file state.",
        "visual_verdict": "pass",
        "visual": "Both cards and the unavailable message fit and read clearly at desktop width."
      },
      "phone/deleted-file": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/06-phone-deleted-file.png",
        "simplicity_verdict": "pass",
        "simplicity": "The generated preview stays available beside one clear missing-file state.",
        "visual_verdict": "pass",
        "visual": "Both cards and the unavailable message remain legible in the phone layout."
      }
    }
  }
]
```
