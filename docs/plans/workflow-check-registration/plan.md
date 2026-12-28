---
created: 2026-12-28
status: implemented
requirements:
  - REQ-TASKS-STEP-AUTHORITY-003
  - REQ-TASKS-STEP-AUTHORITY-004
  - REQ-TASKS-STEP-AUTHORITY-005
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
legacy_specs: []
---

# Verify required GitHub checks during Delivery

## Overview

Tasks owns the decision to advance and the recovery message. Apply the existing
[requirements](../../specs/tasks/requirements/workflow-completion.md) and
[registration design](../../specs/tasks/system-design/workflow-completion.md#github-registration-decision)
in one work order so the same failure drives the evaluator and banner tests.

## Root cause

On [PR #6359](https://github.com/kdlbs/kandev/pull/6359) at 86eb811, GitHub
reported seven successful requirements. The Full CI Gate rule pins app 15368.
The combined status returned ID 62712685414 without a creator. The matching
history item identified Bot 41898282. GitHub returned that bot for
github-actions[bot] and app 15368 for github-actions. Both status matchers
reject every nonzero app pin. Separately, run 52325083442 produced three
required results from full-ci.yml, whose labeled, synchronize and reopened
trigger list fails the action allowlist. An earlier guard rejects all four workflow paths
before trigger evaluation. GitHub returned plain .github/workflows/\*.yml
paths for runs 52325083442, 52319809502, 52319809390 and 52319809379.
splitWorkflowRunPath requires an @revision suffix. A read-only GraphQL
nodes query for those four run node IDs returned attempt 1 and file URLs
pinned to 86eb81106907b8d317fc32ac0ae5baf21beb36b1 in kdlbs/kandev.
Any one of these gaps leaves registration unproven. The banner groups that reason with generic read failures and suggests
asking a maintainer. The screenshot does not identify which rejection came first.

## Scope

Repair evidence collection, result classification and banner recovery. Preserve
all other completion predicates, retry controls and authorization. Exclude
repository policy changes, CI reruns, new permissions, automatic overrides,
publication and changes to other providers.

## Technical approach

1. Keep check-run reads independent from legacy commit status reads. Read
   GitHub's combined `/status` only when an unpinned required context may be a
   legacy status or a pinned context lacks a matching check run. Filter the
   response to required contexts; do not page through unrelated status history.
   For app pins, verify the status creator through its canonical `slug[bot]`
   identity and same-host `/apps/{slug}` and `/users/{slug}[bot]` lookups.
   Never compare the two ID namespaces directly or infer identity from display
   text or URLs. A legacy status has no PR event ID, so only a status in the
   creation epoch can register. Keep it unknown after a later promotion unless
   trusted producer-to-event linkage is available.
2. Match the verified YAML event set. GitHub's run event does not reveal
   which PR action fired. For pull_request defaults or a nonempty subset of
   opened, synchronize, reopened and labeled, require exact candidate, branch,
   current attempt and job. Accept creation at or after PR creation, including
   the same second. Keep valid same-head results through draft promotion
   because this set cannot trigger on ready_for_review. Verified exact-head push
   runs can register while a PR remains draft, without a ready epoch. Re-read the current
   timeline and invalidate a decision if promotion occurs between snapshots.
   Require a fresh ready-only run strictly after the latest promotion.
   Reject ambiguous mixed ready types, unsupported filters and stale attempts.
   Reconfirm status ID, producer, latest attempt, epoch, inventory and PR on
   the second read, even when both conclusions are green. Every required
   result must pass. Preserve pending, failed and held outcomes.
3. Follow the [approval contract](../../specs/tasks/system-design/workflow-completion-continuity.md#approval-and-recovery)
   and the headline mapping below. Localize every label and preserve
   accessible progress, details and recovery controls.

## Edge cases and implementation order

**Collect complete evidence first.** Both clients read one combined status
page. mergeChecks also lets a check run shadow a same-name status. Keep
display aggregation unchanged. For completion, collect paginated raw runs
and current statuses independently before reduction. Use exact required
contexts and producer identity. If two sources could satisfy the same rule,
keep it unresolved unless every applicable obligation is proven. Never allow
a successful run to hide a failing required status. Test page two and a
missing final page through both clients.

**Resolve ordinary run paths.** Retain Actions node_id in the shared conversion.
Accept a clean relative workflow path for matching in findCurrentRequiredWorkflow
and proveWorkflowRunRegistration. For a bare path, batch the selected nodes
with the authorized GraphQL executor. Verify node ID, runAttempt, file.path,
repositoryName and the host, repository, immutable SHA and exact path in
file.repositoryFileUrl. Extract identity only. For push use the verified
head repository and SHA. For pull_request allow the proven head fork and
head SHA or an independently verified execution merge revision in the base
repository for this exact PR. For pull_request_target require the base
repository at its proven execution base revision. Preserve run association
base identity during conversion. Never substitute today's base tip. Reject
conflicting pins, partial data, unexpected origins and mutable refs. Never
follow provider-supplied URLs or expand authorization to a fork.

### Request budget

Keep the existing 32-request and 60-second evaluation caps. These are fixture
targets to verify on both clients, assuming one applicable ruleset, one
pinned app and four runs. Count every HTTP page, retry and additional lookup.

| Fresh reads                                              | Per pass | Two passes |
| -------------------------------------------------------- | -------: | ---------: |
| PR, protection, ruleset list and detail                  |        4 |          8 |
| Check runs, optional combined status, workflow runs      |        3 |          6 |
| GraphQL timeline plus run nodes and selected thread data |        1 |          2 |
| Jobs grouped by run and attempt                          |        4 |          8 |
| App and bot lookups for the pin                          |        2 |          4 |
| Total before immutable content                           |       14 |         28 |

Use one authorized GraphQL query with aliased object expressions for the four
verified immutable YAML blobs. Reject missing or truncated blobs. Reuse
only immutable content by host, repository, SHA and path within the evaluation.
Recheck mutable app and bot identities every pass. Combine first-page thread
fields with the timeline where selected. Count extra pagination separately.

- Base total 29, including at most one combined status request per pass when a
  required status context needs it. One extra check-run or workflow page per
  pass totals 31.
- One human review page per pass totals 31 with single-page CI. Reconfirm
  selected review and thread evidence before admitting movement.
- One pending deployments read each pass totals at most 31 without review.
  A proven blocker can stop before pass two. Never advance on a partial read.
- Combining all three extras projects 35. Stop before request 33, surface
  incomplete evidence and retain bounded retry. Test this overflow as well
  as page two success. Do not promise success for arbitrary inventories.

### Classification and recovery

**Separate registration and outcome.** requiredCheckRunHasCurrentJob currently
requires success. Match one job by check ID within the verified attempt,
then classify its consistent state. Expose pending, held or failed results
through the mapped reasons and safe links. Missing or conflicting identity
remains unknown. Keep success mandatory for advancement. Compare internal
proof IDs across reads because CompletionCheckEvidence currently compares
display fields without status IDs, attempts or promotion IDs. A replacement
green result or a draft cycle between reads must invalidate the snapshot.

**Clear stale recovery state.** A completed evaluation omits summary from
the recovery GET. The hook currently falls back to the older task summary.
For conditions distinguish an authoritative empty response from loading
or failed reads. Clear obsolete actions and text. Preserve independent wait
summaries. Ignore stale responses including pending-state cleanup after
switching tasks or starting a newer request. Test reconnect, delayed retry
and successful completion before the live task update arrives.

## Approval and recovery

A required workflow may be held before GitHub creates any jobs. Today
evaluateRequiredChecks returns check_registration_unknown before checking
Held, and the existing provider test injects an already registered check.
Exercise the real read path with zero jobs. A hold explains a blocker and
never supplies a successful result.

- Reuse the fork approval classification in workflow_attention.go on fresh,
  authorized data. Require the current PR, head, workflow and latest attempt,
  a completed fork approval gate with action_required and a successful
  empty jobs read. With zero jobs, classify approval only for an
  unambiguously matched pinned required_workflows rule. A named check
  alone stays unverified. Do not infer producers from YAML job names.
  An unreadable job list or ambiguous fork cannot prove approval.
- Read pending_deployments only for a proven waiting required workflow or
  a waiting required job with verified environment association. Require
  pending reviewers for the matching environment and exclude unresolved
  timers and custom protection rules. If the job cannot be tied to the
  environment, show a generic hold. A green required job remains green
  when an optional downstream deployment waits in the same run.
- Prioritize a verified required hold over missing registration for its
  absent jobs. Keep all other unknowns blocking. Sort by required context
  and run ID. Refresh to expose remaining blockers. Rejection, cancellation
  and failure stay blocked. Missing evidence alone cannot prove rejection.
- Canonicalize run links to /{owner}/{repo}/actions/runs/{id} after
  validating HTTPS origin, repository and selected positive run ID.
  Fall back to the safe PR URL. The UI parses the resulting pathname,
  labels exact run paths "View run" and PR paths "View PR", and uses a
  neutral "View details" for other safe links. No url_kind field.
- Keep configured human PR approval independent of CI and deployment review.
  Require a current eligible human review when selected. A bot, author,
  dismissed approval or old head cannot satisfy it. Preserve the existing
  review policy without adding repository-wide merge eligibility checks.
- Use the existing automatic recovery schedule and manual retry. Re-read
  after approval within the existing deadline and request budget. Approval
  alone never advances Delivery. Recheck all selected conditions before a
  single transition. Drop old proof on new commits, reruns or task changes.
  After exhaustion respect retry_at before allowing a manual retry. No GitHub writes, automatic
  approvals, new polling loop or live task moves.

## Headline mapping

Keep ready and checking state precedence. For exhausted or budget_exhausted
show "Automatic checks paused" with the next permitted retry time. Keep
independent waiting_for_event waits on their existing path. For conditions,
map reasons before the generic blocked fallback. Use existing action codes.

| Reason                       | Headline                                                       | Action                  |
| ---------------------------- | -------------------------------------------------------------- | ----------------------- |
| workflow_approval_required   | Waiting for workflow approval                                  | inspect_required_checks |
| deployment_approval_required | Waiting for deployment approval                                | inspect_required_checks |
| required_check_held          | A required check needs attention                               | inspect_required_checks |
| required_check_pending       | Waiting for required checks                                    | wait_for_checks         |
| required_check_running       | Required checks are running                                    | wait_for_checks         |
| required_check_failed        | A required check did not pass                                  | repair_checks           |
| required_check_not_current   | A required check is out of date                                | rerun_checks            |
| approval_missing             | Waiting for PR review                                          | request_review          |
| approval_unknown             | Kandev couldn't verify PR reviews                              | refresh_evidence        |
| check_registration_unknown   | Kandev couldn't verify all required checks                     | inspect_required_checks |
| checks_unknown               | Kandev couldn't load the checks                                | refresh_evidence        |
| required_checks_unknown      | No required checks were found                                  | inspect_branch_rules    |
| provider_read_failed         | Kandev couldn't refresh workflow details                       | refresh_evidence        |
| checks_access_denied         | The GitHub connection lacks permission to read required checks | refresh_evidence        |

Emit checks_access_denied only for ErrGitHubCapabilityDenied from a required
CI capability check on the selected installation principal. Preserve this distinction at the capability
guard and provider adapter before generic error handling. A 404 or unresolved
private app or bot lookup leaves check_registration_unknown. Unclassified
401/403 responses, timeouts and rate limits get neutral read errors. Add
the four new reasons to workflowCompletionReasons. No new actions.
Use required_check_running only for verified in-progress jobs or workflows,
never a pending status normalized to in_progress. Other blocked conditions
retain the generic blocked label and their details.

## ASCII UI preview

UI-01. Selected conversation, Delivery blocked after reload.
AC-TASKS-STEP-AUTHORITY-005.2 and AC-TASKS-STEP-AUTHORITY-003.3.
Keep the existing banner and wrapping order. Spacing is illustrative.

```text
Before
Cannot read checks. Ask a maintainer for access.

Desktop
Kandev couldn't verify all required checks.  View PR  [Check again]
Expected  Required checks for this review
Observed  Check registration is unconfirmed

Phone
Kandev couldn't verify all
required checks.
View PR   [Check again]
Expected
Required checks for this review
Observed
Check registration is unconfirmed
```

Detail values illustrate provider evidence. Retry shows checking, then the current outcome.
On completion the conversation reclaims the entire banner area on both
layouts. A separate wait remains visible.

UI-02. Delivery waiting for GitHub approval in the selected conversation.
AC-TASKS-STEP-AUTHORITY-003.3 and 005.2. Keep the existing details and
retry control. The link opens GitHub for a human decision.

```text
Desktop
Waiting for workflow approval        View run  [Check again]

Phone
Waiting for workflow approval
View run   [Check again]
```

Use "Waiting for deployment approval" for a verified environment review
and "Waiting for PR review" with "View PR" for a missing human review.
After approval show "Required checks are running" only once jobs are running.

## Tests

AC-TASKS-STEP-AUTHORITY-003.1 and 004.1–004.2 cover independent human
review, fresh evidence, bounded recovery and exactly one transition.

AC-TASKS-STEP-AUTHORITY-003.2 requires the seven-result replay plus one-at-a-time
negative variants. AC-TASKS-STEP-AUTHORITY-003.3 and 005.2 use status-label
tests and the recovery journey. Run the [focused commands](task-01-registration.md#verification) in order.
Leave broader suites to Backend Tests, Frontend Tests and E2E Tests in CI.

## E2E tests

Use condition/blocked summaries for evaluations and wait/waiting with
waiting_for_event for independent waits. Replace the old maintainer assertion
in workflow-completion-capture.ts and both browser specs.
Extend the workflow completion journey in Chromium and mobile Chrome with
registration uncertainty, reload and retry. Capture the wrapped headline,
available actions and recovery on both surfaces. Repeat UI-02 with a jobless
fork hold, deployment review and missing PR review. Verify link targets,
reload, automatic refresh and manual retry on desktop and phone.

## Work orders

- [x] [01 Verify registration and explain missing evidence](task-01-registration.md)

## Verification results

The fixup regressions reproduced before the fixes and pass on commit
`30118a7d7d06da2545405236580178fe222fbe03`. Focused Go tests passed across
six packages. Web lint, type checking, localization checks and all 20 status
component tests passed. Rebuilt desktop and phone browser suites each passed
five tests on isolated E2E port offset 28. One earlier rerun hit a shared
runner port collision and was discarded; the isolated rerun passed. The work
order records the reviewed captures and private logs. No live workflow was
changed.

## Risks

A different producer can publish the same name. Missing creator metadata,
ambiguous identity, unavailable endpoints or exhausted budgets must block
completion. The live PR is diagnostic context only. Use deterministic fixtures.

## Open questions

None.
