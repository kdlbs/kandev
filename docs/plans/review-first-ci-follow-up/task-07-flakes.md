---
id: "07-flakes"
specification_version: 1
title: "Isolate recurring browser failures"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements: [REQ-CI-VERIFY-004]
acceptance_criteria: [AC-CI-VERIFY-004.2]
system_design: [../../specs/ci/system-design/review-first-verification.md]
---

# Order 07: Recurring browser cases

## Summary

Preserve the assertions for mobile repository actions, Linear ownership,
workspace moves, adopted worktree removal, and desktop plugin editing.
Keep desktop Linear and GitLab ownership as neighboring checks. Only
demonstrated test-layer fixes belong here.

## Acceptance

Each recurring case passes 10 consecutive first attempts and its original
shard context. Pin the source run, attempt, manifest digest, current build and
discovered tests. Preserve first failures and distinguish local host from CI.
Never count count-fallback manifests, selector drift or successful retries as
original-context proof.

## Scenarios

```json
{"version":1,"inputs":["apps/web/e2e/playwright.config.ts","apps/web/e2e/fixtures/backend.ts","apps/web/e2e/helpers/git-helper.ts","apps/web/e2e/helpers/git-helper.test.ts","apps/web/e2e/scripts/plan-shards.ts","apps/web/e2e/scripts/run-e2e.sh","apps/web/e2e/scripts/run-planned-shard.sh","apps/web/e2e/scripts/run-planned-shard.ts","apps/web/e2e/scripts/planned-subshards.ts","apps/web/e2e/scripts/resource-guard.sh","apps/web/e2e/tests/task/mobile-changes-panel.spec.ts","apps/web/e2e/tests/integrations/mobile-linear-watch-dialog-ownership.spec.ts","apps/web/e2e/tests/integrations/linear-watch-dialog-test.ts","apps/web/e2e/tests/kanban/mobile-task-workspace-move.spec.ts","apps/web/e2e/tests/plugins/sidebar-plugin-grouping-state.spec.ts","apps/web/e2e/tests/task/mobile-agent-worktree-adoption.spec.ts","apps/web/e2e/helpers/agent-worktree-adoption.ts","apps/web/e2e/tests/review/mobile-walkthrough.spec.ts","apps/backend/internal/agentctl/server/process/manager_rescan.go"],"scenarios":[{"id":"first-attempts","ac":["AC-CI-VERIFY-004.2"],"owner":"07-flakes","setup":"Fresh pinned build and source-bound exact shards","action":"Repeat the five targets ten times with no retries, then replay each original shard separately","expected":"All selected first attempts pass with repository scope, dialog ownership, moves, removals and edits intact","check":"Playwright project, case selection, attempts, manifests and source process count","surfaces":[]},{"id":"adoption-correlation","ac":["AC-CI-VERIFY-004.2"],"owner":"07-flakes","setup":"Mobile test-owned checkout; existing attachment check before the status timer","action":"Open the adopted Changes root in isolation and after walkthrough","expected":"Status arrives for the same session and removal succeeds; if it fails, correlate the rescan and both directory values before assigning a cause","check":"Session-scoped event, browser trace and agentctl warning","surfaces":[]}]}
```

