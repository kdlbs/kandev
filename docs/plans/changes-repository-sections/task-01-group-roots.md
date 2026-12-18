---
id: "01-group-roots"
specification_version: 1
title: "Group Changes by repository"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-CHANGES-ROOTS-001
acceptance_criteria:
  - AC-UI-CHANGES-ROOTS-001.1
  - AC-UI-CHANGES-ROOTS-001.2
  - AC-UI-CHANGES-ROOTS-001.3
  - AC-UI-CHANGES-ROOTS-001.4
  - AC-UI-CHANGES-ROOTS-001.5
system_design:
  - ../../specs/ui/system-design/changes-repository-sections.md
---

# Task 01: Group Changes by repository

## Summary

Build the root hierarchy in the shared timeline. Preserve existing
single-root interactions and expose each matched PR in its header.

## In scope

Group local and history rows before virtualization. Connect existing scoped
handlers, keyboard focus, translated labels in all locales and mobile controls.

## Out of scope

Backend, PR synchronization, new Git actions and changing the saved layout.

## Acceptance

- Render populated sections in the right root with independent disclosure.
- Preserve exact diff, PR and mutation targets through refresh and retry.
- Keep desktop keyboard and phone touch paths usable in one scroll region.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview). UI-01: Task Changes for one root,
AC-UI-CHANGES-ROOTS-001.1. UI-02: Task Changes for multiple roots,
AC-UI-CHANGES-ROOTS-001.2 through AC-UI-CHANGES-ROOTS-001.5.
Keep the current root visible above scrolling trees. Values are examples.

