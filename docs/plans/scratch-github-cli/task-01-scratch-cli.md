---
id: "01-scratch-cli"
specification_version: 1
title: "Route managed scratch GitHub commands"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-INTEGRATIONS-GITHUB-AUTHENTICATION-001
acceptance_criteria:
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.24
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.25
  - AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.26
system_design:
  - ../../specs/integrations/system-design/github-authentication-01.md
---
# Task 01: Route managed scratch GitHub commands

## Summary

Reproduce the missing shim with `TestScratchGitHubCLI` before changing the
empty-inventory branch. Keep the real account token out of the parent process.

## In scope

Share policy, snapshot, purpose validation and CLI routing across launch and
resume. Document full provider permissions and App limitations in integrations.

## Out of scope

Host account switching, new settings, non-CLI grants and UI changes.

## Acceptance

1. Named account wins in a scratch shell on launch and resume.
2. Denied or stale access cannot fall through to another account.
3. Preserve attached grants, profile overrides and executor inheritance.

## Scenarios

```json
{"version":1,"inputs":[
"apps/backend/internal/orchestrator/executor/executor.go","apps/backend/internal/orchestrator/executor/executor_credentials.go","apps/backend/internal/orchestrator/executor/executor_credentials_test.go",
"apps/backend/internal/backendapp/git_credentials.go","apps/backend/internal/backendapp/git_credentials_scope_test.go","apps/backend/internal/backendapp/orchestrator.go","apps/backend/internal/gitcredentials/broker.go","apps/backend/internal/gitcredentials/reissue.go","apps/backend/internal/gitcredentials/broker_test.go",
"apps/backend/internal/github/credential_broker.go","apps/backend/internal/github/credential_broker_test.go","apps/backend/internal/github/auth_principal.go","apps/backend/internal/github/auth_resolver.go","apps/backend/internal/github/controller_auth.go","apps/backend/internal/github/workspace_settings_service.go","apps/backend/internal/githubauth/environment.go","apps/backend/internal/githubauth/broker_request.go",
"apps/backend/internal/agent/runtime/lifecycle/managed_git_environment.go","apps/backend/internal/agent/runtime/lifecycle/remote_github_env.go","apps/backend/internal/agentctl/server/config/config.go","apps/backend/internal/agentctl/server/config/config_test.go","apps/backend/internal/agentctl/server/process/manager.go","apps/backend/cmd/agentctl/github_credential.go","apps/backend/cmd/agentctl/github_cli_shim.go","apps/backend/cmd/agentctl/github_cli_targets.go","apps/backend/cmd/agentctl/github_cli_shim_test.go","docs/public/integrations.md","docs/decisions/2026-12-23-scratch-github-cli.md"],"scenarios":[
{"id":"authority","owner":"01-scratch-cli","risk":"high","cadence":"early","ac":["AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.25","AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.26"],"setup":"Issue a simulated scratch CLI lease with empty inventory","action":"Vary session, host, actor, purpose, expiry, generation and attachment before redemption and reissue","expected":"Only the authorized current CLI scope succeeds; Git and plugin scopes stay strict","check":"TestScratchGitHubCLI broker rejection matrix","surfaces":[]},
{"id":"scratch-account","owner":"01-scratch-cli","ac":["AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.24","AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.25","AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.26"],"setup":"Isolated Worktree launch, fake work login, workspace personal CLI then PAT","action":"Invoke gh api user --jq .login and a simulated write through task PATH; switch host, resume, then try App, missing credentials, explicit profile, executor mode and attached repository","expected":"Managed calls stay personal, unavailable access fails safely, controls retain prior routing and parent login is unchanged","check":"TestScratchGitHubCLI process exit, identity and fake destination assertions","surfaces":[]}
]}
```

## Verification

Record the red missing-shim case, denial assertions and child outcomes without
secret values. Include a stale lease after attachment and failed host lookup:
the fake host must never receive the command. Use local fixtures only.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/gitcredentials ./internal/backendapp ./internal/github ./internal/orchestrator/executor ./cmd/agentctl -run 'Test(ScratchGitHubCLI|ConfigureGitHubCredentialBroker|ApplyGitCredentialSnapshot|GitHubCLIShim)')
git diff --check
```

## Files likely touched

Scenario inputs above; start at `executor_credentials.go` and
`githubBrokerScopeAuthorizer.AuthorizeGitCredential` in `git_credentials.go`.

## Dependencies

None.

## Risks

A missing repository ID is not permission. Reject ambiguous inventory and
unsupported remote contracts; check both sides of credential resolution.

## Parallelism

sequential

## Inputs

[GitHub authentication](../../specs/integrations/requirements/github-authentication.md)
and the linked design's managed scratch section.

## Results

`go test -trimpath -tags fts5 ./internal/orchestrator/executor -run TestScratchGitHubCLI`
first failed on missing CLI-only routing. The verification selector above passed,
also covering `./internal/agentctl/server/config` and `CollectAgentEnv.*GitHub`.
Broker, executor, provider and subprocess boundaries were exercised with local
fixtures rather than real account credentials or live writes.

```json
[
{"id":"authority","attempt":1,"revision":"a34b856bc5+working-tree","digest":"cd02b3fe19fff5efec5fc4c312d4694a1824f3051cdcdaa710b3242968858d7b","observed":"Broker rejected cross-purpose, host and session mismatches. Expiry reissued only while authorized. Actor, attachment and generation changes denied access.","evidence":["~/.cache/kdev-control/runs/c1674ee7/auth.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/auth.txt":"8fe318da2b849cec5b306a374c9a292837422fefc05c666213ae000e54d02abc"},"verdict":"pass"},
{"id":"scratch-account","attempt":1,"revision":"a34b856bc5+working-tree","digest":"cd02b3fe19fff5efec5fc4c312d4694a1824f3051cdcdaa710b3242968858d7b","observed":"Named CLI and PAT resolved the selected actor. Real shim launched the fake executable for login and simulated write; denied wrong host and unavailable access. Worktree resume and profile/inheritance controls passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/auth.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/auth.txt":"8fe318da2b849cec5b306a374c9a292837422fefc05c666213ae000e54d02abc"},"verdict":"pass"}
,
{"id":"authority","attempt":2,"revision":"a34b856bc5+identity-only","digest":"43e63c1942cce54440ae04c2dd2dba2a270a497ef6f684f0024b6cd4e5178805","resolution":"Rechecked the independent identity checkout with executor binding loaded directly from persisted session state.","observed":"Actor and inventory denials, expiry, reissue and generation checks passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/auth-2.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/auth-2.txt":"a8a0f76be63de5f9044b0e6451ac4c7719e82ec896013f4e6a6c780481eed858"},"verdict":"pass"},
{"id":"scratch-account","attempt":2,"revision":"a34b856bc5+identity-only","digest":"43e63c1942cce54440ae04c2dd2dba2a270a497ef6f684f0024b6cd4e5178805","resolution":"Ran the focused Go group again with only identity changes on the base.","observed":"Selected named login and PAT, fake gh subprocess read and write, profile override, executor policy, resume and missing-shim denial all passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/auth-2.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/auth-2.txt":"a8a0f76be63de5f9044b0e6451ac4c7719e82ec896013f4e6a6c780481eed858"},"verdict":"pass"}
]
```