## Verification

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run e2e/helpers/git-helper.test.ts)
pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/task/mobile-agent-worktree-adoption.spec.ts -- --retries=0 --trace=retain-on-failure
(canonical_tmp=$(cd "${TMPDIR:-/tmp}" && pwd -P) && TMPDIR="$canonical_tmp" E2E_DEBUG=1 pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/task/mobile-agent-worktree-adoption.spec.ts -- --retries=0 --trace=retain-on-failure)
XDG_CONFIG_HOME="${PRIVATE_XDG_DIR:?private directory without Git configuration}" pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/integrations/mobile-linear-watch-dialog-ownership.spec.ts -- --retries=0 --grep 'phone Linear update completion'
(cd apps/web && pnpm exec tsx e2e/scripts/plan-shards.ts --profile "${TIMING_PROFILE:?verified absolute timing profile path}" --output-dir "${OUTPUT_DIR:?private absolute output directory}")
pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/task/mobile-changes-panel.spec.ts tests/integrations/mobile-linear-watch-dialog-ownership.spec.ts tests/kanban/mobile-task-workspace-move.spec.ts tests/task/mobile-agent-worktree-adoption.spec.ts -- --retries=0 --repeat-each=10 --grep 'keeps repository actions scoped|phone Linear update completion|moves a task from a visible action|shows a reported worktree'
pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/plugins/sidebar-plugin-grouping-state.spec.ts -- --retries=0 --repeat-each=10 --grep 'normal Save as and disclosure edits'
(cd apps/web && E2E_SHARD="${SHARD:?original shard}" E2E_RUNNER_PROCESSES="${SOURCE_PROCESSES:?recorded source shard process count}" bash e2e/scripts/run-planned-shard.sh "${MANIFEST:?validated manifest}" -- --retries=0)
```

Use the validated runner/fixture environment, one shard at a time; compare
current discovery before using archived selectors. Check the replay's process
count and test partition against the source shard metadata. Leave exact replay
proof open if the source count is unknown or the runner's resource limits
prevent a match. Audit report attempts because suite-scoped retry overrides
can defeat the CLI option.
If the attachment succeeds but status never arrives, capture the same-session
`work_dir` and `current_work_dir` from agentctl and check the relationship
between the paths and the request ordering. A backend 422 from another
session is not causal evidence. Do not change path validation, restore the
shared reset, or alter the status deadline to obtain a pass.

## Resume

```json
{"progress":"Two E2E fixture fixes are in place. Each of the five targets passed ten first attempts on the local rebased inputs; the desktop ownership neighbors also passed.","files":"apps/web/e2e/fixtures/backend.ts; apps/web/e2e/helpers/git-helper.ts; apps/web/e2e/helpers/git-helper.test.ts","evidence":"One-worker no-retry runs below; historical hosted artifacts 17613182454, 17653043849 and 17699808121.","remaining":"Exact original-shard proof. Artifact 17613182454 is from a run now at attempt 2. Current catalog hashes do not validate the archived placements.","next":"Use source-bound manifests for hosted verification. Keep current and historical inputs separate; don't pass a changed catalog off as an exact replay."}
```

## Results

### Rebased implementation

- The Git fixture regression failed on the rebased code with an inherited SSH
  signing configuration and no signing key. Setting `XDG_CONFIG_HOME` under
  the isolated fixture home made all six Git helper tests pass.
- The backend worker now creates its temporary directory beneath the
  canonical temp root. The test-owned mobile repository, status deadline, and
  production rescan guard are unchanged. The attempted pre-fix rebased
  browser batch stopped at build fingerprint validation, so the baseline for
  the macOS alias remains the Analysis reproduction and canonical-path control.
- With the ambient macOS `TMPDIR` and `XDG_CONFIG_HOME`, Linear ownership,
  worktree adoption and removal, and repository actions including cleanup
  passed together (3 tests, one worker, retries disabled). No assertion,
  cleanup operation, or retry policy was weakened.
- The mobile walkthrough request followed by worktree adoption also passed
  in order on one worker with retries disabled (2 tests, 31.4 seconds).
- With a fingerprint-verified host build, one worker and retries disabled,
  mobile adoption, workspace move, and repository actions each passed
  10/10; desktop plugin Save as/disclosure passed 10/10. In that first
  mobile batch, Linear passed 8/10: two attempts overlapped workflow edits
  and failed the checkout-porcelain guard. The separate stable-checkout
  Linear run passed 10/10 with identical porcelain digests before and
  afterward. Four desktop Linear and GitLab ownership neighbors passed
  without retries. These focused results are not full-shard replay evidence.
- The fresh manifest for `2d07ee808d` validates against the current catalog
  using main timing profile `51397817499`. The targets are on shards 2
  (Linear ownership), 8 (repository actions), 11 (adoption), 19 (workspace
  move), and 20 (plugin editing). This is not an original-shard replay.
- The [first hosted E2E attempt on PR #6241](https://github.com/kdlbs/kandev/actions/runs/51936290281)
  has digest-verified retry summary `17909160698`. Each of the five
  exact target titles appears once with one passing attempt in its
  expected project. This is coverage on another real PR, not validation
  of the unpublished fixture patch. The aggregate attempt failed on a
  container shard, so it is not a full-suite pass.
- Revalidating the unchanged archived manifests on the current catalog
  rejects repository-actions shard 10 (source run `51206978006`, first
  mismatch: `mobile-subagent.spec.ts`), Linear shard 1 (`51308649583`),
  and shard 2 (`51408545215`, both first mismatches:
  `chat-status-bar.spec.ts`). The current adoption shard manifest still
  validates. None of those catalog failures executed a browser test.
- A focused replay of the archived shard-10 mobile pair ran in file order
  with one worker and no retries. Repository actions and cleanup passed.
  The compact-row neighbor reproduced the historical 5.5 CSS px
  filename/stat center offset (2 px permitted). The touch row currently
  uses a baseline-aligned wrapping flex group, which does not guarantee
  equal box centers. Keep this failure open; neither the assertion nor
  production layout was changed in this test-fixture order.

### Historical Analysis

- Stacked standalone mobile adoption, ambient macOS `TMPDIR`: 1 failure
  with no retry. Attachment persisted, but the same task/session had a 422
  before the 15-second `session.git.event` timeout. The standalone instance
  launched with `/var/.../<task>/E2E-Repo`; rescan requested
  `/private/var/.../<task>`. The two spellings of the task root had equal
  device/inode; the configured launch directory's lexical parent has no
  `/private` prefix. The launcher-forwarded warning omits `current_work_dir`,
  so the evidence for the manager input comes from instance setup
  (`WorkDir: req.WorkspacePath`), not a direct field capture at rejection.
- Canonical `TMPDIR` control, same stack and verified build, debug logging
  enabled: 1 pass with no retry; no invalid-work-dir warning. This identifies
  a path-spelling dependency, not an accepted production or fixture fix.
- The mobile batch had one workspace-move pass. The Linear case failed in
  the seed commit before opening the dialog: `makeGitEnv` isolated `HOME`,
  but inherited `XDG_CONFIG_HOME` still supplied `commit.gpgsign=true` and
  SSH signing. The mobile repository-actions case reached cleanup and task
  deletion returned 500 in `path_ownership` with
  `repository_context_unavailable`, matching the historical cleanup symptom.
  Do not attribute this second failure to the adoption rescan without
  separate path evidence.
- The Chromium plugin Save as/disclosure target passed on its first attempt.
- The unchanged Linear target passed once with a private `XDG_CONFIG_HOME`
  containing no Git configuration. This isolates the seed setup dependency; it does not
  make the ambient-config run a pass.
- Separately generated and validated a 28-shard current-stack manifest from
  the verified main timing profile of run `51397817499`. The five targets
  land on shards 2 (adoption), 4 (workspace move), 8 (repository actions),
  17 (Linear ownership) and 18 (plugin editing). This does not restore the
  original placements. Ten-repeat and full-shard passes are pending.
