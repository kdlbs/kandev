---
id: "01-account-access"
specification_version: 1
title: "Account access for repository tasks"
status: in_progress
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.29
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.30
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.31
system_design:
  - ../../specs/integrations/system-design/github-account-access.md
---

# Task 01: Account access for repository tasks

## Summary

Issue an account-scoped lease beside repository leases for eligible managed
launches, and route `gh` and HTTPS Git to it for unattached repositories.

## In scope

- The boundaries listed in the [plan](plan.md#technical-approach).
- Updating the managed credential section of `docs/public/executors.md`,
  including the wider reach and the App limit.

## Out of scope

- The exclusions in the [plan](plan.md#scope).

## Acceptance

- Criteria 001.28 through 001.31 hold.
- Existing scratch and repository lease tests pass unchanged.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/cmd/agentctl/github_cli_account.go","apps/backend/cmd/agentctl/github_cli_account_test.go","apps/backend/cmd/agentctl/github_cli_shim.go","apps/backend/cmd/agentctl/github_cli_shim_test.go","apps/backend/cmd/agentctl/github_cli_targets.go","apps/backend/cmd/agentctl/github_credential.go","apps/backend/cmd/agentctl/github_credential_test.go","apps/backend/internal/backendapp/git_credentials.go","apps/backend/internal/backendapp/git_credentials_scope_test.go","apps/backend/internal/gitcredentials/broker.go","apps/backend/internal/gitcredentials/broker_test.go","apps/backend/internal/gitcredentials/reissue.go","apps/backend/internal/github/controller_auth.go","apps/backend/internal/github/credential_broker.go","apps/backend/internal/githubauth/broker_request.go","apps/backend/internal/orchestrator/executor/executor_credentials.go","apps/backend/internal/orchestrator/executor/executor_credentials_account.go","apps/backend/internal/orchestrator/executor/executor_credentials_account_test.go","apps/backend/internal/orchestrator/executor/executor_credentials_test.go","docs/public/executors.md"],"scenarios":[{"id":"grant-boundary","ac":["AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.30","AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.31"],"owner":"01-account-access","risk":"high","cadence":"early","setup":"PAT, CLI, App, executor-mode, explicit-token and unauthorized-actor workspaces","action":"launch, redeem and reissue; then rotate or disconnect","expected":"only eligible PAT and CLI launches get the scope; ineligible launches still succeed; redemption stops after revocation","check":"broker, authorizer and executor tests","surfaces":[]},{"id":"gh-outside","ac":["AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28"],"owner":"01-account-access","setup":"repository scope plus account scope","action":"gh with outside URL, --repo, GH_REPO, API path and checkout; then an attached target","expected":"outside targets use the account lease, attached targets the repository lease, other hosts are rejected","check":"shim tests with a fake broker and runner","surfaces":[]},{"id":"git-outside","ac":["AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.29"],"owner":"01-account-access","setup":"repository and account scopes","action":"credential helper get for attached, unattached, failing attached and other-host paths","expected":"unattached uses account; failing attached does not fall back; other host is refused","check":"credential helper tests","surfaces":[]},{"id":"live-journey","ac":["AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.28","AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.29"],"owner":"01-account-access","setup":"a restarted managed task attached to one repository, with access to a second private repository","action":"view its pull request with gh, then clone and fetch it over HTTPS","expected":"both succeed with the workspace account","check":"manual run on a built instance","surfaces":[]}]}
```

## Verification

Highest risk: a failed or revoked repository lease silently falling back to
account access. The `git-outside` and `grant-boundary` checks cover it.
Write the failing shim regression first.

```bash
(cd apps/backend && go test -trimpath ./internal/gitcredentials ./internal/backendapp ./internal/orchestrator/executor ./cmd/agentctl)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/backend/internal/githubauth/broker_request.go`
- `apps/backend/internal/github/credential_broker.go`
- `apps/backend/internal/github/controller_auth.go`
- `apps/backend/internal/gitcredentials/broker.go`
- `apps/backend/internal/gitcredentials/reissue.go`
- `apps/backend/internal/backendapp/git_credentials.go`
- `apps/backend/internal/orchestrator/executor/executor_credentials.go`
- `apps/backend/cmd/agentctl/github_credential.go`
- `apps/backend/cmd/agentctl/github_cli_shim.go`
- `apps/backend/cmd/agentctl/github_cli_targets.go`
- `apps/backend/cmd/agentctl/github_cli_shim_test.go`
- `apps/backend/cmd/agentctl/github_credential_test.go`
- `apps/backend/internal/gitcredentials/broker_test.go`
- `apps/backend/internal/backendapp/git_credentials_scope_test.go`
- `apps/backend/internal/orchestrator/executor/executor_credentials_test.go`
- `docs/public/executors.md`
- `apps/backend/cmd/agentctl/github_cli_account.go`
- `apps/backend/internal/orchestrator/executor/executor_credentials_account.go`
- `apps/backend/cmd/agentctl/github_cli_account_test.go`
- `apps/backend/internal/orchestrator/executor/executor_credentials_account_test.go`

## Dependencies

None.

## Risks

See the [plan](plan.md#risks).

## Parallelism

`sequential`

## Inputs

- System design: account access beside repository leases.
- Scratch CLI tests in `internal/orchestrator/executor/executor_credentials_scratch_test.go`.

## Resume

```json
{"progress":"Code and documentation committed; PR #6460 review fixes applied on top of 22c56adc5f","files":"See Files likely touched","evidence":"See Results","remaining":"live-journey scenario","next":"Deploy the build, restart a task attached to one repository, then view, clone and fetch a second private repository"}
```

## Results

2026-12-30, working tree over `03832454ea`, macOS.

- Baseline: the new shim, helper, lease, authorizer and executor cases failed
  before the change for the expected reasons.
- `grant-boundary`, `gh-outside`, `git-outside`: passed in the focused tests for
  `gitcredentials`, `githubauth`, `github`, `cmd/agentctl` and the scope tests in
  `backendapp` and `orchestrator/executor`.
- A built `agentctl` with a fake broker routed `gh` and `git credential fill` to
  the account or repository lease as designed. It first exposed a second
  validation in the Git helper that rejected the account lease, now fixed.
- Static review by a second session found three routing defects (URL and API
  targets, host comparison, API host order). Each has a regression and is fixed.
- The `executor` package and the failing `backendapp` tests produced the same 32
  failures on an untouched copy of `HEAD` and on the change.
- `cmd/agentctl` is flaky on both: over 10 runs, untouched `HEAD` failed twice
  and the change once. A Go runtime `signal_recv` crash appeared once on each.
- Review fixup on PR #6460: a positional repository operand routes to the attached
  lease, the API host matches case-insensitively, a placeholder in a query string
  no longer skips the endpoint, and an account fallback requires the effective
  host. `cmd/agentctl` passed all 252 tests in two verbose runs with
  `-trimpath -count=1`; the runtime crash did not recur in those runs.
- Documentation no longer says executor inheritance limits repository access.
- Changed-file lint after the fixup: 0 issues.
- `live-journey`: not run.
