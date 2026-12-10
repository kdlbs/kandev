---
created: 2026-12-03
status: implemented
requirements:
  - REQ-CI-ACTIONS-SECURITY-001
  - REQ-CI-PR-WALK-003
  - REQ-CI-PR-REVIEW-004
  - REQ-CI-PR-FAIL-005
  - REQ-UI-PR-WALKTHROUGH-001
system_design:
  - ../../specs/ci/system-design/privileged-workflow-inputs.md
  - ../../specs/ci/system-design/unified-contributor-pr-automation.md
  - ../../specs/ui/system-design/pr-walkthrough.md
legacy_specs: []
---

# Restore existing PR workflow events

## Evidence

The opening, synchronize, and reconciliation runs all concluded with
`startup_failure` and zero jobs. This matches GitHub's default event block for
public repositories. Enforcement began on December 2, 2026. [Opening run](https://github.com/kdlbs/kandev/actions/runs/47135409738),
[synchronize run](https://github.com/kdlbs/kandev/actions/runs/47150240161),
[reconciliation run](https://github.com/kdlbs/kandev/actions/runs/47135452704),
[GitHub policy](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target#default-policy-for-pull_request_target).

On December 3, 2026, the repository Actions policy API returned zero policies
with `has_parents=true`. GitHub Actions was enabled, both workflows were active,
and `PR_WALKTHROUGH_ENABLED` was `true`. GitHub reported administrator access
for the current repository credential.

Nine workflow files on `main` use `pull_request_target`. A recent run of each
of the seven other workflows also reported `startup_failure` with zero jobs.
They handle Claude and OpenCode review, preview environments, documentation
coverage, UI evidence, size labels, and revocation of stale merge approval.

PR #5701 was open during the initial diagnosis. It merged on December 3 at
23:46 UTC. GitHub still serves its pull head ref at
`e71b63e743157483354f5c85aaaef198e00e3e31`. The trigger label was available in
the repository and absent from the PR. The PR body had no walkthrough callout.
The canonical public URL returned HTTP 404. [PR #5701](https://github.com/kdlbs/kandev/pull/5701)

## Technical approach

Apply the exact repository policy in the [administrator runbook](../../../GITHUB-OPERATIONS.md#pr-workflow-event-policy).
One policy admits the nine exact paths and all four events those files declare.
The allowed events also cover same-repository review and preview runs, docs
coverage in the merge queue, and manual docs and UI evidence runs.

Generation, publication, and linking depend on base-controlled execution and
have separate model, storage, and PR write permissions. Reconciliation needs a
trusted PR body writer on description edits.

The existing workflows check out `github.workflow_sha` with credential
persistence disabled. Generation checks the exact PR head Git object and
exports a bounded set of files as data. The event policy lets GitHub reach
the job gates that enforce those boundaries.

A switch to `pull_request` would let PR changes control the workflow definition
and change access to credentials for forks. A split across events would
require a new contract for trusted inputs, artifact provenance, and writeback.
The scoped policy restores the existing event contract.

## Scope

- Repository Actions policy for the nine workflows that use
  `pull_request_target`, including the two walkthrough workflows.
- Readback of existing event coverage and observation of fresh PR event runs.
- Fresh generation, public HTML, and PR description readback for #5701.
- Claude fork job permissions and the dedicated OpenCode review environment.

## Out of scope

- Renderer, publication format, credential rotation, and provider settings.
- CodeQL configuration.

## Verification

The workflow contract, history, and PR body helper tests cover trusted
execution, exact-head data, job permissions, and managed links. Verify the
saved policy admits each targeted file's existing events. Use the run's render
receipt and HTML artifact to verify publication and linking for the current
head of #5701. Use the commands in the work order.

## Work order

- [x] [Restore PR workflow events and verify PR #5701](task-01-restore-walkthrough-policy.md)
- [x] [Tighten Claude permissions and isolate trusted OpenCode review](task-02-harden-privileged-workflows.md)

## Results

Policy 22111 is active. Its saved targets and events cover the nine workflows.
The workflow contract, pinning, PR body, and history checks pass on the
hardening patch. The OpenCode environment has one branch rule for `main`.
PR #5701 generated and published the exact-head HTML. GitHub completed the
link job, and the live PR description contains the canonical callout.
[Fresh run](https://github.com/kdlbs/kandev/actions/runs/47233423627) · [PR #5701](https://github.com/kdlbs/kandev/pull/5701)
