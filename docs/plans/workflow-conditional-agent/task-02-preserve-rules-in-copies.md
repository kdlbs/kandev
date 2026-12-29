---
id: "02-preserve-rules-in-copies"
specification_version: 1
title: "Preserve rules in copied workflows"
status: done
wave: 2
depends_on: ["01-route-by-initial-agent"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-001
  - REQ-TASKS-WORKFLOW-CONDITIONAL-AGENT-003
acceptance_criteria:
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.4
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.1
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.2
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.3
  - AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.4
system_design:
  - ../../specs/tasks/system-design/workflow-conditional-agent.md
---

# Task 02: Preserve rules in copied workflows

## Summary

Carry rules through export, import, sync, workspace clone, and task transfer without leaking or guessing profile IDs.

## In scope

- Export version 5 with portable rule profiles.
- Import matching, dropped-rule warnings, and their localized rendering.
- Sync preflight and rebinding for rule profiles.
- Clone and transfer profile checks.
- First-step identity across workspace transfer.

## Out of scope

- Per-rule profile pickers during browser import.
- Changes to profile matching itself.

## Acceptance

- A round trip between workspaces binds the same rules with no source profile ID in the document.
- An unmatched rule warns on import and leaves a synced workflow unchanged.

## ASCII UI preview

### UI-04: Import warning

See the [plan](plan.md#ascii-ui-preview). AC 003.3.

```text
! Review Plan: no matching profile for tasks started with Codex.
  This rule will not be imported.
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/backendapp/workspace_clone.go",
    "apps/backend/internal/backendapp/workspace_clone_test.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules_cross_workflow_test.go",
    "apps/backend/internal/orchestrator/workflow_agent_rules_test.go",
    "apps/backend/internal/task/repository/sqlite/task_handoffs_cas.go",
    "apps/backend/internal/task/repository/sqlite/task_hierarchy_admission.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_agent_rules.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_lane_policy_test.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_profiles.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent.go",
    "apps/backend/internal/task/repository/sqlite/workflow_initial_agent_test.go",
    "apps/backend/internal/workflow/models/agent_rules.go",
    "apps/backend/internal/workflow/models/export.go",
    "apps/backend/internal/workflow/models/export_agent_rules.go",
    "apps/backend/internal/workflow/models/export_agent_rules_test.go",
    "apps/backend/internal/workflow/service/agent_rules_portability.go",
    "apps/backend/internal/workflow/service/agent_rules_portability_test.go",
    "apps/backend/internal/workflow/service/import_exclusion_advisor.go",
    "apps/backend/internal/workflow/service/import_profile_selection.go",
    "apps/backend/internal/workflow/service/service.go",
    "apps/backend/internal/workflow/service/sync_apply.go",
    "apps/backend/internal/workflow/service/sync_profile_preflight.go",
    "apps/web/app/settings/workspace/use-workflow-import.ts",
    "apps/web/components/author-exclusion-warning-list.test.tsx",
    "apps/web/components/author-exclusion-warning-list.tsx",
    "apps/web/e2e/tests/workflow/mobile-workflow-conditional-agent.spec.ts",
    "apps/web/e2e/tests/workflow/workflow-conditional-agent-helpers.ts",
    "apps/web/e2e/tests/workflow/workflow-conditional-agent.spec.ts",
    "apps/web/lib/types/author-exclusion.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/en/workflows.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/fr/workflows.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ja/workflows.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/ko/workflows.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pseudo/workflows.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/pt-pt/workflows.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-cn/workflows.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-hk/workflows.json",
    "apps/web/src/locales/zh-tw/task.json",
    "apps/web/src/locales/zh-tw/workflows.json",
    "docs/public/workflow-import-export.md"
  ],
  "scenarios": [
    {
      "id": "round-trip",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.2"
      ],
      "owner": "02-preserve-rules-in-copies",
      "setup": "a workflow with two rules",
      "action": "export, then parse as versions 4 and 5",
      "expected": "version 5 round-trips; version 4 rejects the action; no profile ID is exported",
      "check": "go test workflow/models",
      "surfaces": []
    },
    {
      "id": "import-unmatched",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.3"
      ],
      "owner": "02-preserve-rules-in-copies",
      "setup": "a document with one matching and one unmatched rule",
      "action": "preview and import",
      "expected": "the matching rule binds, the other is omitted with a named warning",
      "check": "go test workflow/service and vitest",
      "surfaces": [
        "desktop/import-warning",
        "phone/import-warning"
      ]
    },
    {
      "id": "sync-safe-failure",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.4"
      ],
      "owner": "02-preserve-rules-in-copies",
      "setup": "a synced workflow whose rule profile becomes ambiguous",
      "action": "synchronize",
      "expected": "the workflow is unchanged and the reason is reported",
      "check": "go test workflow/service",
      "surfaces": []
    },
    {
      "id": "clone-transfer",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.1"
      ],
      "owner": "02-preserve-rules-in-copies",
      "setup": "rules with eligible and ineligible profiles",
      "action": "duplicate, clone, and transfer",
      "expected": "eligible rules survive; ineligible profiles are rejected by the existing checks",
      "check": "go test backendapp and task/repository/sqlite",
      "surfaces": []
    },
    {
      "id": "transfer-first-step",
      "ac": [
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-001.4",
        "AC-TASKS-WORKFLOW-CONDITIONAL-AGENT-003.1"
      ],
      "owner": "02-preserve-rules-in-copies",
      "setup": "a task on its first step, and one past it, with a matching rule on that step in equivalent lanes",
      "action": "transfer, reload, resolve the current step, leave, and return",
      "expected": "the destination first step still uses the normal agent, later steps still apply rules, and session_id and agent_name are unchanged",
      "check": "go test task/repository/sqlite and orchestrator",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

The scenarios above list setup, action, and expected effect.

```bash
(cd apps/backend && go test -trimpath -run 'AgentRule|Export|Import|SyncProfile|WorkspaceClone|TaskTransfer' \
  ./internal/workflow/models ./internal/workflow/service ./internal/backendapp ./internal/task/repository/sqlite ./internal/orchestrator)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/author-exclusion-warning-list.test.tsx && pnpm run i18n:check && pnpm run i18n:parity)
git diff --check
```

## Files likely touched

- `apps/backend/internal/workflow/models/export.go`
- `apps/backend/internal/workflow/models/export_agent_rules_test.go`
- `apps/backend/internal/workflow/service/service.go`
- `apps/backend/internal/workflow/service/import_profile_selection.go`
- `apps/backend/internal/workflow/service/import_exclusion_advisor.go`
- `apps/backend/internal/workflow/service/sync_profile_preflight.go`
- `apps/backend/internal/workflow/service/sync_apply.go`
- `apps/backend/internal/workflow/service/agent_rules_portability_test.go`
- `apps/backend/internal/backendapp/workspace_clone.go`
- `apps/backend/internal/backendapp/workspace_clone_test.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_profiles.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_lane_policy_test.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer.go`
- `apps/backend/internal/task/repository/sqlite/task_transfer_agent_rules.go`
- `apps/web/components/author-exclusion-warning-list.tsx`
- `apps/web/components/author-exclusion-warning-list.test.tsx`
- `apps/web/src/locales/en/workflows.json`
- `apps/web/src/locales/*/workflows.json`

## Dependencies

Task 01.

## Risks

- The transfer preservation digest does not cover task metadata, so the test must assert the snapshot fields directly.
- Dropping the profile key alone would leave an invalid rule that fails validation, so remove the whole rule.
- The warning list was written for author exclusions; keep its existing codes unchanged.

## Parallelism

`sequential`

## Inputs

- [Requirements](../../specs/tasks/requirements/workflow-conditional-agent.md)
- [System design](../../specs/tasks/system-design/workflow-conditional-agent.md)
- `configure_session` rules and `WorkflowInitialSessionSnapshot` as patterns.

## Results

```json
[
  {
    "id": "round-trip",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "e35ed56229e5ce95433471d603fe23e0d16b4cdeb3ccb3c7e573678e3469ab72",
    "observed": "Version 5 exported descriptors without local IDs. The validation tests rejected old versions with rules and missing descriptors.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "import-unmatched",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "e35ed56229e5ce95433471d603fe23e0d16b4cdeb3ccb3c7e573678e3469ab72",
    "observed": "Import kept the locally matched rule. The unmatched family and step appeared in a warning on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2",
      "~/.cache/kdev-control/runs/conditional/web-final",
      "~/.cache/kdev-control/runs/conditional/desktop-run",
      "~/.cache/kdev-control/runs/conditional/phone-run"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c",
      "~/.cache/kdev-control/runs/conditional/web-final": "02cc2cb73fbf050e9f98223ab9ab6608986a383d873df1cac183d24a4e2172a9",
      "~/.cache/kdev-control/runs/conditional/desktop-run": "4a3f0f695dce6a3bb188045452fe031683a6c15484e1563a9e1133318504ddf9",
      "~/.cache/kdev-control/runs/conditional/phone-run": "f222ab0bb0a563b03d11e74866ee8464128f9e139058f962557fc17bd9e5525b",
      "~/.cache/kdev-control/runs/conditional/desktop-import-warning.png": "eafb3f46a9ee1063ad0b281eaeed548bad5158563605c0ffe373faf7536df5ed",
      "~/.cache/kdev-control/runs/conditional/phone-import-warning.png": "d3d65d6d952ab54d6711326abd5bf6ec07cc4e9fa259356af0f9d8666112ddff"
    },
    "review": {
      "desktop/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional/desktop-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning names the affected step and starting family.",
        "visual_verdict": "pass",
        "visual": "The warning has clear contrast and readable text inside the import view."
      },
      "phone/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional/phone-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning names the affected step and starting family.",
        "visual_verdict": "pass",
        "visual": "The warning has clear contrast and readable text inside the import view."
      }
    }
  },
  {
    "id": "sync-safe-failure",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "e35ed56229e5ce95433471d603fe23e0d16b4cdeb3ccb3c7e573678e3469ab72",
    "observed": "An ambiguous binding produced a warning and left the description unchanged. A retry with both bindings available stored both local IDs.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "clone-transfer",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "e35ed56229e5ce95433471d603fe23e0d16b4cdeb3ccb3c7e573678e3469ab72",
    "observed": "Clone and transfer tests checked profile admission on rule references and preserved allowed references.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "transfer-first-step",
    "attempt": 1,
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "e35ed56229e5ce95433471d603fe23e0d16b4cdeb3ccb3c7e573678e3469ab72",
    "observed": "SQLite transfer remapped the snapshot step and retained the session and family. Resolver tests separately checked the start-step exemption.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-final2"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-final2": "8c259b65a59ba813b4d83aab113a669d01a4644d5166d673cfe01277d3c1e66c"
    }
  },
  {
    "id": "round-trip",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "a47334591cabb2bdc433e22a15b152e8b523a6a0fbf2d41183c31e782bf41f94",
    "observed": "Version 5 exported descriptors without local IDs. The validation tests rejected old versions with rules and missing descriptors.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "import-unmatched",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "a47334591cabb2bdc433e22a15b152e8b523a6a0fbf2d41183c31e782bf41f94",
    "observed": "Import kept the locally matched rule. The unmatched family and step appeared in a warning on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh",
      "~/.cache/kdev-control/runs/conditional/web-refresh",
      "~/.cache/kdev-control/runs/conditional/desktop-refresh",
      "~/.cache/kdev-control/runs/conditional/phone-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1",
      "~/.cache/kdev-control/runs/conditional/web-refresh": "3852fd699bcdbd44167267193b1b3771b7dbfe2895391f01de7a8832407aecbf",
      "~/.cache/kdev-control/runs/conditional/desktop-refresh": "9e2148e4da2e29d7b881ec88c31c0d2b018a219873682f188d288d192a861878",
      "~/.cache/kdev-control/runs/conditional/phone-refresh": "fd5a8c899b7328fd09e92fc58aafb88828d5cbae118ef3d2cdea8f06a2324ccb",
      "~/.cache/kdev-control/runs/conditional/desktop-import-warning.png": "eafb3f46a9ee1063ad0b281eaeed548bad5158563605c0ffe373faf7536df5ed",
      "~/.cache/kdev-control/runs/conditional/phone-import-warning.png": "d3d65d6d952ab54d6711326abd5bf6ec07cc4e9fa259356af0f9d8666112ddff"
    },
    "review": {
      "desktop/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional/desktop-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning names the affected step and starting family.",
        "visual_verdict": "pass",
        "visual": "The warning has clear contrast and readable text inside the import view."
      },
      "phone/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional/phone-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "The warning names the affected step and starting family.",
        "visual_verdict": "pass",
        "visual": "The warning has clear contrast and readable text inside the import view."
      }
    }
  },
  {
    "id": "sync-safe-failure",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "a47334591cabb2bdc433e22a15b152e8b523a6a0fbf2d41183c31e782bf41f94",
    "observed": "An ambiguous binding produced a warning and left the description unchanged. A retry with both bindings available stored both local IDs.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "clone-transfer",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "a47334591cabb2bdc433e22a15b152e8b523a6a0fbf2d41183c31e782bf41f94",
    "observed": "Clone and transfer tests checked profile admission on rule references and preserved allowed references.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "transfer-first-step",
    "attempt": 2,
    "resolution": "Rechecked after guarding incomplete launch snapshots and aligning the dispatcher design.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "a47334591cabb2bdc433e22a15b152e8b523a6a0fbf2d41183c31e782bf41f94",
    "observed": "SQLite transfer remapped the snapshot step and retained the session and family. Resolver tests separately checked the start-step exemption.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional/backend-refresh"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional/backend-refresh": "6689d997d0159f01eb412916a3914796ddc32ce9623b1879d523f1c74a208bf1"
    }
  },
  {
    "id": "round-trip",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "adfc56ea3ac1755db12b88306f19881e2bb34ed21add53078275a9d1de3cf432",
    "observed": "Version 5 exported descriptors without local IDs. The validation tests rejected old versions with rules and missing descriptors.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages": "6ebac75a49ff1cfec79de093be059d9db63a116f9a46a021bb1ca490c745f4b5"
    }
  },
  {
    "id": "import-unmatched",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "adfc56ea3ac1755db12b88306f19881e2bb34ed21add53078275a9d1de3cf432",
    "observed": "Import kept the locally matched rule. The unmatched family and step appeared in a warning on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages",
      "~/.cache/kdev-control/runs/conditional-review/work/final/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages": "6ebac75a49ff1cfec79de093be059d9db63a116f9a46a021bb1ca490c745f4b5",
      "~/.cache/kdev-control/runs/conditional-review/work/final/vitest": "b5e46954c8f4d1f6996a24b6fb1723dfe73a7120d361b11394fe027593f3806e",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-desktop": "5f1d1d99dbc9b80f1f7b5677ffcabec70200ba365f0f6a428af4a4038f2b8537",
      "~/.cache/kdev-control/runs/conditional-review/work/final/e2e-phone": "b1d02aa414e3290a1a9e80420241954ba6c68eb2b32103159d609365b65ef3f3",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-import-warning.png": "eafb3f46a9ee1063ad0b281eaeed548bad5158563605c0ffe373faf7536df5ed",
      "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-import-warning.png": "d3d65d6d952ab54d6711326abd5bf6ec07cc4e9fa259356af0f9d8666112ddff"
    },
    "review": {
      "desktop/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/desktop-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning names the family, the step and the next action.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the warning and stays readable."
      },
      "phone/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/final/shots/phone-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning names the family, the step and the next action.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the warning and stays readable."
      }
    }
  },
  {
    "id": "sync-safe-failure",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "adfc56ea3ac1755db12b88306f19881e2bb34ed21add53078275a9d1de3cf432",
    "observed": "An ambiguous binding produced a warning and left the description unchanged. A retry with both bindings available stored both local IDs.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages": "6ebac75a49ff1cfec79de093be059d9db63a116f9a46a021bb1ca490c745f4b5"
    }
  },
  {
    "id": "clone-transfer",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "adfc56ea3ac1755db12b88306f19881e2bb34ed21add53078275a9d1de3cf432",
    "observed": "Clone and transfer tests checked profile admission on rule references and preserved allowed references.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages",
      "~/.cache/kdev-control/runs/conditional-review/work/final/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/packages": "6ebac75a49ff1cfec79de093be059d9db63a116f9a46a021bb1ca490c745f4b5",
      "~/.cache/kdev-control/runs/conditional-review/work/final/repository": "4e537a41a867b15350999404e9e0647838dde8ecdff9a2642e0c3a178d7be8d9"
    }
  },
  {
    "id": "transfer-first-step",
    "attempt": 3,
    "resolution": "Rechecked after recording the first agent that ran, honoring rules on moves to another workflow, and adding the step summary.",
    "revision": "1344827998eebb0c8d4360f71a19260f4f443616",
    "digest": "adfc56ea3ac1755db12b88306f19881e2bb34ed21add53078275a9d1de3cf432",
    "observed": "Transfer remapped the recorded step and retained the session and family. Resolver tests separately checked the start-step exemption.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/final/repository",
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/final/repository": "4e537a41a867b15350999404e9e0647838dde8ecdff9a2642e0c3a178d7be8d9",
      "~/.cache/kdev-control/runs/conditional-review/work/final/orchestrator": "d0e82ec1cb6337a6e77fc7e23bcd138904dd887a4a3fe4710ef254b6fd7035c4"
    }
  },
  {
    "id": "round-trip",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "Version 5 exported descriptors without local IDs. The validation tests rejected old versions with rules and missing descriptors.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages": "7023bf29310019900b94c6b9c4dd4d1910f5cb43e5b17296027714a4ba62d4df"
    }
  },
  {
    "id": "import-unmatched",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "Import kept the locally matched rule. The unmatched family and step appeared in a warning on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages": "7023bf29310019900b94c6b9c4dd4d1910f5cb43e5b17296027714a4ba62d4df",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/vitest": "5fcc52784916330db43eac06b7b0a0034e73470e357ec248b2512d3ecf1a1c20",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-desktop": "ab1462e48789d04761b7313e1977a76089eaaa736863d328ceb96709bf64f0ec",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/e2e-phone": "461feb34181acc69892637e25a351df1f17dddf035743aa8c248aad7959ef03a",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-import-warning.png": "eafb3f46a9ee1063ad0b281eaeed548bad5158563605c0ffe373faf7536df5ed",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-import-warning.png": "d3d65d6d952ab54d6711326abd5bf6ec07cc4e9fa259356af0f9d8666112ddff"
    },
    "review": {
      "desktop/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/desktop-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning names the family, the step and the next action.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the warning and stays readable."
      },
      "phone/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/rebase/shots/phone-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning names the family, the step and the next action.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the warning and stays readable."
      }
    }
  },
  {
    "id": "sync-safe-failure",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "An ambiguous binding produced a warning and left the description unchanged. A retry with both bindings available stored both local IDs.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages": "7023bf29310019900b94c6b9c4dd4d1910f5cb43e5b17296027714a4ba62d4df"
    }
  },
  {
    "id": "clone-transfer",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "Clone and transfer tests checked profile admission on rule references and preserved allowed references.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/packages": "7023bf29310019900b94c6b9c4dd4d1910f5cb43e5b17296027714a4ba62d4df",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository": "d0c138f7753b2b688cf95e2683f1ce135417d482a9ec5b28b9740aa21dca4038"
    }
  },
  {
    "id": "transfer-first-step",
    "attempt": 4,
    "resolution": "Rechecked after rebasing onto step profile pinning, where picked agents outrank rules and pinned tasks keep their rules.",
    "revision": "774ada2d9302dbb1514a8666312a9f4d5b05c987",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "Transfer remapped the recorded step and retained the session and family. Resolver tests separately checked the start-step exemption.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/repository": "d0c138f7753b2b688cf95e2683f1ce135417d482a9ec5b28b9740aa21dca4038",
      "~/.cache/kdev-control/runs/conditional-review/work/rebase/orchestrator": "d9db998c6d17007bb7301b3d2901daea9f96674df3b17b8a60f57f102f4f19de"
    }
  },
  {
    "id": "round-trip",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "Version 5 exported descriptors without local IDs. The validation tests rejected old versions with rules and missing descriptors.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages": "897cd9dd8a37c27e59ab188be664a935361742646ec67d9f92778a86d2dff25a"
    }
  },
  {
    "id": "import-unmatched",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "Import kept the locally matched rule. The unmatched family and step appeared in a warning on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages": "897cd9dd8a37c27e59ab188be664a935361742646ec67d9f92778a86d2dff25a",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/vitest": "a50401e7115d5094296059928eb69eae48a5f5d1bbb80df791756496d4fd6460",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-desktop": "ba18642fc9c6ff2f73e4195ec70e69f7eef43de836746f7ca9d8fc912de54a09",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/e2e-phone": "05bd18ce0b1d4586341e7ffa33f82ff16324a3a5c2f83fd263f047ac4bd86164",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-import-warning.png": "eafb3f46a9ee1063ad0b281eaeed548bad5158563605c0ffe373faf7536df5ed",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-import-warning.png": "d3d65d6d952ab54d6711326abd5bf6ec07cc4e9fa259356af0f9d8666112ddff"
    },
    "review": {
      "desktop/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/desktop-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning names the family, the step and the next action.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the warning and stays readable."
      },
      "phone/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr2/shots/phone-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning names the family, the step and the next action.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the warning and stays readable."
      }
    }
  },
  {
    "id": "sync-safe-failure",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "An ambiguous binding produced a warning and left the description unchanged. A retry with both bindings available stored both local IDs.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages": "897cd9dd8a37c27e59ab188be664a935361742646ec67d9f92778a86d2dff25a"
    }
  },
  {
    "id": "clone-transfer",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "Clone and transfer tests checked profile admission on rule references and preserved allowed references.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/packages": "897cd9dd8a37c27e59ab188be664a935361742646ec67d9f92778a86d2dff25a",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository": "fd332604e59497ba3915284d8856ab5b995273edf0298b83a4e80b54658fc5d1"
    }
  },
  {
    "id": "transfer-first-step",
    "attempt": 5,
    "resolution": "Rechecked after rebasing onto newer dependency-launch and pull-limit changes.",
    "revision": "91382c1f19d8dde3727706ed353d52f14d5866b8",
    "digest": "2fcb1dc1fbf6756f5d2507221e50414e6cbfa299cb65dcd1208670045c8bb633",
    "observed": "Transfer remapped the recorded step and retained the session and family. Resolver tests separately checked the start-step exemption.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/repository": "fd332604e59497ba3915284d8856ab5b995273edf0298b83a4e80b54658fc5d1",
      "~/.cache/kdev-control/runs/conditional-review/work/pr2/orchestrator": "a4413b134aa1a1f69fbb61c61f68f20eadd39bae86315488fe2faf3311f90ef9"
    }
  },
  {
    "id": "round-trip",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "ceded6f150a7d209e6358fab18270d2518c954624dc0434d0a14e49c51039106",
    "observed": "Version 5 exported descriptors without local IDs. The validation tests rejected old versions with rules and missing descriptors.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages": "071cfb89510277dc01c183e603e5df60225c9a784eb7f8680d4ceb182dad771d"
    }
  },
  {
    "id": "import-unmatched",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "ceded6f150a7d209e6358fab18270d2518c954624dc0434d0a14e49c51039106",
    "observed": "Import kept the locally matched rule. The unmatched family and step appeared in a warning on desktop and phone.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages": "071cfb89510277dc01c183e603e5df60225c9a784eb7f8680d4ceb182dad771d",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/vitest": "baf22a9c3630f6af48c7e61e28ac21b8243e527ee7d740c8c418a6be12e929dd",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-desktop": "b4b777fec44f33ea140fb59e3644c578aecf728345baa6d36c0cbfa247757a2c",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/e2e-phone": "7eacfcab1ec25aa357152b39f34e4abc000637baa478a6d16e0c22033aef984a",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-import-warning.png": "eafb3f46a9ee1063ad0b281eaeed548bad5158563605c0ffe373faf7536df5ed",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-import-warning.png": "d3d65d6d952ab54d6711326abd5bf6ec07cc4e9fa259356af0f9d8666112ddff"
    },
    "review": {
      "desktop/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/desktop-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning names the family, the step and the next action.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the warning and stays readable."
      },
      "phone/import-warning": {
        "capture": "~/.cache/kdev-control/runs/conditional-review/work/pr3/shots/phone-import-warning.png",
        "simplicity_verdict": "pass",
        "simplicity": "One warning names the family, the step and the next action.",
        "visual_verdict": "pass",
        "visual": "The text wraps inside the warning and stays readable."
      }
    }
  },
  {
    "id": "sync-safe-failure",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "ceded6f150a7d209e6358fab18270d2518c954624dc0434d0a14e49c51039106",
    "observed": "An ambiguous binding produced a warning and left the description unchanged. A retry with both bindings available stored both local IDs.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages": "071cfb89510277dc01c183e603e5df60225c9a784eb7f8680d4ceb182dad771d"
    }
  },
  {
    "id": "clone-transfer",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "ceded6f150a7d209e6358fab18270d2518c954624dc0434d0a14e49c51039106",
    "observed": "Clone and transfer tests checked profile admission on rule references and preserved allowed references.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/packages": "071cfb89510277dc01c183e603e5df60225c9a784eb7f8680d4ceb182dad771d",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository": "9bf6cc4ef0346edcfb475b307d2205347325dd53f326a58c27552e93e3cf69c2"
    }
  },
  {
    "id": "transfer-first-step",
    "attempt": 6,
    "resolution": "Rechecked after the conversation source fixes, the step editor redesign and a rebase.",
    "revision": "a1bdc0dc24fb4d70a00b0a3134cea8693bc5eb3e",
    "digest": "ceded6f150a7d209e6358fab18270d2518c954624dc0434d0a14e49c51039106",
    "observed": "Transfer remapped the recorded step and retained the session and family. Resolver tests separately checked the start-step exemption.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/repository": "9bf6cc4ef0346edcfb475b307d2205347325dd53f326a58c27552e93e3cf69c2",
      "~/.cache/kdev-control/runs/conditional-review/work/pr3/orchestrator": "ec94872bd0c58f70dfadcd408547f2919298c2d6db87e517f4782de4ca876330"
    }
  }
]
```