```text
UI-01                    UI-02 Desktop                 UI-02 Phone
v Staged (1) Commit      v core       #5987 Merged     v core   #5987 Merged
  v src                    v Staged (1) Commit           v Staged Commit [...]
      a.go                   v src                         v src
v Unstaged Stage all             a.go                          a.go
  v docs                   > Unstaged Stage all          > Unstaged Stage all
      plan.md              > Commits (10)                > Commits (10)
                         v plugin        #22 Draft     > plugin    #22 Draft
                           v Commits (22)
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "docs/public/sessions-and-review.md",
    "apps/web/components/task/changes-panel-body-context.test.tsx",
    "apps/web/components/task/changes-panel-body-props.ts",
    "apps/web/components/task/changes-panel-data.tsx",
    "apps/web/components/task/changes-panel-group-header.tsx",
    "apps/web/components/task/changes-panel-helpers.test.ts",
    "apps/web/components/task/changes-panel-helpers.ts",
    "apps/web/components/task/changes-panel-repo-groups.tsx",
    "apps/web/components/task/changes-panel-timeline-content.tsx",
    "apps/web/components/task/changes-panel-timeline-history.test.tsx",
    "apps/web/components/task/changes-panel-timeline-history.tsx",
    "apps/web/components/task/changes-panel-timeline-types.ts",
    "apps/web/components/task/changes-root-header.tsx",
    "apps/web/components/task/changes-root-pull-requests.ts",
    "apps/web/components/task/changes-timeline-history-model.ts",
    "apps/web/components/task/changes-timeline-history-row.tsx",
    "apps/web/components/task/changes-timeline-model.test.ts",
    "apps/web/components/task/changes-timeline-model.ts",
    "apps/web/components/task/changes-timeline-viewport-groups.ts",
    "apps/web/components/task/changes-timeline-viewport.tsx",
    "apps/web/components/task/changes-timeline-working-tree.test.tsx",
    "apps/web/components/task/changes-timeline-working-tree.tsx",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/git-helper.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/git/changes-history-regression-helpers.ts",
    "apps/web/e2e/tests/git/changes-history-regression.spec.ts",
    "apps/web/e2e/tests/git/changes-panel-multi-repo-indent.spec.ts",
    "apps/web/e2e/tests/git/changes-panel-roots.ts",
    "apps/web/e2e/tests/git/changes-panel-section-order.spec.ts",
    "apps/web/e2e/tests/git/large-changes-virtualization.spec.ts",
    "apps/web/e2e/tests/task/mobile-changes-panel.spec.ts"
  ],
  "scenarios": [
    {
      "id": "identity",
      "ac": [
        "AC-UI-CHANGES-ROOTS-001.1",
        "AC-UI-CHANGES-ROOTS-001.2",
        "AC-UI-CHANGES-ROOTS-001.3",
        "AC-UI-CHANGES-ROOTS-001.4"
      ],
      "owner": "01-group-roots",
      "setup": "Duplicate paths and two PRs for one root plus an unresolved ID",
      "action": "Build rows, reorder and refilter",
      "expected": "Distinct keys, both PRs retained, no fallback to another root",
      "check": "Vitest model and helper cases named in plan",
      "surfaces": [],
      "cadence": "early"
    },
    {
      "id": "local",
      "ac": [
        "AC-UI-CHANGES-ROOTS-001.1"
      ],
      "owner": "01-group-roots",
      "setup": "Single root with nested edits",
      "action": "Stage one file then all",
      "expected": "Only populated trees shown, correct counts, icons, stats and paths",
      "check": "Section order and mobile panel suites, inspect UI-01",
      "surfaces": [
        "desktop/unstaged",
        "desktop/mixed",
        "desktop/staged",
        "phone/unstaged",
        "phone/mixed",
        "phone/staged"
      ],
      "cadence": "focused"
    },
    {
      "id": "roots",
      "ac": [
        "AC-UI-CHANGES-ROOTS-001.2",
        "AC-UI-CHANGES-ROOTS-001.3",
        "AC-UI-CHANGES-ROOTS-001.5"
      ],
      "owner": "01-group-roots",
      "setup": "Two worktrees sharing a path, partial staging, long names and linked PRs",
      "action": "Toggle independently, follow PR, open diff, stage all, unstage all and commit in one root",
      "expected": "Correct href, status and diff. Only selected index and HEAD change. Actions stay reachable",
      "check": "Multi-repo and mobile panel suites, verify git status --porcelain and git rev-parse HEAD in both roots after each step and review UI-02",
      "surfaces": [
        "desktop/expanded",
        "desktop/collapsed",
        "phone/expanded",
        "phone/collapsed"
      ],
      "cadence": "focused"
    },
    {
      "id": "recovery",
      "ac": [
        "AC-UI-CHANGES-ROOTS-001.3",
        "AC-UI-CHANGES-ROOTS-001.4",
        "AC-UI-CHANGES-ROOTS-001.5"
      ],
      "owner": "01-group-roots",
      "setup": "Clean history root and dirty root with delayed PR data",
      "action": "Expand dirty history, filter, clear, refresh, fail staging and retry, restore metadata",
      "expected": "Initially collapsed dirty history, clean history accessible, expansion survives, feedback clears after retry, correct links return",
      "check": "Multi-repo and mobile panel suites, compare Git indexes and inspect recovered focus and links",
      "surfaces": [
        "desktop/pending",
        "desktop/failure",
        "desktop/recovered",
        "phone/pending",
        "phone/failure",
        "phone/recovered"
      ],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run identity first. The highest risk is staging the same relative path in
another root. Save both Git readbacks and browser reports for roots.
Use local test repositories and simulated PR responses. For each visual
state capture the panel and follow the shared UI review for nesting,
scrolling, keyboard or touch reachability and long names. Confirm the
second root remains usable after a failed action.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/changes-timeline-model.test.ts components/task/changes-panel-helpers.test.ts components/task/changes-timeline-working-tree.test.tsx components/task/changes-panel-timeline-history.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm run lint)
make build-web
make -C apps/backend build-agentctl build-kandev build-mock-agent
make -C apps/backend e2e-plugin-package build-e2e-delivery-fixture build-e2e-send-now-fixture
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --no-build --project chromium tests/git/changes-panel-section-order.spec.ts tests/git/changes-panel-multi-repo-indent.spec.ts tests/git/workspace-root-files.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --no-build --host --project chromium tests/git/large-changes-virtualization.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --no-build --host --project chromium tests/git/changes-history-regression.spec.ts)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --no-build --project mobile-chrome tests/task/mobile-changes-panel.spec.ts)
git diff --check
```

## Files likely touched

