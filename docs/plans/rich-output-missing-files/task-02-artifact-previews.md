---
id: "02-artifact-previews"
specification_version: 1
title: "Preview files from the task artifacts folder"
status: done
wave: 2
depends_on: ["01-reject-missing-files"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-RICH-OUTPUT-FILES-001
  - REQ-AGENTS-RICH-OUTPUT-FILES-002
  - REQ-AGENTS-RICH-OUTPUT-FILES-003
acceptance_criteria:
  - AC-AGENTS-RICH-OUTPUT-FILES-001.5
  - AC-AGENTS-RICH-OUTPUT-FILES-002.4
  - AC-AGENTS-RICH-OUTPUT-FILES-003.1
  - AC-AGENTS-RICH-OUTPUT-FILES-003.2
  - AC-AGENTS-RICH-OUTPUT-FILES-003.3
  - AC-AGENTS-RICH-OUTPUT-FILES-003.4
  - AC-AGENTS-RICH-OUTPUT-FILES-003.5
  - AC-AGENTS-RICH-OUTPUT-FILES-003.6
system_design:
  - ../../specs/agents/system-design/rich-output-file-references.md
---

# Task 02: Preview files from the task artifacts folder

## Summary

Make `.kandev-artifacts/` paths readable in single-repository tasks, as they already
are with several repositories. Teach agents the prefix and where paths start.

## In scope

- The shared folder lookup, the read fallback, plugin previews, and the rejected save.
- Tool guidance, agent instructions, the artifacts hint in the error, and public docs.
- The integrated browser journey.

## Out of scope

- Writes, file tree, search, Markdown links, and other files beside the checkout.

## Acceptance

- Content, CSV, download, the existence check and plugin previews read the same
  artifact, and a link that leaves the folder is refused.
- Saving an opened artifact fails and leaves the checkout unchanged.
- The generated guidance stays within 650 characters.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6565.json",
    "apps/backend/internal/system/storage/workspaces/marker.go",
    "apps/backend/cmd/mock-agent/scenarios.go",
    "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go",
    "apps/backend/internal/agent/runtime/lifecycle/task_artifacts_env.go",
    "apps/backend/internal/agent/runtime/lifecycle/task_artifacts_env_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_files.go",
    "apps/backend/internal/agentctl/server/process/workspace_files_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_file_save_target_test.go",
    "apps/backend/internal/agentctl/server/process/workspace_download_test.go",
    "apps/backend/internal/agentctl/server/process/file_preview.go",
    "apps/backend/internal/agentctl/server/process/manager_file_preview.go",
    "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go",
    "apps/backend/internal/agentctl/server/process/manager_rich_output_files.go",
    "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go",
    "apps/backend/internal/mcp/server/rich_output.go",
    "apps/backend/internal/mcp/server/rich_output_files.go",
    "apps/backend/internal/mcp/server/rich_output_files_test.go",
    "apps/backend/internal/mcp/server/rich_output_test.go",
    "apps/backend/internal/mcp/server/rich_output_catalog_v1.guidance.txt",
    "apps/backend/internal/mcp/server/rich_output_catalog_v1.schema.json",
    "apps/backend/internal/mcp/server/sysprompt_sync_test.go",
    "apps/backend/internal/sysprompt/sysprompt.go",
    "apps/backend/internal/sysprompt/builtin_packages.go",
    "apps/backend/internal/sysprompt/builtin_packages_test.go",
    "apps/web/lib/rich-output/catalog.ts",
    "apps/web/lib/rich-output/guidance.ts",
    "apps/web/lib/rich-output/guidance.test.ts",
    "apps/web/scripts/generate-rich-output-catalog.test.ts",
    "apps/web/e2e/tests/chat/rich-output-helpers.ts",
    "apps/web/e2e/tests/chat/rich-output.spec.ts",
    "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts",
    "docs/public/automation-and-mcp.md",
    "docs/public/operations.md"
  ],
  "scenarios": [
    {
      "id": "save-stays-out-of-checkout",
      "ac": ["AC-AGENTS-RICH-OUTPUT-FILES-003.5"],
      "owner": "02-artifact-previews",
      "setup": "A marked task root with one checkout and a text artifact in the sibling folder",
      "action": "Call ApplyFileDiff for the artifact with matching and stale hashes and desired content",
      "expected": "An error each time; the artifact is unchanged and the checkout has no .kandev-artifacts folder",
      "check": "Focused Go TestTaskArtifact tests in process",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "artifact-readers",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-FILES-003.1",
        "AC-AGENTS-RICH-OUTPUT-FILES-003.2",
        "AC-AGENTS-RICH-OUTPUT-FILES-003.3",
        "AC-AGENTS-RICH-OUTPUT-FILES-003.4"
      ],
      "owner": "02-artifact-previews",
      "setup": "Marked roots with one and two checkouts, an unmarked root, a same-named checkout file, a link that leaves the folder, and a linked folder",
      "action": "Read content, download, check existence and prepare a plugin preview",
      "expected": "Each reader returns the artifact as internal; the checkout file wins; links that escape and unmarked roots give the ordinary error",
      "check": "Focused Go TestTaskArtifact tests in process and lifecycle",
      "surfaces": []
    },
    {
      "id": "path-guidance",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-FILES-001.5",
        "AC-AGENTS-RICH-OUTPUT-FILES-003.6"
      ],
      "owner": "02-artifact-previews",
      "setup": "Regenerated catalog; workspaces with and without an artifacts folder",
      "action": "Read the schema, description, both agent instructions and the missing-file error",
      "expected": "Each names the starting directory and the prefix; the error names the prefix only when the folder is available; the description has at most 650 characters",
      "check": "Vitest guidance and catalog tests, rich-output:check, and Go RichOutput tests",
      "surfaces": []
    },
    {
      "id": "reject-then-show-artifact",
      "ac": [
        "AC-AGENTS-RICH-OUTPUT-FILES-002.4",
        "AC-AGENTS-RICH-OUTPUT-FILES-003.1",
        "AC-AGENTS-RICH-OUTPUT-FILES-003.2"
      ],
      "owner": "02-artifact-previews",
      "setup": "A worktree task with one repository and an image in its artifacts folder",
      "action": "Send a call with a missing file, then a call with the artifact path, open the file, and reload",
      "expected": "One card in total, which shows the image before and after reload; Open file shows the same image; the first call is a failed tool call",
      "check": "Managed Playwright rich-output specs plus UI review",
      "surfaces": ["desktop/artifact-preview", "phone/artifact-preview"]
    }
  ]
}
```

## Verification

The highest risk is a save that writes into the checkout, because `ApplyFileDiff`
falls back to writing the desired content. Prove that scenario first.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm run rich-output:generate && pnpm run rich-output:check)
(cd apps/backend && go test -trimpath ./internal/agentctl/server/process ./internal/agent/runtime/lifecycle -run 'TaskArtifact|RichOutputFile|FilePreview|ApplyFileDiff|FileDownload' -count=1)
(cd apps/backend && go test -trimpath ./internal/mcp/server ./internal/sysprompt -run 'RichOutput|Builtin' -count=1)
(cd apps/web && pnpm exec vitest run lib/rich-output/guidance.test.ts scripts/generate-rich-output-catalog.test.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --project chromium e2e/tests/chat/rich-output.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --reuse-build --project mobile-chrome e2e/tests/chat/mobile-rich-output.spec.ts)
```

