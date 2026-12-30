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

## Batch related work

1. **Write regressions alongside changes.** Run cheap checks immediately.
   Group expensive failing cases for the same package and run them together
   before changing the covered behavior. Check high-risk assumptions early,
   especially permissions, data loss, migrations and concurrency. Keep the
   first failure. Never claim a failing baseline you did not observe.
2. **Finish independent coding before expensive verification.** Group edits
   that invalidate the same packages. Format changed files and inspect the
   diff. For versioned plans, use the [batch checkpoint](docs/specs/guide/plans-and-work-orders.md#batch-checkpoint).
   Respect start dependencies. A coding checkpoint cannot close a work order.
3. **Verify the integrated candidate once.** Run the smallest combined set of
   affected regressions with compatible tags, fixtures and environments. For
   example, from a Go module use `go test -trimpath -run '^(TestA|TestB)$' ./path`.
   Match required build tags and keep race tests separate. From `apps/web`
   pass related files to one `pnpm exec vitest run`. Record each outcome.
   Verify the affected target builds or runs before opening a PR. Reuse an
   equivalent passing check. A package test alone cannot prove application
   wiring, generated assets or a different build configuration.
4. **Use CI for breadth.** Avoid routine local full builds, typechecks,
   compatibility matrices, race scans and browser suites. Verify actual jobs,
   filters, permissions and head. Keep required uncovered proof local or
   blocked. Normal commits format Go files. For backend changes confirm
   `Backend Static Checks` runs the lint step. Diagnose a failure or fill a
   coverage gap with `bash scripts/lint-go-changed <changed-go-files>` from
   the root. Never call `golangci-lint run` directly for backend packages, since
   it bypasses the wrapper's memory and CPU limits. On a constrained host a
   deliberate manual run can set `KANDEV_GO_LINT_TIMEOUT=15m` (default 5m,
   range 1m–30m).
5. **Bound local load.** Run one heavy job at a time per task: a full Go or
   Vitest suite, a race run, lint or E2E. Never start parallel shards of a suite
   yourself, since worker limits apply to each process. Only the managed E2E
   runner may shard, within its memory checks. Run a full suite locally only
   when the user asks for it or CI cannot cover it. After a rebase rerun
   affected tests only. Exit code 137 usually means the job was killed for
   memory. Do not retry it unchanged: narrow it or leave it to CI. Do not chain
   broad checks into one unattended script. Finish or stop your background
   checks before handing off.

Aim for 2–5 minutes per cheap check, 10–15 minutes across integration and
15–20 minutes for integrated QA. After corrections target affected and
adjacent cases, usually about five minutes. Expand when shared inputs change.

## Publish and review

When authorized to open a PR, prefer ready for review once implementation
checks and normal hooks pass. Respect local-only scope, explicit draft
requests, required prior approvals and fork restrictions. Record held runs
for a maintainer. Never claim a skipped or pending check passed.

When publication before independent review is authorized, run QA while CI
and external reviews run. Otherwise complete required review first. Test
the main outcome, a failure and an adversarial case. For UI, group affected
Playwright journeys per project and independently inspect simplicity and
visual quality on desktop and relevant phone layouts.

Route blocked builds and urgent risks immediately. Explore related states
before batching other findings. When explicitly authorized, the reviewer
can [fix localized presentation issues](.agents/skills/feature-workflow/references/review.md#localized-corrections)
after independent QA. The implementer independently checks that patch,
integrates accepted QA, CI and external fixes, refreshes affected evidence
on stable inputs and owns the push.
Follow the [review collection procedure](.agents/skills/pr-fixup/references/waiting.md#initial-review-window).
Recheck the new revision, renew affected approval and verify final checks.
Opening a ready PR never authorizes merge or deployment.

## Wait without starting another build

Use the [shared host queue policy](.agents/skills/feature-workflow/references/ci.md#local-go-queue-budget).
Switch to independent work after two minutes of lock contention. At five
minutes reconsider CI coverage and record any mandatory blocker.
On Linux, selector and pending wait responses include `host_go_locks` when
available. These counts describe the whole host. They cannot establish
whether your job is queued. A null snapshot means unknown. The lint queue
can precede the linter timeout. Compiler waits can consume that timeout.
After a timeout confirm termination and change the conditions before retrying.
Avoid identical retries, duplicate warm-ups and repeated process listings.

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

## Playwright source coverage evidence

Playwright source coverage is an optional observation layer for maintainers.
It never selects tests, changes assertions or gates, or feeds timing, retry or
selection readers. Full `main` pushes still build and verify the private source
lookup. Runtime profiling is paused across CI because it slowed E2E journeys.
Both shard cohorts skip collection and compaction. The report skips index
generation and upload even when the lookup is valid and all checks pass.

For local profiling, build with `KANDEV_E2E_SOURCE_MAPS=1 make build-web-e2e`
and run with `E2E_SOURCE_COVERAGE=1 E2E_SOURCE_OUTPUT=<dir>`. Omit the runtime
flag or set it to `0` to compare the same build without collecting observations.

Local reproduction and index interpretation are documented in
[apps/web/e2e/docs/coverage.md](apps/web/e2e/docs/coverage.md).
Use `source-index.ts --local <sample>` for untrusted local readback; it reports
per-project and per-journey loaded/post-load overlap after removing common
startup, with `null` for zero denominators. Built-in Playwright pages, extra
contexts and closed contexts are observed before navigation and flushed before
close; API-only tests stay browser-free and impossible zero-page execution
records are rejected. Compare collection disabled and enabled on the same
build bytes. Hosted transfer cost, wall time and
whole-catalog completeness remain unmeasured locally. If profiling resumes, only a
successful full `main` run with collection enabled can publish the attempt-qualified candidate artifact
`e2e-source-coverage-index-{run_id}-{attempt}` for seven days; PR, dispatch,
merge-group, selected and local runs never publish. The optional publish step
uses the seconds-form report start with a hard internal deadline and step
timeout, removes stale output, and gates its non-fatal upload on a fresh
successful artifact. Consumers must independently confirm exact workflow, run,
attempt, revision, build digest and complete state before use, and reject
expired, partial, mismatched or unknown indexes. Partial reruns retain
identities for diagnostics only.