See scenario inputs. Include changes-timeline-working-tree.test.tsx,
changes-panel-timeline-history.test.tsx and large-changes-virtualization.spec.ts
in regression coverage. Update inputs for additional affected files before proof.

## Dependencies

None.

## Risks

Stale disclosure keys, duplicate PR associations and cross-root selection.

## Parallelism

sequential

## Inputs

Use the linked design, the existing ChangesWorkingTree renderer and the
multi-repository Git fixture. Reuse the mobile Changes entry and scroll owner.

## Results

```json
[
  {
    "id": "identity",
    "attempt": 1,
    "revision": "646780c2ebfc1aee72c57e29e9b9678f1246d198 + working tree",
    "digest": "8759f1022adb754b0f1f775d876d11b1c1af8759d3405fcc74781ab30c8fe4ff",
    "observed": "Separate selection keys for identical paths. Multiple PRs survive grouping and ambiguous links stay unassigned.",
    "evidence": [
      ".kandev/proof/unit9",
      ".kandev/proof/all9",
      ".kandev/proof/check9",
      ".kandev/proof/web9",
      ".kandev/proof/large3",
      ".kandev/proof/history",
      ".kandev/proof/public"
    ],
    "verdict": "pass",
    "sha256": {
      ".kandev/proof/unit9": "7aafa87bd0927596508bb343466e17e8cd8190cc7579b22b96683adb628ddb4e",
      ".kandev/proof/all9": "c4797eacf5a5b7ebccce0d498462aa2364ff02948a3f5c2837d7ff3b1d44789c",
      ".kandev/proof/check9": "1f86d5230979bafe198a7277e8e92ab6a373a8f2d1d324120342500abe2126e0",
      ".kandev/proof/web9": "b37f37506b3a4c13350d81f530447ef9f9ed5f43130cd11cf1a271e2e9f3012f",
      ".kandev/proof/large3": "f1591a99905f8f543fcb2024f96036fc62ad8fb2a1b1e87ec8c105079b356f7e",
      ".kandev/proof/history": "753fbc6aec60052fd05db6df7cbd0a8ba7af85c85c90eea9bbd81c262552554f",
      ".kandev/proof/public": "3e9af6387b7b85d93eb183e2f8a279e471d72b69b63adab13c29fe6ee8589a5b"
    }
  },
  {
    "id": "local",
    "attempt": 1,
    "revision": "646780c2ebfc1aee72c57e29e9b9678f1246d198 + working tree",
    "digest": "8759f1022adb754b0f1f775d876d11b1c1af8759d3405fcc74781ab30c8fe4ff",
    "observed": "One root moves from unstaged to mixed to staged with both files still reachable.",
    "evidence": [
      ".kandev/proof/desktop7",
      ".kandev/proof/mobile4"
    ],
    "verdict": "pass",
    "review": {
      "desktop/unstaged": {
        "capture": ".kandev/proof/d7/changes-panel-section-order--unstaged.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only Unstaged offers Stage all.",
        "visual_verdict": "pass",
        "visual": "File icons, names and line counts fit on one row."
      },
      "desktop/mixed": {
        "capture": ".kandev/proof/d7/changes-panel-section-order--mixed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both groups stay open so staging does not hide remaining edits.",
        "visual_verdict": "pass",
        "visual": "Staged sits above Unstaged. Counts and actions align."
      },
      "desktop/staged": {
        "capture": ".kandev/proof/d7/changes-panel-section-order--staged.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only Staged remains after Stage all.",
        "visual_verdict": "pass",
        "visual": "Both filenames remain visible below the commit control."
      },
      "phone/unstaged": {
        "capture": ".kandev/proof/m4/mobile-changes-panel--unstaged.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only Unstaged offers Stage all.",
        "visual_verdict": "pass",
        "visual": "File icons, names and line counts fit on one row."
      },
      "phone/mixed": {
        "capture": ".kandev/proof/m4/mobile-changes-panel--mixed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Both groups stay open so staging does not hide remaining edits. The menu keeps Unstage all within reach.",
        "visual_verdict": "pass",
        "visual": "Staged sits above Unstaged. Counts and actions align."
      },
      "phone/staged": {
        "capture": ".kandev/proof/m4/mobile-changes-panel--staged.png",
        "simplicity_verdict": "pass",
        "simplicity": "Only Staged remains after Stage all. The menu keeps Unstage all within reach.",
        "visual_verdict": "pass",
        "visual": "Both filenames remain visible below the commit control."
      }
    },
    "sha256": {
      ".kandev/proof/desktop7": "3625916fd6c61b69b1ac4adba866ad068fb38d32aeb04bee218a990dc8de077c",
      ".kandev/proof/mobile4": "300bc325f045e2db2e61f2adca2f6bd6f657fea518bbc2cdc84256eaefbe4b05",
      ".kandev/proof/d7/changes-panel-section-order--unstaged.png": "e84703d1f7ef431349275ed7697fffdd7c010bf689b144a46179339d5377be15",
      ".kandev/proof/d7/changes-panel-section-order--mixed.png": "7f941a2137ccf2ea569897fb62af31291d8d346cc18d54530459c58702527bbc",
      ".kandev/proof/d7/changes-panel-section-order--staged.png": "c8d99e3bf83375fa2646083554b1b706a01b95bed5380c9d9ae1eb38518e4ee7",
      ".kandev/proof/m4/mobile-changes-panel--unstaged.png": "401c02fb26e93429c4092d394498337ea7ce7ed98205f464fc02b2a0954a6efc",
      ".kandev/proof/m4/mobile-changes-panel--mixed.png": "7a4676c696763a1cd0efad710f2aeb2f2303fbe13c54edab71846dfeaf8ec362",
      ".kandev/proof/m4/mobile-changes-panel--staged.png": "c08965792cea782ccb82f52d62101f14789b4fa77a9958aced3c0afc659346eb"
    }
  },
  {
    "id": "roots",
    "attempt": 1,
    "revision": "646780c2ebfc1aee72c57e29e9b9678f1246d198 + working tree",
    "digest": "8759f1022adb754b0f1f775d876d11b1c1af8759d3405fcc74781ab30c8fe4ff",
    "observed": "Both linked PRs and independent toggles survived reload. The same file path showed 21 and 12 in the respective diffs. The first HEAD changed on commit while the second kept its HEAD and unstaged edit.",
    "evidence": [
      ".kandev/proof/desktop7",
      ".kandev/proof/mobile4"
    ],
    "verdict": "pass",
    "review": {
      "desktop/expanded": {
        "capture": ".kandev/proof/d7/changes-panel-multi-repo-indent--expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The two PRs are reachable without expanding history.",
        "visual_verdict": "pass",
        "visual": "The open and draft labels fit next to their numbers and both folders indent under each root."
      },
      "desktop/collapsed": {
        "capture": ".kandev/proof/d7/changes-panel-multi-repo-indent--collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Collapsing the first repository leaves the other editable.",
        "visual_verdict": "pass",
        "visual": "Both PRs remain visible on their header rows."
      },
      "phone/expanded": {
        "capture": ".kandev/proof/m4/mobile-changes-panel--expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The two PRs are reachable without expanding history.",
        "visual_verdict": "pass",
        "visual": "The open and draft labels fit next to their numbers and both folders indent under each root."
      },
      "phone/collapsed": {
        "capture": ".kandev/proof/m4/mobile-changes-panel--collapsed.png",
        "simplicity_verdict": "pass",
        "simplicity": "Collapsing the first repository leaves the other editable.",
        "visual_verdict": "pass",
        "visual": "Both PRs remain visible on their header rows."
      }
    },
    "sha256": {
      ".kandev/proof/desktop7": "3625916fd6c61b69b1ac4adba866ad068fb38d32aeb04bee218a990dc8de077c",
      ".kandev/proof/mobile4": "300bc325f045e2db2e61f2adca2f6bd6f657fea518bbc2cdc84256eaefbe4b05",
      ".kandev/proof/d7/changes-panel-multi-repo-indent--expanded.png": "f6b73de6cd787e8ef5c5d3d51c177d143da5918803ce48ebe9d52c6855bc633b",
      ".kandev/proof/d7/changes-panel-multi-repo-indent--collapsed.png": "946726057903e9e152ea6ed8bc80da3c04fcace915f0af7c687ba9c4afea9edc",
      ".kandev/proof/m4/mobile-changes-panel--expanded.png": "18f2e7c122dd683075f0a4f0a61fb3a30cbabb2666df3a29803841a2bed2b4aa",
      ".kandev/proof/m4/mobile-changes-panel--collapsed.png": "22799475a831f3a64e292956eda93a1c10950c99736e8d660e276bc77b49c68e"
    }
  },
  {
    "id": "recovery",
    "attempt": 1,
    "revision": "646780c2ebfc1aee72c57e29e9b9678f1246d198 + working tree",
    "digest": "8759f1022adb754b0f1f775d876d11b1c1af8759d3405fcc74781ab30c8fe4ff",
    "observed": "Search retained the explicit history expansion. A locked index kept MM status, retry staged the edit and Unstage all restored an unstaged edit. The second checkout remained clean.",
    "evidence": [
      ".kandev/proof/desktop7",
      ".kandev/proof/mobile4"
    ],
    "verdict": "pass",
    "review": {
      "desktop/pending": {
        "capture": ".kandev/proof/d7/changes-panel-multi-repo-indent--pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Git work and history stay available while PR links are missing.",
        "visual_verdict": "pass",
        "visual": "Commit rows remain indented below the local trees."
      },
      "desktop/failure": {
        "capture": ".kandev/proof/d7/changes-panel-multi-repo-indent--failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failure identifies the affected repository and retains the retry action.",
        "visual_verdict": "pass",
        "visual": "The error message leaves Stage all visible."
      },
      "desktop/recovered": {
        "capture": ".kandev/proof/d7/changes-panel-multi-repo-indent--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The PR links return after reload and the first history can be expanded.",
        "visual_verdict": "pass",
        "visual": "The header separates the PR state from file counts and commit actions."
      },
      "phone/pending": {
        "capture": ".kandev/proof/m4/mobile-changes-panel--pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "Git work and history stay available while PR links are missing.",
        "visual_verdict": "pass",
        "visual": "Commit rows remain indented below the local trees."
      },
      "phone/failure": {
        "capture": ".kandev/proof/m4/mobile-changes-panel--failure.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failure identifies the affected repository and retains the retry action.",
        "visual_verdict": "pass",
        "visual": "The error message leaves Stage all visible."
      },
      "phone/recovered": {
        "capture": ".kandev/proof/m4/mobile-changes-panel--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "The PR links return after reload and the first history can be expanded.",
        "visual_verdict": "pass",
        "visual": "The header separates the PR state from file counts and commit actions."
      }
    },
    "sha256": {
      ".kandev/proof/desktop7": "3625916fd6c61b69b1ac4adba866ad068fb38d32aeb04bee218a990dc8de077c",
      ".kandev/proof/mobile4": "300bc325f045e2db2e61f2adca2f6bd6f657fea518bbc2cdc84256eaefbe4b05",
      ".kandev/proof/d7/changes-panel-multi-repo-indent--pending.png": "f8c99848d7e29a007521dc63615ccf1e3f4ded9be35289320add8a25f6bd74a8",
      ".kandev/proof/d7/changes-panel-multi-repo-indent--failure.png": "832b72c6eb615c986ef6f54f7c9d57286dd6533626b49268f7653c279e704998",
      ".kandev/proof/d7/changes-panel-multi-repo-indent--recovered.png": "9f00a9e58e56e19e1cb6f61e29a0a50b6d140ab226612a74d45c7939c8728ea4",
      ".kandev/proof/m4/mobile-changes-panel--pending.png": "50f5fe6827b1ffcd29451f4c6aedb3864fe4da672e15fa2ba36dc7a2708395d7",
      ".kandev/proof/m4/mobile-changes-panel--failure.png": "e298c42c8e9937605399358cb0504614531d74621ef3413f5b08bbed74ed9f09",
      ".kandev/proof/m4/mobile-changes-panel--recovered.png": "d965e176315a29064c69919f22264c143f5130b61afc570cf0035c99142aeadd"
    }
  }
]
```
