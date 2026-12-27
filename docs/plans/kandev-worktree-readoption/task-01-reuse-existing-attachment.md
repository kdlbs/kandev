---
id: "01-reuse-existing-attachment"
specification_version: 1
title: "Reuse the existing attachment"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-AGENT-WORKTREE-ADOPTION-003
acceptance_criteria:
  - AC-TASKS-AGENT-WORKTREE-ADOPTION-003.1
system_design:
  - ../../specs/tasks/system-design/agent-worktree-adoption.md
---

# Task 01: Reuse the existing attachment

## Summary

Return the existing attachment when an agent reports a Kandev-created sibling.

## In scope

- Attachment lookup by repository, relative path, and branch slot.

## Out of scope

- Data repair, launch reuse rules, and adopted-worktree matching.

## Acceptance

- A repeated report returns `already_attached` and changes no row.
- An unidentifiable attachment or a different base is rejected and changes no row.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/plans/kandev-worktree-readoption/plan.md",
    "docs/specs/tasks/system-design/agent-worktree-adoption.md",
    "apps/backend/internal/task/service/service_worktree_adoption.go",
    "apps/backend/internal/task/service/service_worktree_adoption_test.go"
  ],
  "scenarios": [
    {
      "id": "kandev-sibling-report",
      "owner": "01-reuse-existing-attachment",
      "ac": ["AC-TASKS-AGENT-WORKTREE-ADOPTION-003.1"],
      "setup": "Task with a primary root and a Kandev-created sibling of the same repository.",
      "action": "Report the sibling path with and without a base branch.",
      "expected": "The existing attachment is returned or the report is rejected; stored rows stay unchanged.",
      "check": "TestAdoptWorktree_ReportedKandevCreatedSiblingIsNeverReadopted",
      "surfaces": []
    }
  ]
}
```

## Verification

On macOS, set `TMPDIR` to a path without symlinks. Three existing adoption tests
compare unresolved temporary paths.

```bash
(cd apps/backend && go test ./internal/task/service -run 'Adopt|Detach|WorktreeObserved|TaskWorkspaceRoot|Branch' -count=1)
bash scripts/lint-go-changed apps/backend/internal/task/service/service_worktree_adoption.go apps/backend/internal/task/service/service_worktree_adoption_test.go
```

## Files likely touched

- `apps/backend/internal/task/service/service_worktree_adoption.go`
- `apps/backend/internal/task/service/service_worktree_adoption_test.go`

## Dependencies

None.

## Results

Before the fix, all four cases failed: the report added a third attachment and
rewrote the Kandev-created inventory row. After the fix, they pass.

```json
[
  {
    "id": "kandev-sibling-report",
    "attempt": 1,
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "3619b0a4ce9923bb3ae68a847df73c5591cdde94ad57712a578c8b48d03038d1",
    "observed": "All four report cases passed with both stored rows unchanged. Related adoption, detach and branch tests passed; changed-file lint reported 0 issues.",
    "evidence": [
      "~/.cache/kdev-control/runs/kandev-worktree-readoption/focused.log",
      "~/.cache/kdev-control/runs/kandev-worktree-readoption/lint.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/kandev-worktree-readoption/focused.log": "d64d2a0628832ba246594fd51733a83f109a27013be02633460de005d116a8b9",
      "~/.cache/kdev-control/runs/kandev-worktree-readoption/lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "verdict": "pass"
  }
]
```
