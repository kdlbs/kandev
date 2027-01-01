---
created: 2026-12-29
status: draft
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
system_design:
  - ../../specs/integrations/system-design/github-account-access.md
legacy_specs: []
---

# Implementation Plan: GitHub account access for repository tasks

## Overview

Agents in repository tasks get `gh` and HTTPS Git access to other repositories
their workspace PAT or named CLI account can reach. One vertical work order,
because neither the broker grant nor the helper routing is usable alone.

## Confirmed cause

`validateGitHubCLITargets` in `apps/backend/cmd/agentctl/github_cli_targets.go`
rejects targets outside the selected repository lease. Launch issues only
repository leases, and the Git helper matches them by exact path.

Reproduction, from a managed task attached only to `kdlbs/kandev`:
`gh pr view https://github.com/kdlbs/acp-go-sdk/pull/11` fails with
`GitHub CLI target URL is outside the managed credential repository`.

## Scope

In scope: criteria 001.28 through 001.31 and the public executor guide.

Out of scope: GitHub App and legacy connections, GitLab and plugin providers,
SSH remotes, tasks whose attachments include no GitHub repository, new settings
or UI, and account access in repository setup scripts.

## Technical approach

Follow [account access](../../specs/integrations/system-design/github-account-access.md).
Paths are relative to `apps/backend/`.

| Boundary | Change |
| --- | --- |
| `internal/githubauth/broker_request.go`, `internal/github/{credential_broker,controller_auth}.go` | Carry `account_scope` |
| `internal/gitcredentials/{broker,reissue}.go` | Validate and match the repository-free account scope |
| `internal/backendapp/git_credentials.go` | Authorize without the empty-inventory rule |
| `internal/orchestrator/executor/executor_credentials.go` | Append the account scope after repository scopes; add its host helper |
| `cmd/agentctl/github_credential.go` | Fall back to it only when no repository scope matches |
| `cmd/agentctl/github_cli_{shim,targets}.go` | Retry selection and validation with it |

Reuse the scratch eligibility and resolver generation checks.

## Tests

Regression first: in `cmd/agentctl/github_cli_shim_test.go`, a repository scope
plus an account scope must run `gh pr view <other repository URL>`. It fails
today with the message above. Criterion mapping is in the work order.

## Work orders

- [ ] [Task 01: Account access](task-01-account-access.md)

## Verification results

Pending.

## Risks

- Wider write reach for agents, accepted in the decision record.
- A matching repository lease must never fall back, or destination and identity
  checks could be bypassed.
- Remote executors with an older `agentctl` keep the restriction.
- Running sessions need **Restart session** to receive the grant.