## Files likely touched

- The scenario inputs above.

## Dependencies

Task 01, which introduces the error that this order extends.

## Risks

- The mock agent must write the image into the folder of a worktree that exists only
  after launch. Use its environment variable or the worktree path from the API.

## Parallelism

`sequential`

## Inputs

- [Task artifacts](../../specs/agents/system-design/rich-output-file-references.md#task-artifacts)
  and [Guidance](../../specs/agents/system-design/rich-output-file-references.md#guidance).
- `task_artifacts_env.go`: `taskArtifactsDir`, the marker rule to move.
- `workspace_files.go`: `withReadablePath`, `ApplyFileDiff`, `writeDesiredContent`.
- `manager_file_preview.go`: `PrepareFilePreviewMode` passes the selection root.
- `rich_output_files.go`: `richOutputFileChecker`, the interface that can also report
  whether the folder is available.
- `guidance.ts`: `presentation`. Proposed sentence: "FilePreview: session cwd or .kandev-artifacts/; multi-repo: set repo."
- `sysprompt_sync_test.go`: `TestRichOutputDocs_MakeExplicitAndCSVUseDiscoverable`
  pins the current phrases and a limit of 750 characters.
- `test-base.ts`: `worktreeExecutorProfileId`, used by `setup-script-progress.spec.ts`.

## Results

```json
[
  {
    "id": "save-stays-out-of-checkout",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty)",
    "digest": "d570498dbf29d29b22f65a75ded8fa757e6b79cd660e41d5f15c555787c5b16b",
    "observed": "Focused Go TaskArtifact tests pass for matching and stale hashes; both saves fail as read-only, artifact bytes remain unchanged, and no artifacts folder is written under the checkout.",
    "evidence": [
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go": "54c38263c31c8684265a60e39dc328380ba035798b5748369e0b846b2a9cdf7d"
    },
    "verdict": "pass"
  },
  {
    "id": "artifact-readers",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty)",
    "digest": "d570498dbf29d29b22f65a75ded8fa757e6b79cd660e41d5f15c555787c5b16b",
    "observed": "Focused Go process/lifecycle tests pass. Marked task artifacts are readable for content and download; existing checkout paths win; escaping symlinks are refused; plugin preview and RichOutputFileStatus read artifact images.",
    "evidence": [
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go",
      "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go",
      "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go": "bc06d0c619bcb4e1231c8b08a93a23303e61f7f73caeedf46683f03be0729cbe",
      "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go": "aa45ce68d0bdca8581a6eaa15d563070fc3c155478831ebef0473d9e94a09c5d",
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go": "54c38263c31c8684265a60e39dc328380ba035798b5748369e0b846b2a9cdf7d"
    },
    "verdict": "pass"
  },
  {
    "id": "path-guidance",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty)",
    "digest": "d570498dbf29d29b22f65a75ded8fa757e6b79cd660e41d5f15c555787c5b16b",
    "observed": "Generated catalog check, focused guidance/catalog Vitest, Go RichOutput/Builtin tests, public-doc validation, and spec validation pass. Guidance remains within the 650-character limit.",
    "evidence": [
      "apps/web/lib/rich-output/guidance.test.ts",
      "apps/backend/internal/mcp/server/rich_output_catalog_v1.guidance.txt",
      "docs/public/operations.md"
    ],
    "sha256": {
      "apps/backend/internal/mcp/server/rich_output_catalog_v1.guidance.txt": "4cf6def0af07141cf68220eddeba211925b4d71be0948ec5e0c016e085c18a96",
      "apps/web/lib/rich-output/guidance.test.ts": "4737ccdbdce5b46706ddbc4f61ff086545443f4d50df0d09af4b9b5c6aef85d4",
      "docs/public/operations.md": "8a793d1b9cc7c432fed44278e6f5977b7e60bbca9f0f6694d6dfce4ad7a71159"
    },
    "verdict": "pass"
  },
  {
    "id": "reject-then-show-artifact",
    "attempt": 1,
    "revision": "a26fdb844b8083e903c01b0070a37b7a1aa6788d (dirty)",
    "digest": "d570498dbf29d29b22f65a75ded8fa757e6b79cd660e41d5f15c555787c5b16b",
    "observed": "Managed Playwright chromium and mobile-chrome artifact journeys pass: the missing-file call publishes no card, an artifact-backed image preview appears, Open File displays it, and reload restores one card.",
    "evidence": [
      "apps/web/e2e/tests/chat/rich-output.spec.ts",
      "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts",
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go"
    ],
    "sha256": {
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go": "5649526522ffc8db19811f740fba69ce1184f2f4d4b4250e24196a16406f7b9c",
      "apps/web/.pr-assets-history/plan-review-evidence/02-desktop-artifact-preview.png": "a4fe5cd81cdf6e88b163ec81e2f174a07d9c6e05511452384cf5c3c2b8a18900",
      "apps/web/.pr-assets-history/plan-review-evidence/02-phone-artifact-preview.png": "b42a3d661e4c5b72c8d80a1b094b5487269d263831af12f2a7fbdff383b68610",
      "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts": "66aa24c2eef604db7f2dc329bde2ead37e09c41e7bebd235e1ed63b47e51e623",
      "apps/web/e2e/tests/chat/rich-output.spec.ts": "5a5754543b68ccd0e23376095c804a3dc36e2fcb277da629e142adb721c464d6"
    },
    "verdict": "pass",
    "review": {
      "desktop/artifact-preview": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/02-desktop-artifact-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The artifact uses the existing file-preview card and its established actions.",
        "visual_verdict": "pass",
        "visual": "The filename, preview, and actions are clearly visible without layout clipping."
      },
      "phone/artifact-preview": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/02-phone-artifact-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The artifact uses the existing compact file-preview card and its established actions.",
        "visual_verdict": "pass",
        "visual": "The filename, preview, and actions fit the phone layout and remain legible."
      }
    }
  },
  {
    "id": "save-stays-out-of-checkout",
    "attempt": 2,
    "revision": "bc4284cb9ea9f47822d64877b89aadd565eb3400 (dirty)",
    "digest": "f65422419a584b964933cbf91070d708290308012a8dd6d6aaa02de74797ad65",
    "observed": "QA: single-repository saves stay rejected without checkout writes. Fixed a regression that also rejected saves from the task root of a multi-repository task.",
    "evidence": [
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go": "15f8d1983231358b3cb61a5d48245664672987ca72e427550842ee77abc17072"
    },
    "verdict": "pass",
    "resolution": "Repeated after the QA fixes changed the declared inputs."
  },
  {
    "id": "artifact-readers",
    "attempt": 2,
    "revision": "bc4284cb9ea9f47822d64877b89aadd565eb3400 (dirty)",
    "digest": "f65422419a584b964933cbf91070d708290308012a8dd6d6aaa02de74797ad65",
    "observed": "QA: process and lifecycle tests pass. Fixed artifacts being reported as symlinks and a doubled slash being refused as traversal.",
    "evidence": [
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go",
      "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go",
      "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go": "bc06d0c619bcb4e1231c8b08a93a23303e61f7f73caeedf46683f03be0729cbe",
      "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go": "aa45ce68d0bdca8581a6eaa15d563070fc3c155478831ebef0473d9e94a09c5d",
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go": "15f8d1983231358b3cb61a5d48245664672987ca72e427550842ee77abc17072"
    },
    "verdict": "pass",
    "resolution": "Repeated after the QA fixes changed the declared inputs."
  },
  {
    "id": "path-guidance",
    "attempt": 2,
    "revision": "bc4284cb9ea9f47822d64877b89aadd565eb3400 (dirty)",
    "digest": "f65422419a584b964933cbf91070d708290308012a8dd6d6aaa02de74797ad65",
    "observed": "QA: instructions now tell agents to save in KANDEV_TASK_ARTIFACTS_DIR and preview by prefix, instead of saving in a relative folder. Catalog check, Vitest, Go prompt limits and sync tests pass.",
    "evidence": [
      "apps/web/lib/rich-output/guidance.test.ts",
      "apps/backend/internal/mcp/server/sysprompt_sync_test.go",
      "apps/backend/internal/sysprompt/builtin_packages_test.go"
    ],
    "sha256": {
      "apps/backend/internal/mcp/server/sysprompt_sync_test.go": "fba7b6d8e20aac0e0136960782b2c95c4d06ef41a4dc0fa89559c8d4427b0ed5",
      "apps/backend/internal/sysprompt/builtin_packages_test.go": "27a14aa4c4f0f2ee671417b15ee8a76534193f71ac72050217ef96e289064393",
      "apps/web/lib/rich-output/guidance.test.ts": "4737ccdbdce5b46706ddbc4f61ff086545443f4d50df0d09af4b9b5c6aef85d4"
    },
    "verdict": "pass",
    "resolution": "Repeated after the QA fixes changed the declared inputs."
  },
  {
    "id": "reject-then-show-artifact",
    "attempt": 2,
    "revision": "bc4284cb9ea9f47822d64877b89aadd565eb3400 (dirty)",
    "digest": "f65422419a584b964933cbf91070d708290308012a8dd6d6aaa02de74797ad65",
    "observed": "QA: chromium and mobile-chrome specs pass; one card before and after reload, Open file shows the image and no symlink label.",
    "evidence": [
      "apps/web/e2e/tests/chat/rich-output.spec.ts",
      "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts",
      "apps/web/.pr-assets-history/plan-review-evidence/04-desktop-artifact-open.png",
      "apps/web/.pr-assets-history/plan-review-evidence/04-phone-artifact-open.png"
    ],
    "sha256": {
      "apps/web/.pr-assets-history/plan-review-evidence/04-desktop-artifact-open.png": "e70c8c99fbfb8210d2b1f15e3293992f7ad50a39e14fc36c4ea0338e8e67e623",
      "apps/web/.pr-assets-history/plan-review-evidence/04-desktop-artifact-preview.png": "7c7f85e8b7f8ebbfd3d2f07a2ba56653148a690df00ad1ac9779c8a7c8e69f4d",
      "apps/web/.pr-assets-history/plan-review-evidence/04-phone-artifact-open.png": "4c975173d24c6f27189d5f28ba47bbbf5b165c7e19e1537454166ea601108381",
      "apps/web/.pr-assets-history/plan-review-evidence/04-phone-artifact-preview.png": "2340dc048c4795f3081df10697248b31bf3db90679c7cf88b9343d41ea3642f3",
      "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts": "042e1a84ae6527dd3b7bb422d070226027cf6cdeee96c27a0cdb111a78679a79",
      "apps/web/e2e/tests/chat/rich-output.spec.ts": "d61809db9d0c544d0d5bfc9324c8a8e0ff9c535d6fcec81ec4c2af72c5f80ead"
    },
    "verdict": "pass",
    "review": {
      "desktop/artifact-preview": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/04-desktop-artifact-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Uses the existing file card with no new controls.",
        "visual_verdict": "pass",
        "visual": "Title, path, image and actions are clear and unclipped."
      },
      "phone/artifact-preview": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/04-phone-artifact-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "Uses the existing phone card with no new controls.",
        "visual_verdict": "pass",
        "visual": "Path truncates cleanly and actions stay reachable on their own row."
      }
    },
    "resolution": "Repeated after the QA fixes changed the declared inputs."
  },
  {
    "id": "save-stays-out-of-checkout",
    "attempt": 3,
    "revision": "b7c82c7569b5ee1495c9c292e04481cdcbb12d63 (dirty)",
    "digest": "94e0a13e647260abe77fcea3918b5b9ff97145f7fccd1c07d63632c31f0844fb",
    "observed": "Focused process tests pass: single-repository artifact saves are rejected, artifact contents remain unchanged, and no artifacts folder is written into the checkout.",
    "evidence": [
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go": "15f8d1983231358b3cb61a5d48245664672987ca72e427550842ee77abc17072"
    },
    "verdict": "pass",
    "resolution": "Reran the focused process tests against the current inputs after the read-path fixes."
  },
  {
    "id": "artifact-readers",
    "attempt": 3,
    "revision": "b7c82c7569b5ee1495c9c292e04481cdcbb12d63 (dirty)",
    "digest": "94e0a13e647260abe77fcea3918b5b9ff97145f7fccd1c07d63632c31f0844fb",
    "observed": "Focused process and MCP tests pass: task artifacts remain readable for content, download, status and plugin previews; checkout paths win and escaping symlinks are refused.",
    "evidence": [
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go",
      "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go",
      "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go": "15f8d1983231358b3cb61a5d48245664672987ca72e427550842ee77abc17072",
      "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go": "6246c7ec7c374e659ffb976e0c275c82f1919407ee40ccec014beb4cca3d4ee1",
      "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go": "aa45ce68d0bdca8581a6eaa15d563070fc3c155478831ebef0473d9e94a09c5d"
    },
    "verdict": "pass",
    "resolution": "Reran the process checks with the current preview fallback and symlink handling."
  },
  {
    "id": "path-guidance",
    "attempt": 3,
    "revision": "b7c82c7569b5ee1495c9c292e04481cdcbb12d63 (dirty)",
    "digest": "94e0a13e647260abe77fcea3918b5b9ff97145f7fccd1c07d63632c31f0844fb",
    "observed": "Generated catalog check, focused Vitest, MCP and sysprompt tests, public-doc validation and spec validation pass; guidance remains within its 650-character limit.",
    "evidence": [
      "apps/web/lib/rich-output/guidance.test.ts",
      "apps/web/scripts/generate-rich-output-catalog.test.ts",
      "apps/backend/internal/mcp/server/rich_output_catalog_v1.guidance.txt",
      "apps/backend/internal/mcp/server/sysprompt_sync_test.go",
      "apps/backend/internal/sysprompt/builtin_packages_test.go",
      "apps/backend/internal/sysprompt/builtin_packages.go",
      "apps/backend/internal/sysprompt/sysprompt.go",
      "docs/public/operations.md",
      "docs/public/automation-and-mcp.md"
    ],
    "sha256": {
      "apps/web/lib/rich-output/guidance.test.ts": "c1e4e79b6e5638dd18cbe72c39c37739ce633af8fcdeb2fce14322acd868e31b",
      "apps/web/scripts/generate-rich-output-catalog.test.ts": "176c058f12c8c711dd021dbacba7a2e14b7ae5e2221dd1f1984f71e6d723efab",
      "apps/backend/internal/mcp/server/rich_output_catalog_v1.guidance.txt": "61b82b2557cee3af830cbd4ed7a8a410d816fee975b0d2121c661904322ca9ca",
      "apps/backend/internal/mcp/server/sysprompt_sync_test.go": "f1307532ed0acd657183a0a0249d6dfed0e63f7bd5e5267266f157297b287690",
      "apps/backend/internal/sysprompt/builtin_packages_test.go": "8912f8a643b3f19ebec1d41cbd23f53d1ca61f058f3916b9f139264565e32486",
      "apps/backend/internal/sysprompt/builtin_packages.go": "9981d9a7b779de6a014d0764d6657f741733633c123ea5c6e9b07e8cb576b875",
      "apps/backend/internal/sysprompt/sysprompt.go": "166870914fb169718fd97343083f857eb49fb75ccd82a56d3ce7e99ccf5abc4a",
      "docs/public/operations.md": "14d47dead69ca0d99d228f006df16f580bf863c0382f31a9ec03dd876653f89d",
      "docs/public/automation-and-mcp.md": "d0b9130ffce850266b667d300973975bdbfe95e2a849c58c8003ac38b39992a1"
    },
    "verdict": "pass",
    "resolution": "Updated one stale wording assertion to match the clarified save-directory and FilePreview reference guidance, then reran the affected test and validation checks."
  },
  {
    "id": "reject-then-show-artifact",
    "attempt": 3,
    "revision": "b7c82c7569b5ee1495c9c292e04481cdcbb12d63 (dirty)",
    "digest": "94e0a13e647260abe77fcea3918b5b9ff97145f7fccd1c07d63632c31f0844fb",
    "observed": "Fresh managed desktop and phone journeys pass: the real failed tool call exposes “File not found” and “Nothing was published,” one artifact card appears after the corrected call, and the opened artifact has no symlink label.",
    "evidence": [
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go",
      "apps/web/e2e/tests/chat/rich-output.spec.ts",
      "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts",
      "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-rejected-call.png",
      "apps/web/.pr-assets-history/plan-review-evidence/05-phone-rejected-call.png",
      "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-task-artifact-preview.png",
      "apps/web/.pr-assets-history/plan-review-evidence/05-phone-task-artifact-preview.png",
      "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-task-artifact-open.png",
      "apps/web/.pr-assets-history/plan-review-evidence/05-phone-task-artifact-open.png"
    ],
    "sha256": {
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go": "37ee3fca865711e152417769b3676420982a4ba93544f50ede9327a0be9f540b",
      "apps/web/e2e/tests/chat/rich-output.spec.ts": "b205acaa49bff1039f416abc19925198a0129d585a2dcb80e2522b7bad8d08ed",
      "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts": "8c365dc18da8fca874b5688dfa59819e325e19e53091c7e4407d92c551081c86",
      "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-rejected-call.png": "2416d12a00d830d5653892c17df0d045ec4443fb9c6a0f9d3f698886f0ae34cf",
      "apps/web/.pr-assets-history/plan-review-evidence/05-phone-rejected-call.png": "07c7fdf7c7d4efc434dc3c0bc06aae5dc0e4a5d8f7d8c79f1b6bf2c698c6130c",
      "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-task-artifact-preview.png": "d724fcdf9ec0a356cc7fd37f88ccb59f671b17f9d53c93e2fc46feacc31b0be3",
      "apps/web/.pr-assets-history/plan-review-evidence/05-phone-task-artifact-preview.png": "40173950987a8197af4db7f29d0d06b958516aef9db290c06ee7df88ac7e5e7d",
      "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-task-artifact-open.png": "d1bdafae6306d006d5f0c569776dfd3a832ab0e3ebd22489156fdefa86426d95",
      "apps/web/.pr-assets-history/plan-review-evidence/05-phone-task-artifact-open.png": "4c975173d24c6f27189d5f28ba47bbbf5b165c7e19e1537454166ea601108381"
    },
    "verdict": "pass",
    "review": {
      "desktop/artifact-preview": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/05-desktop-rejected-call.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failed call has one error trigger; the corrected call adds the only artifact card.",
        "visual_verdict": "pass",
        "visual": "The popover text is readable and the artifact card stays visible without clipping."
      },
      "phone/artifact-preview": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/05-phone-rejected-call.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failed call uses the existing error trigger and the corrected call leaves one artifact card.",
        "visual_verdict": "pass",
        "visual": "The drawer shows the full rejection text and close action at phone width."
      }
    },
    "resolution": "Attempt 2 proved the resulting card and image but did not prove the failed MCP tool call. This run emits an ACP ToolCall frame with the real rejection, then verifies its error text on desktop and phone before and after reload."
  },
  {
    "id": "save-stays-out-of-checkout",
    "attempt": 4,
    "revision": "15f3e305c847b3c3104348f0f7b0687a8521f79f (dirty)",
    "digest": "554bc8292ef2de5ff57f20579359dc985df6359bb244fae636f57a6331e96b2e",
    "observed": "Focused process and lifecycle tests pass: matching-hash and stale-hash saves of task artifacts are rejected, artifact contents remain unchanged, and no artifacts folder is created in the checkout.",
    "evidence": [
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go": "15f8d1983231358b3cb61a5d48245664672987ca72e427550842ee77abc17072"
    },
    "verdict": "pass",
    "resolution": "Reran the high-risk save case after reviewer corrections changed declared inputs."
  },
  {
    "id": "artifact-readers",
    "attempt": 4,
    "revision": "15f3e305c847b3c3104348f0f7b0687a8521f79f (dirty)",
    "digest": "554bc8292ef2de5ff57f20579359dc985df6359bb244fae636f57a6331e96b2e",
    "observed": "Focused process and lifecycle tests pass for task-root and multi-repository artifact reads, checkout-file precedence, escaping links, plugin previews, downloads, existence checks, and read-only saves.",
    "evidence": [
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go",
      "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go",
      "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go"
    ],
    "sha256": {
      "apps/backend/internal/agentctl/server/process/workspace_task_artifacts_test.go": "15f8d1983231358b3cb61a5d48245664672987ca72e427550842ee77abc17072",
      "apps/backend/internal/agentctl/server/process/manager_file_preview_test.go": "6246c7ec7c374e659ffb976e0c275c82f1919407ee40ccec014beb4cca3d4ee1",
      "apps/backend/internal/agentctl/server/process/manager_rich_output_files_test.go": "aa45ce68d0bdca8581a6eaa15d563070fc3c155478831ebef0473d9e94a09c5d"
    },
    "verdict": "pass",
    "resolution": "Reran reader and lifecycle coverage after reviewer corrections changed declared inputs."
  },
  {
    "id": "path-guidance",
    "attempt": 4,
    "revision": "15f3e305c847b3c3104348f0f7b0687a8521f79f (dirty)",
    "digest": "554bc8292ef2de5ff57f20579359dc985df6359bb244fae636f57a6331e96b2e",
    "observed": "Generated catalog check, guidance and catalog Vitest (6 tests), full sysprompt and mcp/server packages, public-doc tests and validation, docs index validation, and spec lint pass. Both prompt lines conditionally use the task artifact directory; tool guidance fits 650 characters and distinguishes checkout repo selection from task artifacts.",
    "evidence": [
      "apps/web/lib/rich-output/guidance.ts",
      "apps/web/lib/rich-output/guidance.test.ts",
      "apps/web/scripts/generate-rich-output-catalog.test.ts",
      "apps/backend/internal/mcp/server/rich_output_catalog_v1.guidance.txt",
      "apps/backend/internal/mcp/server/sysprompt_sync_test.go",
      "apps/backend/internal/sysprompt/builtin_packages_test.go",
      "docs/public/automation-and-mcp.md",
      "docs/public/operations.md"
    ],
    "sha256": {
      "apps/web/lib/rich-output/guidance.ts": "05de3151d6e7b5315fc01773d361cecc49abd805a7d1350ab25ce7d568530aaa",
      "apps/web/lib/rich-output/guidance.test.ts": "93d6adcb1c0f11953b07afd85fbfbf06b27158eb4b75264c466c40d9e05a8416",
      "apps/web/scripts/generate-rich-output-catalog.test.ts": "176c058f12c8c711dd021dbacba7a2e14b7ae5e2221dd1f1984f71e6d723efab",
      "apps/backend/internal/mcp/server/rich_output_catalog_v1.guidance.txt": "7335ccb2c986627ad90b0f40dad0be14d58221cc15390bd2d167cae68fe04f27",
      "apps/backend/internal/mcp/server/sysprompt_sync_test.go": "79ffc28cbabf5eef8501349a11244b13eac5f54977fd394eb295d41bf6552c49",
      "apps/backend/internal/sysprompt/builtin_packages_test.go": "8dbeb19eba71746bfb6b7545fad7ee8c4580a025ec90c7be8468030db34cf89f",
      "docs/public/automation-and-mcp.md": "7bddba9386d6fecd91b40ccf181e6e65efb0e12f00597f9f162b5db396e5f132",
      "docs/public/operations.md": "b9bdcff5c402e07db15fd292253899564ecd7adcac0559f73bee1e7964190ac3"
    },
    "verdict": "pass",
    "resolution": "Reran after the reviewer changes to both prompt lines, catalog guidance, and public docs."
  },
  {
    "id": "reject-then-show-artifact",
    "attempt": 4,
    "revision": "15f3e305c847b3c3104348f0f7b0687a8521f79f (dirty)",
    "digest": "554bc8292ef2de5ff57f20579359dc985df6359bb244fae636f57a6331e96b2e",
    "observed": "Fresh chromium and mobile-chrome artifact journeys pass: exactly one failed-call trigger and one artifact card appear before and after reload; opening the error shows the real File not found and Nothing was published rejection, and the artifact preview opens. The combined mobile run had one unrelated 1600x128 dialog-containment assertion fail by 1.63 px; its isolated rerun passed.",
    "evidence": [
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go",
      "apps/web/e2e/tests/chat/rich-output.spec.ts",
      "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-rejected-call.png",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-artifact-preview.png",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-artifact-open.png",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-rejected-call.png",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-artifact-preview.png",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-artifact-open.png"
    ],
    "sha256": {
      "apps/backend/cmd/mock-agent/scenarios_codex_rich_output.go": "37ee3fca865711e152417769b3676420982a4ba93544f50ede9327a0be9f540b",
      "apps/web/e2e/tests/chat/rich-output.spec.ts": "b205acaa49bff1039f416abc19925198a0129d585a2dcb80e2522b7bad8d08ed",
      "apps/web/e2e/tests/chat/mobile-rich-output.spec.ts": "8c365dc18da8fca874b5688dfa59819e325e19e53091c7e4407d92c551081c86",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-rejected-call.png": "b1536d337bbceae5a4d8d4704e2b245cf9fa87faf66878aefd3f32d4b059ed9c",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-artifact-preview.png": "22e88b70ad21fb9573dea1750569f97cf31f1a03e2bff63e4ca41d61b94364d6",
      "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-artifact-open.png": "4580ec2c58651a1c47dda7c69a75132ed8ff9d44e70d4f5a960eb0036b5901dc",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-rejected-call.png": "07c7fdf7c7d4efc434dc3c0bc06aae5dc0e4a5d8f7d8c79f1b6bf2c698c6130c",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-artifact-preview.png": "40173950987a8197af4db7f29d0d06b958516aef9db290c06ee7df88ac7e5e7d",
      "apps/web/.pr-assets-history/plan-review-evidence/06-phone-artifact-open.png": "4c975173d24c6f27189d5f28ba47bbbf5b165c7e19e1537454166ea601108381"
    },
    "verdict": "pass",
    "resolution": "Attempt 2 did not prove the failed-call portion. This attempt captures and asserts the real failed tool call on desktop and phone, then confirms one artifact card before and after reload.",
    "review": {
      "desktop/artifact-preview": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/06-desktop-artifact-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The artifact uses the existing file-preview card and its established actions.",
        "visual_verdict": "pass",
        "visual": "The artifact path, image, and actions are clear and unclipped at desktop width."
      },
      "phone/artifact-preview": {
        "capture": "apps/web/.pr-assets-history/plan-review-evidence/06-phone-artifact-preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The artifact uses the existing compact file-preview card and its established actions.",
        "visual_verdict": "pass",
        "visual": "The preview and actions fit the phone layout; the path truncates without clipping controls."
      }
    }
  }
]
```
