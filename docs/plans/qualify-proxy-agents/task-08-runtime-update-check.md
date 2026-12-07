---
id: "08-runtime-update-check"
title: "Check runtime updates against the qualified matrix"
status: completed
wave: 4
depends_on:
  - "07-activate-qualified-deliveries"
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003
  - REQ-AGENTS-DURABLE-STATE-001
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.5
  - AC-EXECUTORS-REMOTE-AGENT-CREDENTIALS-003.7
  - AC-AGENTS-DURABLE-STATE-001.4
system_design:
  - ../../specs/executors/system-design/remote-agent-credentials.md
  - ../../specs/agents/system-design/agent-durable-state-contract.md
---

# Task 08. Check runtime updates against the qualified matrix

## Summary

Reuse the local qualification runner for candidate versions in
`update-agent-runtime-pins.yml`. A candidate must preserve the evidence
for every qualified managed row it affects before the updater publishes.

## In scope

- Run the opted-in, mock-only suite on the staged candidate catalogue
  before generating the validation delivery record or committing the
  grouped update. Use the same candidate files for proof and publication.
  Verify the chosen package and bundled runtimes rather than falling back
  to the host binary or an unrelated latest release. Include both
  qualified OpenCode families as separate cases when affected. OMP uses the
  same local runner and an observed native floor outside the npm updater.
- Preserve the Phase 1A gateway, ephemeral, and unsafe auth controls in
  `scripts/qualify-codex-acp-auth.mjs`. Replace equality against the
  independent app-server default with a check of the actual bundled
  CLI identity and its inclusive Phase 1A floor. Keep the two candidates
  distinct when the updater validates them.
- Stage packages and Go dependencies before network isolation. Run with
  scratch homes and logs, fixture TLS, and no inherited credentials or
  Git authentication in the install/test subprocesses. Retain trusted
  main checkout and checkout credential settings. Keep publication
  credentials scoped to GitHub write steps after qualification.
- Extend the existing workflow contract test to assert the prepublication
  barrier and opt-in target. Make a missing case, skip, provider
  fallback, partial audit, or fixture failure fail candidate validation.
  Record sanitized provenance and results by case. Record unqualified
  cases as such so a normal CI skip cannot become support evidence.

## Out of scope

- Changes to the updater's default lifecycle, schedule, or PR delivery
  semantics, and any production fixture transport.

## Acceptance

- An unchanged qualified matrix passes the local and CI commands using
  only local fixture responses. CI attempts the staged candidates and
  blocks publication when required evidence is missing or fails.
- Both the Phase 1A control and new full-turn check run without exact
  production CLI version requirements or provider credentials.

## Verification

```bash
node --test scripts/update-agent-runtime-pins.test.mjs
python3 .github/scripts/update-agent-runtime-pins-workflow-contract_test.py
python3 .github/scripts/lint-action-pinning_test.py
zizmor .github/workflows
node scripts/qualify-codex-acp-auth.mjs
git diff --check
```

Execute the workflow's qualification run block locally with a staged
catalogue and the qualified managed cases. Record the command and cases
that ran. Exercise its failing path with one missing required candidate
as a workflow-contract test, without publishing a PR.

## Files likely touched

- `scripts/qualify-proxy-agents.mjs`
- `scripts/qualify-codex-acp-auth.mjs`
- `.github/workflows/update-agent-runtime-pins.yml`
- `.github/scripts/update-agent-runtime-pins-workflow-contract_test.py`

## Dependencies

[Task 07](task-07-activate-qualified-deliveries.md) and its verified matrix.

## Risks

A successful `go test` exit can include skipped cases. Require structured
evidence from each selected row. The privileged updater must publish the
same catalogue that passed the isolated check.

## Parallelism

`sequential`

## Inputs

- `.github/workflows/update-agent-runtime-pins.yml` and
  `scripts/update-agent-runtime-pins.mjs`
- [Qualification evidence](plan.md#shared-fixture-and-evidence) and
  `.github/AGENTS.md`

## Results

Implemented on 2026-12-06.

- Added the prepublication `Qualify managed runtime candidates` step to
  `update-agent-runtime-pins.yml`. It runs the staged catalogue through
  `scripts/qualify-proxy-agents.mjs` for the enabled rows before the delivery
  record and commit. The runner uses a fresh owned scratch tree, a minimal
  vendor environment, a run-scoped evidence directory, and required checks
  and audits. Missing, skipped, failed, incomplete, or reused evidence exits
  nonzero. Vendor turns require loopback isolation; only fixture controls may
  bypass it. Vendor installs and probes use scratch homes and a minimal
  environment, and the runner removes only its own fresh scratch subtree.
- Kept the OMP native check outside the npm updater; the local runner uses
  `KANDEV_QUALIFY_OMP_BIN` or an `omp` found on `PATH`, and fails when neither
  is present.
- Replaced the exact bundled-Codex equality in
  `scripts/qualify-codex-acp-auth.mjs` with an inclusive `0.172.0` identity
  floor. The independent app-server catalogue entry no longer has to match
  the bundled bridge runtime.
- Extended the workflow contract test for the qualification barrier and
  added a failing-path test that removes a required package from a staged
  catalogue and asserts a nonzero runner exit without a PR.
- Ran the qualification run block locally with a staged catalogue and all
  enabled rows. The final run-scoped matrix
  `run-1796617021765-49028c5498d4` passed Codex ACP, Claude, and both
  OpenCode families with exact route sets and required checks. OMP remains
  outside the npm updater and is optional/gated.
- `node --test scripts/update-agent-runtime-pins.test.mjs`,
  `python3 .github/scripts/update-agent-runtime-pins-workflow-contract_test.py`,
  `python3 .github/scripts/lint-action-pinning_test.py`, and
  `zizmor .github/workflows` passed.
- `node scripts/qualify-codex-acp-auth.mjs` passed all Phase 1A controls, and
  `git diff --check` reported no whitespace errors.
