---
id: "01-read-by-position"
specification_version: 1
title: "Read diffs by hunk position"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-DIFF-CHANGED-LINES-001
acceptance_criteria:
  - AC-UI-DIFF-CHANGED-LINES-001.1
  - AC-UI-DIFF-CHANGED-LINES-001.2
system_design:
  - ../../specs/ui/system-design/diff-changed-lines.md
---

# Task 01: Read diffs by hunk position

## Scope and acceptance

- A comment on a removed or added line that starts with `--` or `++` quotes it.
- Comments and gutter marks below such a line keep their line numbers.
- The Monaco diff views show such a line.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/lib/diff/patch-lines.ts",
    "apps/web/lib/diff/adapter.ts",
    "apps/web/lib/diff/adapter.test.ts",
    "apps/web/components/editors/monaco/diff-viewer-helpers.ts",
    "apps/web/components/editors/monaco/diff-viewer-helpers.test.ts",
    "apps/web/components/editors/monaco/monaco-inline-diff.tsx",
    "apps/web/components/editors/monaco/use-monaco-editor-lsp.ts",
    "apps/web/components/editors/monaco/patch-gutter.test.ts",
    "apps/web/e2e/tests/git/diff-comment-dash-line.spec.ts"
  ],
  "scenarios": [
    {
      "id": "comment-quote",
      "owner": "01-read-by-position",
      "ac": ["AC-UI-DIFF-CHANGED-LINES-001.1"],
      "verification_kind": "simulated",
      "setup": "A task worktree where the line `-- seed data` was removed from seed.sql.",
      "action": "Comment on the removed line in the Changes diff and send a message.",
      "expected": "The message and the prompt that the agent receives quote `-- seed data`.",
      "check": "adapter.test.ts and diff-comment-dash-line.spec.ts.",
      "surfaces": []
    },
    {
      "id": "editor-sides",
      "owner": "01-read-by-position",
      "ac": ["AC-UI-DIFF-CHANGED-LINES-001.2"],
      "verification_kind": "simulated",
      "setup": "Diffs with changed lines that start with `--` and `++`.",
      "action": "Build the two sides for the Monaco diff views and the gutter marks.",
      "expected": "Both sides contain the lines, and the marks are on the right lines.",
      "check": "diff-viewer-helpers.test.ts and patch-gutter.test.ts.",
      "surfaces": []
    }
  ]
}
```

## Verification

```bash
pnpm --dir apps/web exec vitest run lib/diff components/editors/monaco components/diff
pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/git/diff-comment-dash-line.spec.ts
```

## Results

```json
[
  {
    "id": "comment-quote",
    "attempt": 1,
    "revision": "56f111875 + working tree",
    "digest": "bbea941a955c7cf8e79d27fb8d2ca8fda6a1750dd31e74271453d2e125de63e2",
    "proof_kind": "simulated",
    "observed": "Without the change two unit tests and the browser test failed, because the quote was missing or shifted. With it they pass, and the prompt that the mock agent repeats contains the removed line.",
    "commands": [
      "pnpm --dir apps/web exec vitest run lib/diff components/editors/monaco components/diff",
      "CAPTURE_PR_ASSETS=1 pnpm --dir apps/web e2e:run --host --shards 1 tests/git/diff-comment-dash-line.spec.ts -- --retries=0 --workers=1"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/diff-changed-lines/checks.log",
      "~/.cache/kdev-control/runs/diff-changed-lines/e2e.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/diff-changed-lines/checks.log": "32dc016ee34a3ca0be88c294237a1ebb9f268772b21539ccd226399ed09417fb",
      "~/.cache/kdev-control/runs/diff-changed-lines/e2e.log": "406564169a03f551c4310d92c13a48f124f99f1d1d9d2f624d8d9b864ffcad0b"
    },
    "verdict": "pass"
  },
  {
    "id": "editor-sides",
    "attempt": 1,
    "revision": "56f111875 + working tree",
    "digest": "bbea941a955c7cf8e79d27fb8d2ca8fda6a1750dd31e74271453d2e125de63e2",
    "proof_kind": "simulated",
    "observed": "Without the change the tests for the two sides and for the gutter marks failed. With it they pass.",
    "commands": [
      "pnpm --dir apps/web exec vitest run lib/diff components/editors/monaco components/diff"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/diff-changed-lines/checks.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/diff-changed-lines/checks.log": "32dc016ee34a3ca0be88c294237a1ebb9f268772b21539ccd226399ed09417fb"
    },
    "verdict": "pass"
  },
  {
    "id": "comment-quote",
    "attempt": 2,
    "revision": "d4b86bb6c + working tree",
    "digest": "8a6e043e0771409c77bfda02ed3f62376c8affc8168a33552977532b717b5279",
    "proof_kind": "simulated",
    "observed": "The browser test opens the Changes tab with clickTab and waits for the completed turn. It passes, and so do the 191 unit tests. The specification and diff gates pass.",
    "resolution": "Refreshed after review changes to the browser test.",
    "commands": [
      "pnpm --dir apps/web exec vitest run lib/diff components/editors/monaco components/diff",
      "pnpm --dir apps/web e2e:run --host --shards 1 tests/git/diff-comment-dash-line.spec.ts -- --retries=0 --workers=1",
      "python3 scripts/lint-spec-files.py --all",
      "git diff --check"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/diff-changed-lines/checks-2.log",
      "~/.cache/kdev-control/runs/diff-changed-lines/e2e-2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/diff-changed-lines/checks-2.log": "0d8d10dd2f9ca3c342803f1cdebec1a113cdda4b24a647162dfcb431201971ba",
      "~/.cache/kdev-control/runs/diff-changed-lines/e2e-2.log": "d8411e2de43a5f52a85a48ed216e3b587af27f635f7d8a56b2df73a787f7b264"
    },
    "verdict": "pass"
  },
  {
    "id": "editor-sides",
    "attempt": 2,
    "revision": "d4b86bb6c + working tree",
    "digest": "8a6e043e0771409c77bfda02ed3f62376c8affc8168a33552977532b717b5279",
    "proof_kind": "simulated",
    "observed": "Unchanged code. The 191 unit tests pass again.",
    "resolution": "Refreshed after review changes to the browser test.",
    "commands": [
      "pnpm --dir apps/web exec vitest run lib/diff components/editors/monaco components/diff"
    ],
    "evidence": [
      "~/.cache/kdev-control/runs/diff-changed-lines/checks-2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/diff-changed-lines/checks-2.log": "0d8d10dd2f9ca3c342803f1cdebec1a113cdda4b24a647162dfcb431201971ba"
    },
    "verdict": "pass"
  }
]
```
