---
id: "05-parity"
specification_version: 1
title: "Integrate archives and remove superseded browser code"
status: pending
wave: 4
depends_on: ["01-projection", "02-commands", "03-mount", "04-archives"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLUGINS-FILES-001
  - REQ-PLUGINS-FILES-002
  - REQ-PLUGINS-FILES-003
  - REQ-PLUGINS-FILES-004
acceptance_criteria:
  - AC-PLUGINS-FILES-001.1
  - AC-PLUGINS-FILES-001.2
  - AC-PLUGINS-FILES-002.1
  - AC-PLUGINS-FILES-002.2
  - AC-PLUGINS-FILES-002.3
  - AC-PLUGINS-FILES-003.1
  - AC-PLUGINS-FILES-003.2
  - AC-PLUGINS-FILES-003.3
  - AC-PLUGINS-FILES-004.1
  - AC-PLUGINS-FILES-004.2
system_design:
  - ../../specs/plugins/system-design/files-providers.md
---

# Task 05 — Integrate archives and remove superseded browser code

## Summary

Install the exact archives in one host. Remove obsolete presentation bridges, unused imports and dependencies with native fallback intact.

## In scope

Use a test-only fixture to install, approve and choose the requested archive through existing flows before unchanged assertions. Assert the active identity to prevent silent fallback. Bind fixture receipts to source, manifest, archive and SDK digests. Record residual native dependencies and recovery criteria.

## Out of scope

Weakening regression assertions or retiring native.

## Acceptance

  - Official matches native. Custom retains every action, natural order, bounded rows and touch geometry.
  - Exactly one move commits. Turn streams to completion with original session, layout, draft, focus, selection, scroll and dirty content.
  - Authorized predecessor or native remains available with no resource growth, foreign changes or stale grants.

## ASCII UI preview

**UI-01 Desktop** Open Files in the saved panel. Keep the picker fixed above
the scrolling tree when choices exist. The menu shows provider attribution.

```text
Files              [View v] | Open diff
[Search] [+] [Collapse all] | dirty tab *
v api          +---------------------+
  v src        | Default             |
    main.go    | Official (Files)    |
               | Compact (Custom)    |
               +---------------------+
```

**UI-02 Phone and tablet** Use the current Files navigation and a touch
sheet over the browser. Pin the title, scroll choices, return focus on close.

```text
< Files          [View]
[Search]        [+] ...
v api / src
  main.go         [...]
+---------------------+
| View            [x] |
| Default             |
| Official (Files)    |
| Compact (Custom)    |
+---------------------+
```

**UI-03 Recovery** Both shells keep native rows usable below the host notice.

```text
View unavailable
[Retry] [Restore default]
v api
  main.go           [...]
```

Structure and host recovery are required. Labels, icons and spacing illustrate
localized UI Kit controls. No picker in the ordinary native-only path.
UI-01/02 cover AC-PLUGINS-FILES-003.1 and AC-PLUGINS-FILES-004.2.
UI-03 covers AC-PLUGINS-FILES-003.2. Check focus and retained context
under AC-PLUGINS-FILES-003.3 in the integrated run.
See the [combined preview](plan.md#ascii-ui-preview).
## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/packages/plugin-sdk/src/index.ts",
    "apps/web/lib/plugins/sdk-contract.test.ts",
    "apps/web/lib/ws/workspace-files.ts",
    "apps/backend/internal/agent/handlers/workspace_file_handlers.go",
    "apps/backend/internal/agent/handlers/files_projection_test.go",
    "apps/web/components/task/files-controller.ts",
    "apps/web/components/task/files-controller.test.ts",
    "apps/web/components/task/file-browser-tree-reader.ts",
    "apps/web/components/task/file-browser-data.ts",
    "apps/web/components/task/file-browser-search.ts",
    "apps/web/components/task/file-browser-tree-cache.ts",
    "apps/backend/internal/agent/handlers/files_commands.go",
    "apps/backend/internal/agent/handlers/files_commands_test.go",
    "apps/backend/internal/plugins/approval_service.go",
    "apps/backend/internal/agentctl/server/process/workspace_files.go",
    "apps/backend/internal/agentctl/server/process/files_commands_test.go",
    "apps/web/components/task/files-intents.ts",
    "apps/web/components/task/files-intents.test.ts",
    "apps/web/components/task/file-browser-actions.ts",
    "apps/web/components/task/file-browser-move.ts",
    "apps/web/hooks/use-file-operations.ts",
    "apps/web/lib/plugins/host.ts",
    "apps/web/lib/plugins/registry.ts",
    "apps/web/lib/plugins/host-lifecycle.test.ts",
    "apps/web/lib/plugins/registry-files-views.test.ts",
    "apps/web/components/task/files-panel.tsx",
    "apps/web/components/task/task-files-panel.tsx",
    "apps/web/components/task/file-browser.tsx",
    "apps/web/components/task/files-view-choice.tsx",
    "apps/web/e2e/tests/task/files-provider-choice.spec.ts",
    "apps/web/e2e/tests/task/mobile-files-provider-choice.spec.ts",
    "docs/public/plugins-authoring.md",
    "scripts/pluginsdk/pack-candidate.test.mjs",
    "apps/web/e2e/tests/task/file-tree-lazy-load.spec.ts",
    "apps/web/e2e/tests/task/file-tree-search.spec.ts",
    "apps/web/e2e/tests/task/file-tree-natural-order.spec.ts",
    "apps/web/e2e/tests/file-tree-multi-select.spec.ts",
    "apps/web/e2e/tests/task/file-tree-create.spec.ts",
    "apps/web/e2e/tests/task/file-tree-drag-drop.spec.ts",
    "apps/web/e2e/tests/task/file-editor-rename-continuity.spec.ts",
    "apps/web/e2e/tests/task/workspace-file-transfer.spec.ts",
    "apps/web/e2e/tests/task/file-tree-download.spec.ts",
    "apps/web/e2e/tests/task/large-file-tree-virtualization.spec.ts",
    "apps/web/e2e/tests/task/file-tree-chat-context.spec.ts",
    "apps/web/e2e/tests/task/file-tree-path-copy.spec.ts",
    "apps/web/e2e/tests/task/file-tree-rename.spec.ts",
    "apps/web/e2e/tests/task/file-tree-sorting.spec.ts",
    "apps/web/e2e/tests/task/mobile-large-file-tree-virtualization.spec.ts",
    "apps/web/e2e/tests/task/mobile-file-confirmations.spec.ts",
    "apps/web/e2e/tests/task/mobile-file-tree-chat-context.spec.ts",
    "apps/web/e2e/tests/task/mobile-file-tree-path-copy.spec.ts",
    "apps/web/e2e/tests/task/mobile-file-tree-natural-order.spec.ts",
    "apps/web/e2e/tests/session/mobile-multi-repo-session-resume-recovery.spec.ts",
    "apps/web/e2e/tests/task/files-provider.spec.ts",
    "apps/web/e2e/tests/task/mobile-files-provider.spec.ts",
    "apps/web/package.json",
    "apps/pnpm-lock.yaml",
    "apps/web/e2e/playwright.config.ts",
    "apps/web/e2e/fixtures/files-provider.ts"
  ],
  "scenarios": [
    {
      "id": "parity",
      "ac": [
        "AC-PLUGINS-FILES-001.1",
        "AC-PLUGINS-FILES-001.2",
        "AC-PLUGINS-FILES-002.1",
        "AC-PLUGINS-FILES-002.2",
        "AC-PLUGINS-FILES-003.1",
        "AC-PLUGINS-FILES-004.2"
      ],
      "owner": "05-parity",
      "setup": "Same large local and remote multi-root tasks, saved layout and captured native baseline",
      "action": "Exercise the regression map with each view, including selection, editing, search, stale results, reconnect, drag, touch and transfer cancellation",
      "expected": "Official matches native. Custom retains every action, natural order, bounded rows and touch geometry.",
      "check": "Compare before and after screenshots, read counts, mounted rows and interaction latency on identical trees. Verify disk, viewer and Chat independently.",
      "surfaces": [
        "desktop/native",
        "desktop/official",
        "desktop/custom",
        "tablet/official",
        "tablet/custom",
        "phone/native",
        "phone/official",
        "phone/custom",
        "desktop/loading",
        "phone/empty",
        "phone/retry",
        "desktop/denied",
        "phone/denied"
      ],
      "cadence": "integrated"
    },
    {
      "id": "live-turn",
      "ac": [
        "AC-PLUGINS-FILES-002.3",
        "AC-PLUGINS-FILES-003.2",
        "AC-PLUGINS-FILES-003.3",
        "AC-PLUGINS-FILES-004.1"
      ],
      "owner": "05-parity",
      "setup": "Running turn with visible diff, dirty tab, rename draft, transfer and delayed accepted move",
      "action": "Switch official to custom to edited fork, lose reply, restore native, complete turn and reopen file",
      "expected": "Exactly one move commits. Turn streams to completion with original session, layout, draft, focus, selection, scroll and dirty content.",
      "check": "Files provider specs correlate turn events, process IDs, operation status, disk readback and tab contents across swaps.",
      "surfaces": [
        "desktop/switch",
        "tablet/switch",
        "phone/switch",
        "desktop/restored",
        "tablet/restored",
        "phone/restored"
      ],
      "cadence": "integrated"
    },
    {
      "id": "cycles",
      "ac": [
        "AC-PLUGINS-FILES-003.2",
        "AC-PLUGINS-FILES-003.3",
        "AC-PLUGINS-FILES-004.1"
      ],
      "owner": "05-parity",
      "setup": "Two workspaces and compatible and incompatible archives",
      "action": "Separately reload, upgrade, fail import and init, migrate or reject preferences, downgrade, revoke, disable, uninstall, crash and roll back. Repeat ten cycles.",
      "expected": "Authorized predecessor or native remains available with no resource growth, foreign changes or stale grants.",
      "check": "Compare listener, timer, subscription, handle and process counts after each settled cycle. Check source diff and old host detection.",
      "surfaces": [
        "desktop/rollback",
        "phone/rollback",
        "tablet/rollback",
        "desktop/crash",
        "phone/crash",
        "tablet/crash"
      ],
      "cadence": "integrated"
    }
  ]
}
```

## Verification

A silent fallback could make every parity check pass. Require the fixture to fail on missing archive, unexpected view or skipped case. Supply both archives and fork via fixture paths, capture tablet at 820x1180, desktop at 1440x900 and phone at 390x844. Test the released SDK and minimum host separately when available. Missing required proof stays blocked.

```bash
set -e
(cd apps/web && pnpm run build:vite)
for view in native official custom; do
  export KANDEV_TEST_FILES_VIEW="$view"
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/file-tree-lazy-load.spec.ts tests/task/file-tree-search.spec.ts tests/task/file-tree-natural-order.spec.ts tests/file-tree-multi-select.spec.ts tests/task/file-tree-create.spec.ts tests/task/file-tree-drag-drop.spec.ts tests/task/file-editor-rename-continuity.spec.ts tests/task/workspace-file-transfer.spec.ts tests/task/file-tree-download.spec.ts tests/task/large-file-tree-virtualization.spec.ts tests/task/file-tree-chat-context.spec.ts tests/task/file-tree-path-copy.spec.ts tests/task/file-tree-rename.spec.ts tests/task/file-tree-sorting.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-large-file-tree-virtualization.spec.ts tests/task/mobile-file-confirmations.spec.ts tests/task/mobile-file-tree-chat-context.spec.ts tests/task/mobile-file-tree-path-copy.spec.ts tests/task/mobile-file-tree-natural-order.spec.ts tests/session/mobile-multi-repo-session-resume-recovery.spec.ts
done
unset KANDEV_TEST_FILES_VIEW
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/task/files-provider.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/task/mobile-files-provider.spec.ts
```

Retain commands, exact input revisions, assertions and observed outcomes
with hashes under the private run directory. Reconcile inputs with actual
files before evidence capture. Inspect every declared surface using the [UI review](../../../.agents/skills/qa/references/ui-review.md). Record separate simplicity and visual quality verdicts and capture focus and touch behavior.

## Files likely touched

  - `apps/web/e2e/tests/task/files-provider-choice.spec.ts`
  - `apps/web/e2e/tests/task/mobile-files-provider-choice.spec.ts`
  - `apps/web/e2e/tests/task/files-provider.spec.ts`
  - `apps/web/e2e/tests/task/mobile-files-provider.spec.ts`
  - `apps/web/e2e/fixtures/files-provider.ts`

## Dependencies

01-projection, 02-commands, 03-mount, 04-archives. Apply the [entry gates](plan.md#decisions).

## Risks

A silent fallback could make every parity check pass.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/plugins/requirements/files-providers.md),
[design](../../specs/plugins/system-design/files-providers.md) and scenario inputs above.

## Results

Pending.
