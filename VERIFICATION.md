# Focused verification for contributors and agents

Use this policy with any workflow, including a direct branch or fork PR.
Explicit requirements, mandatory hooks and approved plan gates still apply.
The times below are scheduling targets. They never turn missing proof into a pass.

## Choose the smallest useful check

From the repository root, `python3 scripts/verify.py select --json` suggests
local checks, integrated QA and potential CI workflows from tracked and untracked
changes. Use `--base upstream/main` when that is the PR base. Inspect unmapped
paths and shared dependencies yourself. Check the owning module, assess risk
and choose a focused regression. Broaden coverage if the boundary is unclear.
An unmapped file alone does not require the full suite. The selector neither
runs tests nor confirms CI coverage.

1. **During development** aim for 2–5 minutes per change. Reproduce the issue
   with the smallest meaningful failing regression, make it pass and check
   changed-file formatting and lint. For Go, target the package with
   `go test -trimpath -run '^TestName$' ./path` from its module. For web, use
   `pnpm exec vitest run path/to/file.test.ts` from `apps/web`. Check docs
   and tooling with relevant validators or fixtures. Exercise high-risk
   boundaries such as data loss, migrations and permissions early.
2. **At integration** budget 10–15 minutes across the candidate for uncovered
   behavior and required implementation checks. Group related checks. Avoid a
   fresh build, typecheck, broad audit or browser suite per work order.
3. **Review once** on the integrated candidate, typically 15–20 minutes.
   Include the main outcome, a failure path and an independent adversarial
   probe. For UI, run the affected managed Playwright journeys together per
   project, inspect desktop and phone where relevant, and judge simplicity and
   visual quality. Reuse valid captures. If there is no separate review phase,
   complete the integrated checks before requesting review. Honor any required
   independent sign-off. After corrections target affected and adjacent cases
   (about five minutes), broadening only for changed dependencies or new risk.
4. **Publish** with normal hooks and fresh evidence. Leave full Go, race,
   database matrices, compatibility, typecheck, Vitest and Playwright suites
   to matching CI jobs. Run broader checks locally when explicitly required,
   when a concrete failure needs diagnosis or when required proof lacks CI
   coverage. Verify actual selectors, skips, permissions and the PR head.
   Record pending jobs or fork approval holds in an authorized PR. Never
   count them as success, bypass required gates or grant yourself permissions.

## Wait without starting another build

Use the [shared host queue policy](.agents/skills/feature-workflow/references/ci.md#local-go-queue-budget).
Switch to independent work after two minutes of lock contention. At five
minutes reconsider CI coverage and record any mandatory blocker.

For a long noninteractive check, use one handle on the same POSIX host and
account. The absolute handle works even when `TMPDIR` changes.

```sh
python3 scripts/verify.py run --timeout 120 -- python3 scripts/plan.test.py
python3 scripts/verify.py wait /path/from/handle --timeout 300
```

A pending observation exits 124 and leaves the process running. Wait again
on the same handle. A finished observation returns the command's exit code.
Inspect the private log on failure. A lost worker without an exit record
reports `lost` and exits 125. Read the JSON state because a command can also
return 124 or 125. Confirm the original command stopped before retrying.
Keep the revision and inputs with evidence, copy needed proof before removing
the temporary directory, and never publish raw logs with sensitive content.

## Change-aware PR checks

Draft and ready PRs use the same checks. The storage pilot starts in shadow
mode. Read the E2E build decision and the comparison in **E2E Tests Passed**.
The shard manifest artifact carries the proposed files and dependencies.
Compare the timing diagnostics and actual failures before considering a
policy change. A missing comparison, skipped evidence, unknown dependency or
missed failure is a reason to keep full coverage.

Only a reviewed change on the base branch to `.github/scripts/ci-impact.json`
can promote the storage rule from `shadow` to `selected`. Check the dependency
audit and full comparisons in the [rollout plan](docs/plans/change-aware-ci/plan.md)
first. Selected runs retain storage, settings, auth, coordinator, phone, Docker
and task smoke cases. Desktop, helper compilation and applicable unit, database
and platform gates continue. The storage rule excludes Kubernetes compatibility.
Use manual dispatch for full verification of a specific ref. To disable the
pilot globally set the Actions variable `KANDEV_CI_FORCE_FULL=true` before
a new run. This preserves existing irrelevant-path and independent Go test
exemptions. No burst setting changes are required.
