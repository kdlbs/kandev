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
    "apps/web/e2e/tests/chat/agent-goal.spec.ts",
    "apps/web/e2e/tests/session/session-primary-removal.spec.ts",
    "apps/web/components/github/pr-task-icon.tsx",
    "apps/web/components/github/pr-task-status.ts",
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
    "apps/web/e2e/helpers/multi-pr-review.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/git/changes-history-regression-helpers.ts",
    "apps/web/e2e/tests/git/changes-history-regression.spec.ts",
    "apps/web/e2e/tests/git/changes-panel-multi-repo-indent.spec.ts",
    "apps/web/e2e/tests/git/changes-panel-roots.ts",
    "apps/web/e2e/tests/git/changes-panel-section-order.spec.ts",
    "apps/web/e2e/tests/git/large-changes-virtualization.spec.ts",
    "apps/web/e2e/tests/review/review-multi-pr.spec.ts",
    "apps/web/e2e/tests/review/mobile-review-multi-pr.spec.ts",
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
(cd apps/web && pnpm exec vitest run components/task/changes- components/github/pr-task- hooks/domains/session/branch-scoped-task-pr)
(cd apps/web && pnpm e2e:run --no-build --host --project chromium tests/task/add-workspace-sources.spec.ts -g 'adds a local repository and folder successively' --retries=0)
(cd apps/web && pnpm e2e:run --no-build --host --project mobile-chrome tests/review/mobile-review-multi-pr.spec.ts tests/task/mobile-live-repository-attachment.spec.ts --retries=0)
(cd apps/web && pnpm e2e:run --no-build --host --project chromium tests/chat/agent-goal.spec.ts -g 'keeps an active goal visible in task chat' --retries=0)
(cd apps/web && pnpm e2e:run --no-build --host --project chromium tests/review/review-multi-pr.spec.ts --retries=0)
(cd apps/web && pnpm e2e:run --no-build --host --project mobile-chrome tests/review/mobile-review-multi-pr.spec.ts --retries=0)
(cd apps/web && E2E_PORT_OFFSET=17 pnpm e2e:run --no-build --host --project chromium tests/session/session-primary-removal.spec.ts -g "settles .* removal on an ordinary foreground membership refresh" --repeat-each=3 --retries=0)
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
{"id":"identity","attempt":1,"revision":"646780c2ebfc1aee72c57e29e9b9678f1246d198 + working tree","digest":"8759f1022adb754b0f1f775d876d11b1c1af8759d3405fcc74781ab30c8fe4ff","observed":"Separate selection keys for identical paths. Multiple PRs survive grouping and ambiguous links stay unassigned.","evidence":[".kandev/proof/unit9",".kandev/proof/all9",".kandev/proof/check9",".kandev/proof/web9",".kandev/proof/large3",".kandev/proof/history",".kandev/proof/public"],"verdict":"pass","sha256":{".kandev/proof/unit9":"7aafa87bd0927596508bb343466e17e8cd8190cc7579b22b96683adb628ddb4e",".kandev/proof/all9":"c4797eacf5a5b7ebccce0d498462aa2364ff02948a3f5c2837d7ff3b1d44789c",".kandev/proof/check9":"1f86d5230979bafe198a7277e8e92ab6a373a8f2d1d324120342500abe2126e0",".kandev/proof/web9":"b37f37506b3a4c13350d81f530447ef9f9ed5f43130cd11cf1a271e2e9f3012f",".kandev/proof/large3":"f1591a99905f8f543fcb2024f96036fc62ad8fb2a1b1e87ec8c105079b356f7e",".kandev/proof/history":"753fbc6aec60052fd05db6df7cbd0a8ba7af85c85c90eea9bbd81c262552554f",".kandev/proof/public":"3e9af6387b7b85d93eb183e2f8a279e471d72b69b63adab13c29fe6ee8589a5b"}},
{"id":"local","attempt":1,"revision":"646780c2ebfc1aee72c57e29e9b9678f1246d198 + working tree","digest":"8759f1022adb754b0f1f775d876d11b1c1af8759d3405fcc74781ab30c8fe4ff","observed":"One root moves from unstaged to mixed to staged with both files still reachable.","evidence":[".kandev/proof/desktop7",".kandev/proof/mobile4"],"verdict":"pass","review":{"desktop/unstaged":{"capture":".kandev/proof/d7/changes-panel-section-order--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"desktop/mixed":{"capture":".kandev/proof/d7/changes-panel-section-order--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"desktop/staged":{"capture":".kandev/proof/d7/changes-panel-section-order--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."},"phone/unstaged":{"capture":".kandev/proof/m4/mobile-changes-panel--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"phone/mixed":{"capture":".kandev/proof/m4/mobile-changes-panel--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits. The menu keeps Unstage all within reach.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"phone/staged":{"capture":".kandev/proof/m4/mobile-changes-panel--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all. The menu keeps Unstage all within reach.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."}},"sha256":{".kandev/proof/desktop7":"3625916fd6c61b69b1ac4adba866ad068fb38d32aeb04bee218a990dc8de077c",".kandev/proof/mobile4":"300bc325f045e2db2e61f2adca2f6bd6f657fea518bbc2cdc84256eaefbe4b05",".kandev/proof/d7/changes-panel-section-order--unstaged.png":"e84703d1f7ef431349275ed7697fffdd7c010bf689b144a46179339d5377be15",".kandev/proof/d7/changes-panel-section-order--mixed.png":"7f941a2137ccf2ea569897fb62af31291d8d346cc18d54530459c58702527bbc",".kandev/proof/d7/changes-panel-section-order--staged.png":"c8d99e3bf83375fa2646083554b1b706a01b95bed5380c9d9ae1eb38518e4ee7",".kandev/proof/m4/mobile-changes-panel--unstaged.png":"401c02fb26e93429c4092d394498337ea7ce7ed98205f464fc02b2a0954a6efc",".kandev/proof/m4/mobile-changes-panel--mixed.png":"7a4676c696763a1cd0efad710f2aeb2f2303fbe13c54edab71846dfeaf8ec362",".kandev/proof/m4/mobile-changes-panel--staged.png":"c08965792cea782ccb82f52d62101f14789b4fa77a9958aced3c0afc659346eb"}},
{"id":"roots","attempt":1,"revision":"646780c2ebfc1aee72c57e29e9b9678f1246d198 + working tree","digest":"8759f1022adb754b0f1f775d876d11b1c1af8759d3405fcc74781ab30c8fe4ff","observed":"Both linked PRs and independent toggles survived reload. The same file path showed 21 and 12 in the respective diffs. The first HEAD changed on commit while the second kept its HEAD and unstaged edit.","evidence":[".kandev/proof/desktop7",".kandev/proof/mobile4"],"verdict":"pass","review":{"desktop/expanded":{"capture":".kandev/proof/d7/changes-panel-multi-repo-indent--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root."},"desktop/collapsed":{"capture":".kandev/proof/d7/changes-panel-multi-repo-indent--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows."},"phone/expanded":{"capture":".kandev/proof/m4/mobile-changes-panel--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root."},"phone/collapsed":{"capture":".kandev/proof/m4/mobile-changes-panel--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows."}},"sha256":{".kandev/proof/desktop7":"3625916fd6c61b69b1ac4adba866ad068fb38d32aeb04bee218a990dc8de077c",".kandev/proof/mobile4":"300bc325f045e2db2e61f2adca2f6bd6f657fea518bbc2cdc84256eaefbe4b05",".kandev/proof/d7/changes-panel-multi-repo-indent--expanded.png":"f6b73de6cd787e8ef5c5d3d51c177d143da5918803ce48ebe9d52c6855bc633b",".kandev/proof/d7/changes-panel-multi-repo-indent--collapsed.png":"946726057903e9e152ea6ed8bc80da3c04fcace915f0af7c687ba9c4afea9edc",".kandev/proof/m4/mobile-changes-panel--expanded.png":"18f2e7c122dd683075f0a4f0a61fb3a30cbabb2666df3a29803841a2bed2b4aa",".kandev/proof/m4/mobile-changes-panel--collapsed.png":"22799475a831f3a64e292956eda93a1c10950c99736e8d660e276bc77b49c68e"}},
{"id":"recovery","attempt":1,"revision":"646780c2ebfc1aee72c57e29e9b9678f1246d198 + working tree","digest":"8759f1022adb754b0f1f775d876d11b1c1af8759d3405fcc74781ab30c8fe4ff","observed":"Search retained the explicit history expansion. A locked index kept MM status, retry staged the edit and Unstage all restored an unstaged edit. The second checkout remained clean.","evidence":[".kandev/proof/desktop7",".kandev/proof/mobile4"],"verdict":"pass","review":{"desktop/pending":{"capture":".kandev/proof/d7/changes-panel-multi-repo-indent--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees."},"desktop/failure":{"capture":".kandev/proof/d7/changes-panel-multi-repo-indent--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible."},"desktop/recovered":{"capture":".kandev/proof/d7/changes-panel-multi-repo-indent--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions."},"phone/pending":{"capture":".kandev/proof/m4/mobile-changes-panel--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees."},"phone/failure":{"capture":".kandev/proof/m4/mobile-changes-panel--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible."},"phone/recovered":{"capture":".kandev/proof/m4/mobile-changes-panel--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions."}},"sha256":{".kandev/proof/desktop7":"3625916fd6c61b69b1ac4adba866ad068fb38d32aeb04bee218a990dc8de077c",".kandev/proof/mobile4":"300bc325f045e2db2e61f2adca2f6bd6f657fea518bbc2cdc84256eaefbe4b05",".kandev/proof/d7/changes-panel-multi-repo-indent--pending.png":"f8c99848d7e29a007521dc63615ccf1e3f4ded9be35289320add8a25f6bd74a8",".kandev/proof/d7/changes-panel-multi-repo-indent--failure.png":"832b72c6eb615c986ef6f54f7c9d57286dd6533626b49268f7653c279e704998",".kandev/proof/d7/changes-panel-multi-repo-indent--recovered.png":"9f00a9e58e56e19e1cb6f61e29a0a50b6d140ab226612a74d45c7939c8728ea4",".kandev/proof/m4/mobile-changes-panel--pending.png":"50f5fe6827b1ffcd29451f4c6aedb3864fe4da672e15fa2ba36dc7a2708395d7",".kandev/proof/m4/mobile-changes-panel--failure.png":"e298c42c8e9937605399358cb0504614531d74621ef3413f5b08bbed74ed9f09",".kandev/proof/m4/mobile-changes-panel--recovered.png":"d965e176315a29064c69919f22264c143f5130b61afc570cf0035c99142aeadd"}},
{"id":"identity","attempt":2,"resolution":"Reduced phone tree spacing by combining top-level single-file folders and their files. Rechecked touch controls and retained desktop coverage.","revision":"b67ab94ba6c50a9f1b2011ba6142470126ce6681 + working tree","digest":"52ad68ca4e3588fa94a72d314658488570f3f0670b06b8f6116354594b7a1dba","observed":"Separate selection keys for identical paths. Multiple PRs survive grouping and ambiguous links stay unassigned.","evidence":[".kandev/proof/unit11",".kandev/proof/all11",".kandev/proof/check11",".kandev/proof/web11",".kandev/proof/large3",".kandev/proof/history",".kandev/proof/public11"],"verdict":"pass","sha256":{".kandev/proof/unit11":"80cb3d3e166063c366555c675ffa7c62942bdd650ad715c6a210c11024646099",".kandev/proof/all11":"a1e21344927bea91e9be7da6121c23c12d43f0bc6ca6f8aeecb086e5ee1b4ec7",".kandev/proof/check11":"1f86d5230979bafe198a7277e8e92ab6a373a8f2d1d324120342500abe2126e0",".kandev/proof/web11":"0e2d7ba4faba5bd57338c387d8e425c638358e6205f333b53888ec08ee776db2",".kandev/proof/large3":"f1591a99905f8f543fcb2024f96036fc62ad8fb2a1b1e87ec8c105079b356f7e",".kandev/proof/history":"753fbc6aec60052fd05db6df7cbd0a8ba7af85c85c90eea9bbd81c262552554f",".kandev/proof/public11":"cf2778d3b0c32d5a603b9b3e9ab2628b2e721cd4978a124045478818de00d75a"}},
{"id":"local","attempt":2,"resolution":"Reduced phone tree spacing by combining top-level single-file folders and their files. Rechecked touch controls and retained desktop coverage.","revision":"b67ab94ba6c50a9f1b2011ba6142470126ce6681 + working tree","digest":"52ad68ca4e3588fa94a72d314658488570f3f0670b06b8f6116354594b7a1dba","observed":"One root moves from unstaged to mixed to staged with both files still reachable.","evidence":[".kandev/proof/desktop8",".kandev/proof/mobile6"],"verdict":"pass","review":{"desktop/unstaged":{"capture":".kandev/proof/d8/changes-panel-section-order--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"desktop/mixed":{"capture":".kandev/proof/d8/changes-panel-section-order--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"desktop/staged":{"capture":".kandev/proof/d8/changes-panel-section-order--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."},"phone/unstaged":{"capture":".kandev/proof/m6/mobile-changes-panel--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"phone/mixed":{"capture":".kandev/proof/m6/mobile-changes-panel--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits. The menu keeps Unstage all within reach.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"phone/staged":{"capture":".kandev/proof/m6/mobile-changes-panel--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all. The menu keeps Unstage all within reach.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."}},"sha256":{".kandev/proof/desktop8":"8af6c89f003ddf24900183f033e7941e1e23058aa5f1c27524b01b687a503867",".kandev/proof/mobile6":"901a5775679966397a1bb97e44c41ac897a0169f41eae87b11b61a300804d333",".kandev/proof/d8/changes-panel-section-order--unstaged.png":"1338f19059b7319483672fbd0b44b5ec8c6da9a19fe3b49a9c8c0646045fa12e",".kandev/proof/d8/changes-panel-section-order--mixed.png":"9bf71382baaee4a07c1711f2aac0c03c2ce8426c1edb255f897531293723ea61",".kandev/proof/d8/changes-panel-section-order--staged.png":"6f3a712af9dfe249e375c2155d11b12e9a1bcbbefe6f6342640e62a896c73da9",".kandev/proof/m6/mobile-changes-panel--unstaged.png":"770d31772b0b8b4f178f2d6809d294d2b199cb87ac48a97beed9c0d51de049d7",".kandev/proof/m6/mobile-changes-panel--mixed.png":"fc7ec6f953c8b14124dd140aa40f2d4c3a4a131d7737435ac82811a6e52a439e",".kandev/proof/m6/mobile-changes-panel--staged.png":"64943b9d5d4e0af93ee1822ff624f3a1249fc4e531e0fb0ed0c29cddcab1f8f2"}},
{"id":"roots","attempt":2,"resolution":"Reduced phone tree spacing by combining top-level single-file folders and their files. Rechecked touch controls and retained desktop coverage.","revision":"b67ab94ba6c50a9f1b2011ba6142470126ce6681 + working tree","digest":"52ad68ca4e3588fa94a72d314658488570f3f0670b06b8f6116354594b7a1dba","observed":"Both linked PRs and independent toggles survived reload. The same file path showed 21 and 12 in the respective diffs. The first HEAD changed on commit while the second kept its HEAD and unstaged edit.","evidence":[".kandev/proof/desktop8",".kandev/proof/mobile6"],"verdict":"pass","review":{"desktop/expanded":{"capture":".kandev/proof/d8/changes-panel-multi-repo-indent--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root."},"desktop/collapsed":{"capture":".kandev/proof/d8/changes-panel-multi-repo-indent--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows."},"phone/expanded":{"capture":".kandev/proof/m6/mobile-changes-panel--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root. Single-file folders and filenames align on one line."},"phone/collapsed":{"capture":".kandev/proof/m6/mobile-changes-panel--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows. Single-file folders and filenames align on one line."}},"sha256":{".kandev/proof/desktop8":"8af6c89f003ddf24900183f033e7941e1e23058aa5f1c27524b01b687a503867",".kandev/proof/mobile6":"901a5775679966397a1bb97e44c41ac897a0169f41eae87b11b61a300804d333",".kandev/proof/d8/changes-panel-multi-repo-indent--expanded.png":"7392276e3e6a010fc8dd0cd15c4b4688e2b35212b1b5da2e0b9a45ca1172015b",".kandev/proof/d8/changes-panel-multi-repo-indent--collapsed.png":"5a0ef88a23ae222bd479f3c43679ef9aaf510c799c5da2731e49d9580d43cafb",".kandev/proof/m6/mobile-changes-panel--expanded.png":"cf954c892a08e7f7df2f18da245b929433565ff9d52e80de82973d732f73eefc",".kandev/proof/m6/mobile-changes-panel--collapsed.png":"4d2fde92c69ec3875d54e49074463c9349be93db7e008e47509e0d5edc2c4880"}},
{"id":"recovery","attempt":2,"resolution":"Reduced phone tree spacing by combining top-level single-file folders and their files. Rechecked touch controls and retained desktop coverage.","revision":"b67ab94ba6c50a9f1b2011ba6142470126ce6681 + working tree","digest":"52ad68ca4e3588fa94a72d314658488570f3f0670b06b8f6116354594b7a1dba","observed":"Search retained the explicit history expansion. A locked index kept MM status, retry staged the edit and Unstage all restored an unstaged edit. The second checkout remained clean.","evidence":[".kandev/proof/desktop8",".kandev/proof/mobile6"],"verdict":"pass","review":{"desktop/pending":{"capture":".kandev/proof/d8/changes-panel-multi-repo-indent--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees."},"desktop/failure":{"capture":".kandev/proof/d8/changes-panel-multi-repo-indent--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible."},"desktop/recovered":{"capture":".kandev/proof/d8/changes-panel-multi-repo-indent--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions."},"phone/pending":{"capture":".kandev/proof/m6/mobile-changes-panel--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees. Single-file folders and filenames align on one line."},"phone/failure":{"capture":".kandev/proof/m6/mobile-changes-panel--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible. Single-file folders and filenames align on one line."},"phone/recovered":{"capture":".kandev/proof/m6/mobile-changes-panel--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions. Single-file folders and filenames align on one line."}},"sha256":{".kandev/proof/desktop8":"8af6c89f003ddf24900183f033e7941e1e23058aa5f1c27524b01b687a503867",".kandev/proof/mobile6":"901a5775679966397a1bb97e44c41ac897a0169f41eae87b11b61a300804d333",".kandev/proof/d8/changes-panel-multi-repo-indent--pending.png":"7ba94f2a82c4287eaf3833cd948b8255b45258a9c3c04109b13bd4bae6f605e6",".kandev/proof/d8/changes-panel-multi-repo-indent--failure.png":"e4b6f14d72f11871c2e19f399be994fa11ec88a019f06bbda7bb83bc88c9659b",".kandev/proof/d8/changes-panel-multi-repo-indent--recovered.png":"a8683dd223a009e5acb21d9e7e4f0cee1ced11154653ff21ab88595a3f827ca9",".kandev/proof/m6/mobile-changes-panel--pending.png":"f48e957ea47fd0496ce092d47ab0fac5fdcabc0b1f2dd043f2b444a38ae58c06",".kandev/proof/m6/mobile-changes-panel--failure.png":"c2c4d2ffc878256b80b8173758f92e4a19f654c68954970fc8c1431fba682670",".kandev/proof/m6/mobile-changes-panel--recovered.png":"d058023376b95f8dac84c9eee407c8e1c4d6211ad100f0ab5120200453ebe250"}},
{"id":"identity","attempt":3,"resolution":"Single-file sections now fit the state, folder, diff and actions in one phone row. The 44px section target and scoped Unstage file action passed the phone journey.","revision":"3b6ea8b4d2448b929a590366d3834be20405aa27 + working tree","digest":"2a9c4ac94feb762c9b5c250d9ef5a56cef0bc6f28f606511f0fa6896d9565a13","observed":"Separate selection keys for identical paths. Multiple PRs survive grouping and ambiguous links stay unassigned.","evidence":[".kandev/proof/unit13",".kandev/proof/all13",".kandev/proof/check13",".kandev/proof/web13",".kandev/proof/large3",".kandev/proof/history",".kandev/proof/public13"],"verdict":"pass","sha256":{".kandev/proof/unit13":"9f8bfaa9db0d2ac34377c7baf099d285966859871cc5ec8108e88adc652d4579",".kandev/proof/all13":"8c7c8851f2a8ac7eff32dd9cb25d7ce7b8237e9358e6fdc5ecb090af8ba44cf9",".kandev/proof/check13":"1f86d5230979bafe198a7277e8e92ab6a373a8f2d1d324120342500abe2126e0",".kandev/proof/web13":"2f3c50f16e813b479cffd25c59b92b2edd9971a0a4f1c7f37ad4373b7d84cf40",".kandev/proof/large3":"f1591a99905f8f543fcb2024f96036fc62ad8fb2a1b1e87ec8c105079b356f7e",".kandev/proof/history":"753fbc6aec60052fd05db6df7cbd0a8ba7af85c85c90eea9bbd81c262552554f",".kandev/proof/public13":"5ff289b41abb6654d6ba9074653d665b1ec624b4c4881d57a4ab340a398e077a"}},
{"id":"local","attempt":3,"resolution":"Single-file sections now fit the state, folder, diff and actions in one phone row. The 44px section target and scoped Unstage file action passed the phone journey.","revision":"3b6ea8b4d2448b929a590366d3834be20405aa27 + working tree","digest":"2a9c4ac94feb762c9b5c250d9ef5a56cef0bc6f28f606511f0fa6896d9565a13","observed":"One root moves from unstaged to mixed to staged with both files still reachable.","evidence":[".kandev/proof/desktop9",".kandev/proof/mobile7"],"verdict":"pass","review":{"desktop/unstaged":{"capture":".kandev/proof/d9/changes-panel-section-order--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"desktop/mixed":{"capture":".kandev/proof/d9/changes-panel-section-order--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"desktop/staged":{"capture":".kandev/proof/d9/changes-panel-section-order--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."},"phone/unstaged":{"capture":".kandev/proof/m7/mobile-changes-panel--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"phone/mixed":{"capture":".kandev/proof/m7/mobile-changes-panel--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits. The menu keeps unstaging within reach.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"phone/staged":{"capture":".kandev/proof/m7/mobile-changes-panel--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all. The menu keeps unstaging within reach.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."}},"sha256":{".kandev/proof/desktop9":"3091f443a0a2d0e24f13caa89978c301c7a8464398a749a32f5e5765d3f53669",".kandev/proof/mobile7":"66f9058d6e96b789ae4a848c8ad6cd1719bd708a398418cc9abdbc08500e13a2",".kandev/proof/d9/changes-panel-section-order--unstaged.png":"28eacb9a154e7c0555dd8cfc6d23853e9cdca52c0d5774bef7e29690934ccd3e",".kandev/proof/d9/changes-panel-section-order--mixed.png":"7c3de1b8b7d5e77bd744b93ceb560fc8c2b932b9322eef612be2eda868d98444",".kandev/proof/d9/changes-panel-section-order--staged.png":"bcfb794367996d41a00a6b635010f012b00b63313de83fb09bf462c4736d7c5e",".kandev/proof/m7/mobile-changes-panel--unstaged.png":"770d31772b0b8b4f178f2d6809d294d2b199cb87ac48a97beed9c0d51de049d7",".kandev/proof/m7/mobile-changes-panel--mixed.png":"f43c4f60a2398f99c94766543141ac35e766f6baeb78e0644386c2f43fcfcfbc",".kandev/proof/m7/mobile-changes-panel--staged.png":"64943b9d5d4e0af93ee1822ff624f3a1249fc4e531e0fb0ed0c29cddcab1f8f2"}},
{"id":"roots","attempt":3,"resolution":"Single-file sections now fit the state, folder, diff and actions in one phone row. The 44px section target and scoped Unstage file action passed the phone journey.","revision":"3b6ea8b4d2448b929a590366d3834be20405aa27 + working tree","digest":"2a9c4ac94feb762c9b5c250d9ef5a56cef0bc6f28f606511f0fa6896d9565a13","observed":"Both linked PRs and independent toggles survived reload. The same file path showed 21 and 12 in the respective diffs. The first HEAD changed on commit while the second kept its HEAD and unstaged edit.","evidence":[".kandev/proof/desktop9",".kandev/proof/mobile7"],"verdict":"pass","review":{"desktop/expanded":{"capture":".kandev/proof/d9/changes-panel-multi-repo-indent--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root."},"desktop/collapsed":{"capture":".kandev/proof/d9/changes-panel-multi-repo-indent--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows."},"phone/expanded":{"capture":".kandev/proof/m7/mobile-changes-panel--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root. Single-file sections show the folder and filename next to the section label."},"phone/collapsed":{"capture":".kandev/proof/m7/mobile-changes-panel--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows. Single-file sections show the folder and filename next to the section label."}},"sha256":{".kandev/proof/desktop9":"3091f443a0a2d0e24f13caa89978c301c7a8464398a749a32f5e5765d3f53669",".kandev/proof/mobile7":"66f9058d6e96b789ae4a848c8ad6cd1719bd708a398418cc9abdbc08500e13a2",".kandev/proof/d9/changes-panel-multi-repo-indent--expanded.png":"eb7c3dfaf521d963ad4188c09ce3f490812e5586ad05cedb1f9d53f88c4998a5",".kandev/proof/d9/changes-panel-multi-repo-indent--collapsed.png":"948d38b822543dca1708aacef110b425646334883c6e90a1e1ed0854e9edef8e",".kandev/proof/m7/mobile-changes-panel--expanded.png":"3fddbb7b0ad5942e12c125795d6df72adea7f34f0531e73c8f346121824ab8c4",".kandev/proof/m7/mobile-changes-panel--collapsed.png":"b54f138fef873cfcc216aa3a4b8dde94c3c70aa2cb19f1506330b65894cc79c6"}},
{"id":"recovery","attempt":3,"resolution":"Single-file sections now fit the state, folder, diff and actions in one phone row. The 44px section target and scoped Unstage file action passed the phone journey.","revision":"3b6ea8b4d2448b929a590366d3834be20405aa27 + working tree","digest":"2a9c4ac94feb762c9b5c250d9ef5a56cef0bc6f28f606511f0fa6896d9565a13","observed":"Search retained the explicit history expansion. A locked index kept MM status, retry staged the edit and unstaging restored an unstaged edit. The second checkout remained clean.","evidence":[".kandev/proof/desktop9",".kandev/proof/mobile7"],"verdict":"pass","review":{"desktop/pending":{"capture":".kandev/proof/d9/changes-panel-multi-repo-indent--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees."},"desktop/failure":{"capture":".kandev/proof/d9/changes-panel-multi-repo-indent--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible."},"desktop/recovered":{"capture":".kandev/proof/d9/changes-panel-multi-repo-indent--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions."},"phone/pending":{"capture":".kandev/proof/m7/mobile-changes-panel--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees. Single-file sections show the folder and filename next to the section label."},"phone/failure":{"capture":".kandev/proof/m7/mobile-changes-panel--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible. Single-file sections show the folder and filename next to the section label."},"phone/recovered":{"capture":".kandev/proof/m7/mobile-changes-panel--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions. Single-file sections show the folder and filename next to the section label."}},"sha256":{".kandev/proof/desktop9":"3091f443a0a2d0e24f13caa89978c301c7a8464398a749a32f5e5765d3f53669",".kandev/proof/mobile7":"66f9058d6e96b789ae4a848c8ad6cd1719bd708a398418cc9abdbc08500e13a2",".kandev/proof/d9/changes-panel-multi-repo-indent--pending.png":"046858a73799015c0f9527b0654aa8cb1fbc72ca400fd05bf9989afe3701e109",".kandev/proof/d9/changes-panel-multi-repo-indent--failure.png":"8a6ae0d5c1c4a39c3c9510d86476653ce0d21a8e1c296e0b0e4c76e59b9114a9",".kandev/proof/d9/changes-panel-multi-repo-indent--recovered.png":"2e48ed26ef8b0f46a233bf21be451b966c3b2f4f70f1eb81692ef25635759d78",".kandev/proof/m7/mobile-changes-panel--pending.png":"4e6b39d0713f5471c7d6a531e5909539dabd1e6ab3c574e2329f15cb1dc5520f",".kandev/proof/m7/mobile-changes-panel--failure.png":"296d7930e8a0a76ded8f55e25983c29f02fe9ec91d2c82fea69be8bab63e66dd",".kandev/proof/m7/mobile-changes-panel--recovered.png":"5f5932d495cf700d688f860b9fe61ec90f7fcc5772a288acde45abc97283628f"}},
{"id":"identity","attempt":4,"resolution":"Restored grouping for an unnamed primary root, scoped Create PR to active branches, remeasured late links and verified separate mobile PR sections.","revision":"89d33ca2f7376dd1b34a875436575e50d76d8915 + working tree","digest":"2abedfe5249cb8540db4adfe27bb64fe2f3a3ae14df3ed3c174c1bbaed7a1969","observed":"Separate selection keys for identical paths. Historical links stay visible without blocking Create PR. Empty Git keys and live branch names survive grouping. Both mobile PRs expose their own shared file.","evidence":[".kandev/proof/unit14",".kandev/proof/all14",".kandev/proof/check14",".kandev/proof/web14",".kandev/proof/large3",".kandev/proof/history",".kandev/proof/public13",".kandev/proof/workspace14",".kandev/proof/multi14",".kandev/proof/goal14"],"verdict":"pass","sha256":{".kandev/proof/unit14":"6d3124827cc73cd6656c09a1d14beb91d3ae515c28de4c351150213987c7e109",".kandev/proof/all14":"8b63a69480181b4a65b6ba854e35c08cfdd9fed2c2b7b6e715e5db81ae08aab9",".kandev/proof/check14":"1f86d5230979bafe198a7277e8e92ab6a373a8f2d1d324120342500abe2126e0",".kandev/proof/web14":"5cf31400c1caace2d7faa0c389ec3e38ec04954359804f59faef0c6c02e95eda",".kandev/proof/large3":"f1591a99905f8f543fcb2024f96036fc62ad8fb2a1b1e87ec8c105079b356f7e",".kandev/proof/history":"753fbc6aec60052fd05db6df7cbd0a8ba7af85c85c90eea9bbd81c262552554f",".kandev/proof/public13":"5ff289b41abb6654d6ba9074653d665b1ec624b4c4881d57a4ab340a398e077a",".kandev/proof/workspace14":"26502b619c5f629dd9d1da70b5c3febd56a353406b0224c2a61280e67b9bde91",".kandev/proof/multi14":"1d7400555f085bdd0caffe41bac4557ace37425a9e3ab469d4b68fd5430a9ec0",".kandev/proof/goal14":"55aa1dca1fb0e09a64e1a648bfc97c9629bc86987ba6ed558a3fbb7397eea863"}},
{"id":"local","attempt":4,"resolution":"Restored grouping for an unnamed primary root, scoped Create PR to active branches, remeasured late links and verified separate mobile PR sections.","revision":"89d33ca2f7376dd1b34a875436575e50d76d8915 + working tree","digest":"2abedfe5249cb8540db4adfe27bb64fe2f3a3ae14df3ed3c174c1bbaed7a1969","observed":"One root moves from unstaged to mixed to staged with both files still reachable.","evidence":[".kandev/proof/desktop14",".kandev/proof/mobile14"],"verdict":"pass","review":{"desktop/unstaged":{"capture":".kandev/proof/d14/changes-panel-section-order--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"desktop/mixed":{"capture":".kandev/proof/d14/changes-panel-section-order--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"desktop/staged":{"capture":".kandev/proof/d14/changes-panel-section-order--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."},"phone/unstaged":{"capture":".kandev/proof/m14/mobile-changes-panel--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"phone/mixed":{"capture":".kandev/proof/m14/mobile-changes-panel--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits. The menu keeps unstaging within reach.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"phone/staged":{"capture":".kandev/proof/m14/mobile-changes-panel--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all. The menu keeps unstaging within reach.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."}},"sha256":{".kandev/proof/desktop14":"ecab25b597d2d2cb3003081e2200711ba095b271e87879f184ee23bc539bb8a3",".kandev/proof/mobile14":"c3f20fd674566be9d90b86bd80062e75812cd4cb8b95662783b1b05982a8e9de",".kandev/proof/d14/changes-panel-section-order--unstaged.png":"ff8f98cf796e8d8347d849826ba82c3d36a366e61b287066ef9a8419c8e1eff8",".kandev/proof/d14/changes-panel-section-order--mixed.png":"339777d320b6089108f8ac5f487d3c2cccfd84a443465499182fd933470b3a85",".kandev/proof/d14/changes-panel-section-order--staged.png":"0b82f6ff754f16196c18cd4f950bafc8cb9ada5ae7abdb147db37714fcd84426",".kandev/proof/m14/mobile-changes-panel--unstaged.png":"770d31772b0b8b4f178f2d6809d294d2b199cb87ac48a97beed9c0d51de049d7",".kandev/proof/m14/mobile-changes-panel--mixed.png":"f43c4f60a2398f99c94766543141ac35e766f6baeb78e0644386c2f43fcfcfbc",".kandev/proof/m14/mobile-changes-panel--staged.png":"64943b9d5d4e0af93ee1822ff624f3a1249fc4e531e0fb0ed0c29cddcab1f8f2"}},
{"id":"roots","attempt":4,"resolution":"Restored grouping for an unnamed primary root, scoped Create PR to active branches, remeasured late links and verified separate mobile PR sections.","revision":"89d33ca2f7376dd1b34a875436575e50d76d8915 + working tree","digest":"2abedfe5249cb8540db4adfe27bb64fe2f3a3ae14df3ed3c174c1bbaed7a1969","observed":"Both linked PRs and independent toggles survived reload. The same file path showed 21 and 12 in the respective diffs. The first HEAD changed on commit while the second kept its HEAD and unstaged edit.","evidence":[".kandev/proof/desktop14",".kandev/proof/mobile14"],"verdict":"pass","review":{"desktop/expanded":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root."},"desktop/collapsed":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows."},"phone/expanded":{"capture":".kandev/proof/m14/mobile-changes-panel--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root. Single-file sections show the folder and filename next to the section label."},"phone/collapsed":{"capture":".kandev/proof/m14/mobile-changes-panel--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows. Single-file sections show the folder and filename next to the section label."}},"sha256":{".kandev/proof/desktop14":"ecab25b597d2d2cb3003081e2200711ba095b271e87879f184ee23bc539bb8a3",".kandev/proof/mobile14":"c3f20fd674566be9d90b86bd80062e75812cd4cb8b95662783b1b05982a8e9de",".kandev/proof/d14/changes-panel-multi-repo-indent--expanded.png":"045bb51bb23d55a167ccc75be74da5de9bf643d28b87fcd002e92d3c3d995e8f",".kandev/proof/d14/changes-panel-multi-repo-indent--collapsed.png":"d8b472ac15b848592b2ca40f366d32024aefaa11786e9bc4fa4533bf91f81128",".kandev/proof/m14/mobile-changes-panel--expanded.png":"912824cc689c58e6dfa2a7b4e3c2730d48e41c729c68c9333df45a5d2a26cd74",".kandev/proof/m14/mobile-changes-panel--collapsed.png":"b3747ebad805fdc06d4db9f3bb4d6400d7a688cd6cb76b50d1f8793670b6cf32"}},
{"id":"recovery","attempt":4,"resolution":"Restored grouping for an unnamed primary root, scoped Create PR to active branches, remeasured late links and verified separate mobile PR sections.","revision":"89d33ca2f7376dd1b34a875436575e50d76d8915 + working tree","digest":"2abedfe5249cb8540db4adfe27bb64fe2f3a3ae14df3ed3c174c1bbaed7a1969","observed":"Search retained the explicit history expansion. A locked index kept MM status, retry staged the edit and unstaging restored an unstaged edit. The second checkout remained clean.","evidence":[".kandev/proof/desktop14",".kandev/proof/mobile14"],"verdict":"pass","review":{"desktop/pending":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees."},"desktop/failure":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible."},"desktop/recovered":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions."},"phone/pending":{"capture":".kandev/proof/m14/mobile-changes-panel--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees. Single-file sections show the folder and filename next to the section label."},"phone/failure":{"capture":".kandev/proof/m14/mobile-changes-panel--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible. Single-file sections show the folder and filename next to the section label."},"phone/recovered":{"capture":".kandev/proof/m14/mobile-changes-panel--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions. Single-file sections show the folder and filename next to the section label."}},"sha256":{".kandev/proof/desktop14":"ecab25b597d2d2cb3003081e2200711ba095b271e87879f184ee23bc539bb8a3",".kandev/proof/mobile14":"c3f20fd674566be9d90b86bd80062e75812cd4cb8b95662783b1b05982a8e9de",".kandev/proof/d14/changes-panel-multi-repo-indent--pending.png":"1f6caa64f4c05a2d412fe8fe81d04e3b67f721caa79284554a9a04a548a6d9b1",".kandev/proof/d14/changes-panel-multi-repo-indent--failure.png":"47ad62365f3eb96b9d5aed4685c70fa75d6094fd877536daa2923b0dcddc2ca2",".kandev/proof/d14/changes-panel-multi-repo-indent--recovered.png":"08feddcacbd26c2ecb2342423704576b177d556769fab0441d4d046cc20a3b4c",".kandev/proof/m14/mobile-changes-panel--pending.png":"127e5dc1f1b7d0d0afa26cf11c6ad6b2cd2ced04a8a10766c2da70aab8686bfc",".kandev/proof/m14/mobile-changes-panel--failure.png":"de8797ad13bc2d26e45a6c693be6d46f1a9f1047e6e435aeeb4d42b2da59ac41",".kandev/proof/m14/mobile-changes-panel--recovered.png":"84e44a94f19730ac9d2feeeded1dfcc89bea68e98db0f6ee82030a1245d49098"}},
{"id":"identity","attempt":5,"resolution":"Desktop and mobile selector tests now check each PR file under its own checkout. All three selector tests passed with retries disabled. The rendered product is unchanged, so the existing browser captures and panel checks still apply.","revision":"8a76368a6f3ffebd4a84e332b04c767e7f018316 + working tree","digest":"47b49182309ce85fefb6a4af3419217d4b15fe5d5331f8fb6f2fe2617192c162","observed":"Separate selection keys for identical paths. Historical links stay visible without blocking Create PR. Empty Git keys and live branch names survive grouping. Both mobile PRs expose their own shared file.","evidence":[".kandev/proof/unit14",".kandev/proof/all14",".kandev/proof/check14",".kandev/proof/web14",".kandev/proof/large3",".kandev/proof/history",".kandev/proof/public13",".kandev/proof/workspace14",".kandev/proof/multi14",".kandev/proof/goal14",".kandev/proof/desktop15",".kandev/proof/mobile15",".kandev/proof/type15"],"verdict":"pass","sha256":{".kandev/proof/unit14":"6d3124827cc73cd6656c09a1d14beb91d3ae515c28de4c351150213987c7e109",".kandev/proof/all14":"8b63a69480181b4a65b6ba854e35c08cfdd9fed2c2b7b6e715e5db81ae08aab9",".kandev/proof/check14":"1f86d5230979bafe198a7277e8e92ab6a373a8f2d1d324120342500abe2126e0",".kandev/proof/web14":"5cf31400c1caace2d7faa0c389ec3e38ec04954359804f59faef0c6c02e95eda",".kandev/proof/large3":"f1591a99905f8f543fcb2024f96036fc62ad8fb2a1b1e87ec8c105079b356f7e",".kandev/proof/history":"753fbc6aec60052fd05db6df7cbd0a8ba7af85c85c90eea9bbd81c262552554f",".kandev/proof/public13":"5ff289b41abb6654d6ba9074653d665b1ec624b4c4881d57a4ab340a398e077a",".kandev/proof/workspace14":"26502b619c5f629dd9d1da70b5c3febd56a353406b0224c2a61280e67b9bde91",".kandev/proof/multi14":"1d7400555f085bdd0caffe41bac4557ace37425a9e3ab469d4b68fd5430a9ec0",".kandev/proof/goal14":"55aa1dca1fb0e09a64e1a648bfc97c9629bc86987ba6ed558a3fbb7397eea863",".kandev/proof/desktop15":"5d13c7c5cb46199dbbd5ac418936dedec69acca6751e1a067d692002b40201c8",".kandev/proof/mobile15":"5f0da325e95a190447211a5df35a827edbfa27e7f2247b57780a6dd22b16d034",".kandev/proof/type15":"98116f51000f1c5d7659df440f86e9accd3054f749dd4f796342611fa50f0dec"}},
{"id":"local","attempt":5,"resolution":"Desktop and mobile selector tests now check each PR file under its own checkout. All three selector tests passed with retries disabled. The rendered product is unchanged, so the existing browser captures and panel checks still apply.","revision":"8a76368a6f3ffebd4a84e332b04c767e7f018316 + working tree","digest":"47b49182309ce85fefb6a4af3419217d4b15fe5d5331f8fb6f2fe2617192c162","observed":"One root moves from unstaged to mixed to staged with both files still reachable.","evidence":[".kandev/proof/desktop14",".kandev/proof/mobile14"],"verdict":"pass","review":{"desktop/unstaged":{"capture":".kandev/proof/d14/changes-panel-section-order--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"desktop/mixed":{"capture":".kandev/proof/d14/changes-panel-section-order--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"desktop/staged":{"capture":".kandev/proof/d14/changes-panel-section-order--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."},"phone/unstaged":{"capture":".kandev/proof/m14/mobile-changes-panel--unstaged.png","simplicity_verdict":"pass","simplicity":"Only Unstaged offers Stage all.","visual_verdict":"pass","visual":"File icons, names and line counts fit on one row."},"phone/mixed":{"capture":".kandev/proof/m14/mobile-changes-panel--mixed.png","simplicity_verdict":"pass","simplicity":"Both groups stay open so staging does not hide remaining edits. The menu keeps unstaging within reach.","visual_verdict":"pass","visual":"Staged sits above Unstaged. Counts and actions align."},"phone/staged":{"capture":".kandev/proof/m14/mobile-changes-panel--staged.png","simplicity_verdict":"pass","simplicity":"Only Staged remains after Stage all. The menu keeps unstaging within reach.","visual_verdict":"pass","visual":"Both filenames remain visible below the commit control."}},"sha256":{".kandev/proof/desktop14":"ecab25b597d2d2cb3003081e2200711ba095b271e87879f184ee23bc539bb8a3",".kandev/proof/mobile14":"c3f20fd674566be9d90b86bd80062e75812cd4cb8b95662783b1b05982a8e9de",".kandev/proof/d14/changes-panel-section-order--unstaged.png":"ff8f98cf796e8d8347d849826ba82c3d36a366e61b287066ef9a8419c8e1eff8",".kandev/proof/d14/changes-panel-section-order--mixed.png":"339777d320b6089108f8ac5f487d3c2cccfd84a443465499182fd933470b3a85",".kandev/proof/d14/changes-panel-section-order--staged.png":"0b82f6ff754f16196c18cd4f950bafc8cb9ada5ae7abdb147db37714fcd84426",".kandev/proof/m14/mobile-changes-panel--unstaged.png":"770d31772b0b8b4f178f2d6809d294d2b199cb87ac48a97beed9c0d51de049d7",".kandev/proof/m14/mobile-changes-panel--mixed.png":"f43c4f60a2398f99c94766543141ac35e766f6baeb78e0644386c2f43fcfcfbc",".kandev/proof/m14/mobile-changes-panel--staged.png":"64943b9d5d4e0af93ee1822ff624f3a1249fc4e531e0fb0ed0c29cddcab1f8f2"}},
{"id":"roots","attempt":5,"resolution":"Desktop and mobile selector tests now check each PR file under its own checkout. All three selector tests passed with retries disabled. The rendered product is unchanged, so the existing browser captures and panel checks still apply.","revision":"8a76368a6f3ffebd4a84e332b04c767e7f018316 + working tree","digest":"47b49182309ce85fefb6a4af3419217d4b15fe5d5331f8fb6f2fe2617192c162","observed":"Both linked PRs and independent toggles survived reload. The same file path showed 21 and 12 in the respective diffs. The first HEAD changed on commit while the second kept its HEAD and unstaged edit.","evidence":[".kandev/proof/desktop14",".kandev/proof/mobile14"],"verdict":"pass","review":{"desktop/expanded":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root."},"desktop/collapsed":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows."},"phone/expanded":{"capture":".kandev/proof/m14/mobile-changes-panel--expanded.png","simplicity_verdict":"pass","simplicity":"The two PRs are reachable without expanding history.","visual_verdict":"pass","visual":"The open and draft labels fit next to their numbers and both folders indent under each root. Single-file sections show the folder and filename next to the section label."},"phone/collapsed":{"capture":".kandev/proof/m14/mobile-changes-panel--collapsed.png","simplicity_verdict":"pass","simplicity":"Collapsing the first repository leaves the other editable.","visual_verdict":"pass","visual":"Both PRs remain visible on their header rows. Single-file sections show the folder and filename next to the section label."}},"sha256":{".kandev/proof/desktop14":"ecab25b597d2d2cb3003081e2200711ba095b271e87879f184ee23bc539bb8a3",".kandev/proof/mobile14":"c3f20fd674566be9d90b86bd80062e75812cd4cb8b95662783b1b05982a8e9de",".kandev/proof/d14/changes-panel-multi-repo-indent--expanded.png":"045bb51bb23d55a167ccc75be74da5de9bf643d28b87fcd002e92d3c3d995e8f",".kandev/proof/d14/changes-panel-multi-repo-indent--collapsed.png":"d8b472ac15b848592b2ca40f366d32024aefaa11786e9bc4fa4533bf91f81128",".kandev/proof/m14/mobile-changes-panel--expanded.png":"912824cc689c58e6dfa2a7b4e3c2730d48e41c729c68c9333df45a5d2a26cd74",".kandev/proof/m14/mobile-changes-panel--collapsed.png":"b3747ebad805fdc06d4db9f3bb4d6400d7a688cd6cb76b50d1f8793670b6cf32"}},
{"id":"recovery","attempt":5,"resolution":"Desktop and mobile selector tests now check each PR file under its own checkout. All three selector tests passed with retries disabled. The rendered product is unchanged, so the existing browser captures and panel checks still apply.","revision":"8a76368a6f3ffebd4a84e332b04c767e7f018316 + working tree","digest":"47b49182309ce85fefb6a4af3419217d4b15fe5d5331f8fb6f2fe2617192c162","observed":"Search retained the explicit history expansion. A locked index kept MM status, retry staged the edit and unstaging restored an unstaged edit. The second checkout remained clean.","evidence":[".kandev/proof/desktop14",".kandev/proof/mobile14"],"verdict":"pass","review":{"desktop/pending":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees."},"desktop/failure":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible."},"desktop/recovered":{"capture":".kandev/proof/d14/changes-panel-multi-repo-indent--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions."},"phone/pending":{"capture":".kandev/proof/m14/mobile-changes-panel--pending.png","simplicity_verdict":"pass","simplicity":"Git work and history stay available while PR links are missing.","visual_verdict":"pass","visual":"Commit rows remain indented below the local trees. Single-file sections show the folder and filename next to the section label."},"phone/failure":{"capture":".kandev/proof/m14/mobile-changes-panel--failure.png","simplicity_verdict":"pass","simplicity":"The failure identifies the affected repository and retains the retry action.","visual_verdict":"pass","visual":"The error message leaves Stage all visible. Single-file sections show the folder and filename next to the section label."},"phone/recovered":{"capture":".kandev/proof/m14/mobile-changes-panel--recovered.png","simplicity_verdict":"pass","simplicity":"The PR links return after reload and the first history can be expanded.","visual_verdict":"pass","visual":"The header separates the PR state from file counts and commit actions. Single-file sections show the folder and filename next to the section label."}},"sha256":{".kandev/proof/desktop14":"ecab25b597d2d2cb3003081e2200711ba095b271e87879f184ee23bc539bb8a3",".kandev/proof/mobile14":"c3f20fd674566be9d90b86bd80062e75812cd4cb8b95662783b1b05982a8e9de",".kandev/proof/d14/changes-panel-multi-repo-indent--pending.png":"1f6caa64f4c05a2d412fe8fe81d04e3b67f721caa79284554a9a04a548a6d9b1",".kandev/proof/d14/changes-panel-multi-repo-indent--failure.png":"47ad62365f3eb96b9d5aed4685c70fa75d6094fd877536daa2923b0dcddc2ca2",".kandev/proof/d14/changes-panel-multi-repo-indent--recovered.png":"08feddcacbd26c2ecb2342423704576b177d556769fab0441d4d046cc20a3b4c",".kandev/proof/m14/mobile-changes-panel--pending.png":"127e5dc1f1b7d0d0afa26cf11c6ad6b2cd2ced04a8a10766c2da70aab8686bfc",".kandev/proof/m14/mobile-changes-panel--failure.png":"de8797ad13bc2d26e45a6c693be6d46f1a9f1047e6e435aeeb4d42b2da59ac41",".kandev/proof/m14/mobile-changes-panel--recovered.png":"84e44a94f19730ac9d2feeeded1dfcc89bea68e98db0f6ee82030a1245d49098"}},
{
  "id": "identity",
  "attempt": 6,
  "resolution": "Session test only. Reused the panel evidence from attempt 5.",
  "revision": "6325de550340419bedae2fb9748673278f042891 + working tree",
  "digest": "28d804b903ee86d405967eb309456855a398faf6a3f8cd01a282b7679ae2567b",
  "observed": "Separate selection keys for identical paths. Historical links stay visible without blocking Create PR. Empty Git keys and live branch names survive grouping. Both mobile PRs expose their own shared file.",
  "evidence": [
    ".kandev/proof/all14",
    ".kandev/proof/type15",
    ".kandev/proof/session16"
  ],
  "verdict": "pass",
  "sha256": {
    ".kandev/proof/all14": "8b63a69480181b4a65b6ba854e35c08cfdd9fed2c2b7b6e715e5db81ae08aab9",
    ".kandev/proof/type15": "98116f51000f1c5d7659df440f86e9accd3054f749dd4f796342611fa50f0dec",
    ".kandev/proof/session16": "921db87a0996bb8681210bda94d29c809f36d6dbf70bf36e33c35cc91c3d41dc"
  }
},
{
  "id": "local",
  "attempt": 6,
  "resolution": "Session test only. Reused the panel evidence from attempt 5.",
  "revision": "6325de550340419bedae2fb9748673278f042891 + working tree",
  "digest": "28d804b903ee86d405967eb309456855a398faf6a3f8cd01a282b7679ae2567b",
  "observed": "One root moves from unstaged to mixed to staged with both files still reachable.",
  "evidence": [
    ".kandev/proof/desktop14",
    ".kandev/proof/mobile14"
  ],
  "verdict": "pass",
  "review": {
    "desktop/unstaged": {
      "capture": ".kandev/proof/d14/changes-panel-section-order--unstaged.png",
      "simplicity_verdict": "pass",
      "simplicity": "Only Unstaged offers Stage all.",
      "visual_verdict": "pass",
      "visual": "File icons, names and line counts fit on one row."
    },
    "desktop/mixed": {
      "capture": ".kandev/proof/d14/changes-panel-section-order--mixed.png",
      "simplicity_verdict": "pass",
      "simplicity": "Both groups stay open so staging does not hide remaining edits.",
      "visual_verdict": "pass",
      "visual": "Staged sits above Unstaged. Counts and actions align."
    },
    "desktop/staged": {
      "capture": ".kandev/proof/d14/changes-panel-section-order--staged.png",
      "simplicity_verdict": "pass",
      "simplicity": "Only Staged remains after Stage all.",
      "visual_verdict": "pass",
      "visual": "Both filenames remain visible below the commit control."
    },
    "phone/unstaged": {
      "capture": ".kandev/proof/m14/mobile-changes-panel--unstaged.png",
      "simplicity_verdict": "pass",
      "simplicity": "Only Unstaged offers Stage all.",
      "visual_verdict": "pass",
      "visual": "File icons, names and line counts fit on one row."
    },
    "phone/mixed": {
      "capture": ".kandev/proof/m14/mobile-changes-panel--mixed.png",
      "simplicity_verdict": "pass",
      "simplicity": "Both groups stay open so staging does not hide remaining edits. The menu keeps unstaging within reach.",
      "visual_verdict": "pass",
      "visual": "Staged sits above Unstaged. Counts and actions align."
    },
    "phone/staged": {
      "capture": ".kandev/proof/m14/mobile-changes-panel--staged.png",
      "simplicity_verdict": "pass",
      "simplicity": "Only Staged remains after Stage all. The menu keeps unstaging within reach.",
      "visual_verdict": "pass",
      "visual": "Both filenames remain visible below the commit control."
    }
  },
  "sha256": {
    ".kandev/proof/desktop14": "ecab25b597d2d2cb3003081e2200711ba095b271e87879f184ee23bc539bb8a3",
    ".kandev/proof/mobile14": "c3f20fd674566be9d90b86bd80062e75812cd4cb8b95662783b1b05982a8e9de",
    ".kandev/proof/d14/changes-panel-section-order--unstaged.png": "ff8f98cf796e8d8347d849826ba82c3d36a366e61b287066ef9a8419c8e1eff8",
    ".kandev/proof/d14/changes-panel-section-order--mixed.png": "339777d320b6089108f8ac5f487d3c2cccfd84a443465499182fd933470b3a85",
    ".kandev/proof/d14/changes-panel-section-order--staged.png": "0b82f6ff754f16196c18cd4f950bafc8cb9ada5ae7abdb147db37714fcd84426",
    ".kandev/proof/m14/mobile-changes-panel--unstaged.png": "770d31772b0b8b4f178f2d6809d294d2b199cb87ac48a97beed9c0d51de049d7",
    ".kandev/proof/m14/mobile-changes-panel--mixed.png": "f43c4f60a2398f99c94766543141ac35e766f6baeb78e0644386c2f43fcfcfbc",
    ".kandev/proof/m14/mobile-changes-panel--staged.png": "64943b9d5d4e0af93ee1822ff624f3a1249fc4e531e0fb0ed0c29cddcab1f8f2"
  }
},
{
  "id": "roots",
  "attempt": 6,
  "resolution": "Session test only. Reused the panel evidence from attempt 5.",
  "revision": "6325de550340419bedae2fb9748673278f042891 + working tree",
  "digest": "28d804b903ee86d405967eb309456855a398faf6a3f8cd01a282b7679ae2567b",
  "observed": "Both linked PRs and independent toggles survived reload. The same file path showed 21 and 12 in the respective diffs. The first HEAD changed on commit while the second kept its HEAD and unstaged edit.",
  "evidence": [
    ".kandev/proof/desktop14",
    ".kandev/proof/mobile14"
  ],
  "verdict": "pass",
  "review": {
    "desktop/expanded": {
      "capture": ".kandev/proof/d14/changes-panel-multi-repo-indent--expanded.png",
      "simplicity_verdict": "pass",
      "simplicity": "The two PRs are reachable without expanding history.",
      "visual_verdict": "pass",
      "visual": "The open and draft labels fit next to their numbers and both folders indent under each root."
    },
    "desktop/collapsed": {
      "capture": ".kandev/proof/d14/changes-panel-multi-repo-indent--collapsed.png",
      "simplicity_verdict": "pass",
      "simplicity": "Collapsing the first repository leaves the other editable.",
      "visual_verdict": "pass",
      "visual": "Both PRs remain visible on their header rows."
    },
    "phone/expanded": {
      "capture": ".kandev/proof/m14/mobile-changes-panel--expanded.png",
      "simplicity_verdict": "pass",
      "simplicity": "The two PRs are reachable without expanding history.",
      "visual_verdict": "pass",
      "visual": "The open and draft labels fit next to their numbers and both folders indent under each root. Single-file sections show the folder and filename next to the section label."
    },
    "phone/collapsed": {
      "capture": ".kandev/proof/m14/mobile-changes-panel--collapsed.png",
      "simplicity_verdict": "pass",
      "simplicity": "Collapsing the first repository leaves the other editable.",
      "visual_verdict": "pass",
      "visual": "Both PRs remain visible on their header rows. Single-file sections show the folder and filename next to the section label."
    }
  },
  "sha256": {
    ".kandev/proof/desktop14": "ecab25b597d2d2cb3003081e2200711ba095b271e87879f184ee23bc539bb8a3",
    ".kandev/proof/mobile14": "c3f20fd674566be9d90b86bd80062e75812cd4cb8b95662783b1b05982a8e9de",
    ".kandev/proof/d14/changes-panel-multi-repo-indent--expanded.png": "045bb51bb23d55a167ccc75be74da5de9bf643d28b87fcd002e92d3c3d995e8f",
    ".kandev/proof/d14/changes-panel-multi-repo-indent--collapsed.png": "d8b472ac15b848592b2ca40f366d32024aefaa11786e9bc4fa4533bf91f81128",
    ".kandev/proof/m14/mobile-changes-panel--expanded.png": "912824cc689c58e6dfa2a7b4e3c2730d48e41c729c68c9333df45a5d2a26cd74",
    ".kandev/proof/m14/mobile-changes-panel--collapsed.png": "b3747ebad805fdc06d4db9f3bb4d6400d7a688cd6cb76b50d1f8793670b6cf32"
  }
},
{
  "id": "recovery",
  "attempt": 6,
  "resolution": "Session test only. Reused the panel evidence from attempt 5.",
  "revision": "6325de550340419bedae2fb9748673278f042891 + working tree",
  "digest": "28d804b903ee86d405967eb309456855a398faf6a3f8cd01a282b7679ae2567b",
  "observed": "Search retained the explicit history expansion. A locked index kept MM status, retry staged the edit and unstaging restored an unstaged edit. The second checkout remained clean.",
  "evidence": [
    ".kandev/proof/desktop14",
    ".kandev/proof/mobile14"
  ],
  "verdict": "pass",
  "review": {
    "desktop/pending": {
      "capture": ".kandev/proof/d14/changes-panel-multi-repo-indent--pending.png",
      "simplicity_verdict": "pass",
      "simplicity": "Git work and history stay available while PR links are missing.",
      "visual_verdict": "pass",
      "visual": "Commit rows remain indented below the local trees."
    },
    "desktop/failure": {
      "capture": ".kandev/proof/d14/changes-panel-multi-repo-indent--failure.png",
      "simplicity_verdict": "pass",
      "simplicity": "The failure identifies the affected repository and retains the retry action.",
      "visual_verdict": "pass",
      "visual": "The error message leaves Stage all visible."
    },
    "desktop/recovered": {
      "capture": ".kandev/proof/d14/changes-panel-multi-repo-indent--recovered.png",
      "simplicity_verdict": "pass",
      "simplicity": "The PR links return after reload and the first history can be expanded.",
      "visual_verdict": "pass",
      "visual": "The header separates the PR state from file counts and commit actions."
    },
    "phone/pending": {
      "capture": ".kandev/proof/m14/mobile-changes-panel--pending.png",
      "simplicity_verdict": "pass",
      "simplicity": "Git work and history stay available while PR links are missing.",
      "visual_verdict": "pass",
      "visual": "Commit rows remain indented below the local trees. Single-file sections show the folder and filename next to the section label."
    },
    "phone/failure": {
      "capture": ".kandev/proof/m14/mobile-changes-panel--failure.png",
      "simplicity_verdict": "pass",
      "simplicity": "The failure identifies the affected repository and retains the retry action.",
      "visual_verdict": "pass",
      "visual": "The error message leaves Stage all visible. Single-file sections show the folder and filename next to the section label."
    },
    "phone/recovered": {
      "capture": ".kandev/proof/m14/mobile-changes-panel--recovered.png",
      "simplicity_verdict": "pass",
      "simplicity": "The PR links return after reload and the first history can be expanded.",
      "visual_verdict": "pass",
      "visual": "The header separates the PR state from file counts and commit actions. Single-file sections show the folder and filename next to the section label."
    }
  },
  "sha256": {
    ".kandev/proof/desktop14": "ecab25b597d2d2cb3003081e2200711ba095b271e87879f184ee23bc539bb8a3",
    ".kandev/proof/mobile14": "c3f20fd674566be9d90b86bd80062e75812cd4cb8b95662783b1b05982a8e9de",
    ".kandev/proof/d14/changes-panel-multi-repo-indent--pending.png": "1f6caa64f4c05a2d412fe8fe81d04e3b67f721caa79284554a9a04a548a6d9b1",
    ".kandev/proof/d14/changes-panel-multi-repo-indent--failure.png": "47ad62365f3eb96b9d5aed4685c70fa75d6094fd877536daa2923b0dcddc2ca2",
    ".kandev/proof/d14/changes-panel-multi-repo-indent--recovered.png": "08feddcacbd26c2ecb2342423704576b177d556769fab0441d4d046cc20a3b4c",
    ".kandev/proof/m14/mobile-changes-panel--pending.png": "127e5dc1f1b7d0d0afa26cf11c6ad6b2cd2ced04a8a10766c2da70aab8686bfc",
    ".kandev/proof/m14/mobile-changes-panel--failure.png": "de8797ad13bc2d26e45a6c693be6d46f1a9f1047e6e435aeeb4d42b2da59ac41",
    ".kandev/proof/m14/mobile-changes-panel--recovered.png": "84e44a94f19730ac9d2feeeded1dfcc89bea68e98db0f6ee82030a1245d49098"
  }
}
]
```
