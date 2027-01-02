---
id: "01-period"
specification_version: 1
title: "Recognize the OpenCode Go period notice"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-OPENCODE-CREDIT-001
acceptance_criteria:
  - AC-AGENTS-OPENCODE-CREDIT-001.10
system_design:
  - ../../specs/agents/system-design/opencode-credit-classification.md
---

# Task 01 – Recognize branded period notices

## Summary

Extend the existing period rule after reproducing the missed weekly quota.

## In scope

Use `opencode-acp`, streaming phase, RPC `-32603` and this prompt diagnostic.

> Internal error: OpenCode Go weekly usage limit reached. Switch to a free model, or turn on Extra Usage on the Go page in OpenCode Console to keep going

## Out of scope

No live calls, policy changes, frontend changes or new timers.

## Acceptance

Match the full and shortened notice with the existing period rule. Keep
unbranded notices and explicit reset hints working. Reject incomplete text and
ignore matching examples inside Markdown fenced blocks.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6616.json",
    "apps/backend/internal/agent/runtime/routingerr/rules.go",
    "apps/backend/internal/agent/runtime/routingerr/routingerr.go",
    "apps/backend/internal/agent/runtime/routingerr/opencode_go_usage_limit_test.go"
  ],
  "scenarios": [
    {
      "id": "period",
      "ac": ["AC-AGENTS-OPENCODE-CREDIT-001.10"],
      "owner": "01-period",
      "setup": "Captured prompt, first sentence alone, timed and unbranded controls, fenced branded example, product alone and generic internal error",
      "action": "Pass each diagnostic to routingerr.Classify",
      "expected": "Complete notices yield high-confidence hard quota with fallback and only explicit reset hints. Fenced examples and other negative controls do not yield quota.",
      "check": "TestClassify_OpenCodeGoUsageLimit cases with verbose failing and passing output",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the focused cases before and after the edit. Save verbose output for
both runs. Run the package once on the final inputs. Validate specs and the diff.

```bash
(cd apps/backend && go test -trimpath -count=1 -v ./internal/agent/runtime/routingerr -run TestClassify_OpenCodeGoUsageLimit)
(cd apps/backend && go test -trimpath -count=1 ./internal/agent/runtime/routingerr)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

Edit `rules.go` and `opencode_go_usage_limit_test.go` in the input package.
Update the owning requirements, system design, plan, work order, and release highlight.

## Dependencies

None.

## Risks

Avoid suspending healthy profiles. Test the same RPC code without exhaustion.

## Parallelism

`sequential`

## Inputs

Use the Classification section in the linked design. Extend the period
reset and unrelated text cases where possible. Assert the period rule ID.

## Results

```json
[
  {
    "id": "period",
    "attempt": 1,
    "revision": "e9e3e3f94621 plus working tree changes",
    "digest": "b27fbf7dd0d2ba9622e8936f6a1e4e1e1caf0e2e21e26838ae3b1c56d23ace92",
    "observed": "Both weekly notices returned agent_runtime_error. Existing period rule matched a branded weekly error inside a fenced example as quota, reproducing the review finding.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly/red.txt"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly/red.txt": "ac45b186367270ef6740be360aa815794c3a9cf116c7798a198fba088ff28309"
    },
    "verdict": "fail"
  },
  {
    "id": "period",
    "attempt": 2,
    "revision": "e9e3e3f94621 plus working tree changes",
    "digest": "6972abdd4b8b929f9b9feb62f361ec9dcac1331daee7713c13d125dbf4b944f6",
    "observed": "Both weekly notices returned hard quota with fallback and no reset hint. The prior run did not include a fenced branded example. Negative controls, reset coverage and the full routingerr package passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly/green.txt",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly/package.txt"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly/green.txt": "1ced7f3799b0ef0099d02fe05ea051a01fd71156711ed065dec8e8ccf6b88dcc",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly/package.txt": "d7d5982aa8020619c68c886dd11c23301f1a0676163e5c944a9f58f630047f6a"
    },
    "verdict": "pass",
    "resolution": "Allowed the optional OpenCode Go prefix in the period rule."
  },
  {
    "id": "period",
    "attempt": 3,
    "revision": "5e4c5453a07b plus PR-fixup changes",
    "digest": "de10197fc1c50a593b3c65d0284d960c9ce0c0b5763dca99dbf9a344ba497e4d",
    "observed": "The branded weekly notice inside a fenced example reproduced the false quota match before the fix. Fence-aware matching now preserves both positive quota cases and ignores fenced examples. The focused classifier cases, full routingerr package, documentation inventory, spec lint, gofmt and git diff checks passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/red-fenced.txt",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/green-focused.txt",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/package.txt",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/docs-validate.txt",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/spec-lint.txt",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/gofmt.txt",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/diff-check.txt",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/release-highlight.txt"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/red-fenced.txt": "4fe3be2c244264e76c42ad70822011298809774c36811b9681a28c83bd812ee4",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/green-focused.txt": "560790f2799aad92cbb7f30dcd3fa5f4669630fe23aeecf81f0f487d4512f282",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/package.txt": "c5d5a85b952e131ed31fb2ccd92444623b31e3652465afbb0332c808d205efff",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/docs-validate.txt": "3de6e9152c8a04fdceef2eccfa176bae62d9fedfcdc7be92234aef45f0206a54",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/gofmt.txt": "c26de83abdc9496cd1301470918ec39ecca1cf389ef0ae1c6504da1800d1c431",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/diff-check.txt": "c26de83abdc9496cd1301470918ec39ecca1cf389ef0ae1c6504da1800d1c431",
      "/home/worker/.cache/kdev-control/runs/task-92c35625-weekly-fixup/release-highlight.txt": "c26de83abdc9496cd1301470918ec39ecca1cf389ef0ae1c6504da1800d1c431"
    },
    "verdict": "pass",
    "resolution": "Made the period rule ignore Markdown fenced examples and recorded all validation results."
  }
]
```
