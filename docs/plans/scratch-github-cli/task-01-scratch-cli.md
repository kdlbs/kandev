---
id: "01-scratch-cli"
specification_version: 1
title: "Route managed scratch GitHub commands"
status: in_progress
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
4. Persist the resolved executor under the launch-state guard before issuing a
   scratch lease; keep stale and terminal assignments denied.

## Scenarios

```json
{"version":1,"inputs":[
"apps/backend/internal/orchestrator/executor/executor.go","apps/backend/internal/orchestrator/executor/executor_credentials.go","apps/backend/internal/orchestrator/executor/executor_credentials_test.go","apps/backend/internal/orchestrator/executor/executor_credentials_scratch_test.go","apps/backend/internal/orchestrator/executor/executor_execute.go","apps/backend/internal/orchestrator/executor/executor_resume.go",
"apps/backend/internal/backendapp/git_credentials.go","apps/backend/internal/backendapp/git_credentials_scope_test.go","apps/backend/internal/backendapp/orchestrator.go","apps/backend/internal/gitcredentials/broker.go","apps/backend/internal/gitcredentials/reissue.go","apps/backend/internal/gitcredentials/broker_test.go",
"apps/backend/internal/github/credential_broker.go","apps/backend/internal/github/credential_broker_test.go","apps/backend/internal/github/auth_principal.go","apps/backend/internal/github/auth_resolver.go","apps/backend/internal/github/controller_auth.go","apps/backend/internal/github/service_connections.go","apps/backend/internal/github/service_connection_generation_test.go","apps/backend/internal/github/store.go","apps/backend/internal/github/store_connections.go","apps/backend/internal/github/store_connections_test.go","apps/backend/internal/github/workspace_settings_service.go","apps/backend/internal/githubauth/environment.go","apps/backend/internal/githubauth/broker_request.go","apps/backend/internal/persistence/requiredstores/catalog.go","docs/specs/integrations/requirements/github-authentication.md","docs/specs/integrations/system-design/github-authentication-01.md",
"apps/backend/internal/agent/runtime/lifecycle/managed_git_environment.go","apps/backend/internal/agent/runtime/lifecycle/remote_github_env.go","apps/backend/internal/agentctl/server/config/config.go","apps/backend/internal/agentctl/server/config/config_test.go","apps/backend/internal/agentctl/server/process/manager.go","apps/backend/cmd/agentctl/github_credential.go","apps/backend/cmd/agentctl/github_cli_shim.go","apps/backend/cmd/agentctl/github_cli_targets.go","apps/backend/cmd/agentctl/github_cli_shim_test.go","docs/public/integrations.md","docs/decisions/2026-12-23-scratch-github-cli.md"],"scenarios":[
{"id":"authority","owner":"01-scratch-cli","risk":"high","cadence":"early","ac":["AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.25","AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.26"],"setup":"Issue a simulated scratch CLI lease with empty inventory","action":"Vary session, host, actor, purpose, expiry, generation and attachment before redemption and reissue; disconnect and reconnect the workspace account","expected":"Only the authorized current CLI scope succeeds; Git and plugin scopes stay strict and old generations/capabilities remain retired","check":"TestScratchGitHubCLI broker rejection matrix, TestWorkspaceCredentialGenerationSurvivesDisconnect, and TestScratchReissueCapabilityCannotCrossConnectionLifetime","surfaces":[]},
{"id":"scratch-account","owner":"01-scratch-cli","ac":["AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.24","AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.25","AC-INTEGRATIONS-GITHUB-AUTHENTICATION-001.26"],"setup":"Isolated Worktree launch, fake work login, workspace personal CLI then PAT","action":"Invoke gh api user --jq .login and a simulated write through task PATH; switch host, resume, then try App, missing credentials, explicit profile, executor mode and attached repository; rotate PAT during resolution","expected":"Managed calls stay personal, unavailable access fails safely, controls retain prior routing and parent login is unchanged; resolution never pairs replacement PAT bytes with stale metadata","check":"TestScratchGitHubCLI process exit, identity and fake destination assertions plus TestWorkspacePATResolutionWaitsForConnectionReplacement","surfaces":[]}
]}
```

## Verification

Record the red missing-shim case, denial assertions and child outcomes without
secret values. Include a stale lease after attachment and failed host lookup:
the fake host must never receive the command. Use local fixtures only.

```bash
(cd apps/backend && go test -count=1 -trimpath -tags fts5 ./internal/gitcredentials ./internal/backendapp ./internal/github ./internal/orchestrator/executor ./cmd/agentctl ./internal/agentctl/server/config -run 'Test(ScratchGitHubCLI|ConfigureGitHubCredentialBroker|ApplyGitCredentialSnapshot|GitHubCLIShim|CollectAgentEnv|WorkspaceCredentialGenerationSurvivesDisconnect|ScratchReissueCapabilityCannotCrossConnectionLifetime|WorkspacePATResolutionWaitsForConnectionReplacement|WorkspaceConnectionGenerationPersistsAfterDisconnectAndSchemaReplay)')
(cd apps/backend && go test -race -count=1 -trimpath -tags fts5 ./internal/github -run 'Test(WorkspaceCredentialGenerationSurvivesDisconnect|ScratchReissueCapabilityCannotCrossConnectionLifetime|WorkspacePATResolutionWaitsForConnectionReplacement|WorkspaceConnectionGenerationPersistsAfterDisconnectAndSchemaReplay)')
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal && go test -race -count=1 -trimpath ./internal/persistence/storeconformance)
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
including `./internal/agentctl/server/config` and the `CollectAgentEnv` tests.
Broker, executor, provider and subprocess boundaries were exercised with local
fixtures rather than real account credentials or live writes.

```json
[
{"id":"authority","attempt":1,"revision":"a34b856bc5+working-tree","digest":"cd02b3fe19fff5efec5fc4c312d4694a1824f3051cdcdaa710b3242968858d7b","observed":"Broker rejected cross-purpose, host and session mismatches. Expiry reissued only while authorized. Actor, attachment and generation changes denied access.","evidence":["~/.cache/kdev-control/runs/c1674ee7/auth.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/auth.txt":"8fe318da2b849cec5b306a374c9a292837422fefc05c666213ae000e54d02abc"},"verdict":"pass"},
{"id":"scratch-account","attempt":1,"revision":"a34b856bc5+working-tree","digest":"cd02b3fe19fff5efec5fc4c312d4694a1824f3051cdcdaa710b3242968858d7b","observed":"Named CLI and PAT resolved the selected actor. Real shim launched the fake executable for login and simulated write; denied wrong host and unavailable access. Worktree resume and profile/inheritance controls passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/auth.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/auth.txt":"8fe318da2b849cec5b306a374c9a292837422fefc05c666213ae000e54d02abc"},"verdict":"pass"}
,
{"id":"authority","attempt":2,"revision":"a34b856bc5+identity-only","digest":"43e63c1942cce54440ae04c2dd2dba2a270a497ef6f684f0024b6cd4e5178805","resolution":"Rechecked the independent identity checkout with executor binding loaded directly from persisted session state.","observed":"Actor and inventory denials, expiry, reissue and generation checks passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/auth-2.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/auth-2.txt":"a8a0f76be63de5f9044b0e6451ac4c7719e82ec896013f4e6a6c780481eed858"},"verdict":"pass"},
{"id":"scratch-account","attempt":2,"revision":"a34b856bc5+identity-only","digest":"43e63c1942cce54440ae04c2dd2dba2a270a497ef6f684f0024b6cd4e5178805","resolution":"Ran the focused Go group again with only identity changes on the base.","observed":"Selected named login and PAT, fake gh subprocess read and write, profile override, executor policy, resume and missing-shim denial all passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/auth-2.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/auth-2.txt":"a8a0f76be63de5f9044b0e6451ac4c7719e82ec896013f4e6a6c780481eed858"},"verdict":"pass"},
{"id":"authority","attempt":3,"revision":"9912c69c+review-fixup-working-tree","digest":"f83cc214a645e7a69cdfde7e97bef145e049e4b632cbb92679026cd91f9bca8f","resolution":"Rechecked broker authority after binding lease issuance to the guarded, persisted executor assignment.","observed":"The scratch lease now uses the server-resolved executor, while task/session, actor, purpose, host, attachment, generation, expiry and reissue checks remain strict.","evidence":["~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/identity.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/identity.txt":"8f55727af0df549ec4a80883a55c4d51efbc81cb24e35f0e6c1892e8fcb0075a"},"verdict":"pass"},
{"id":"scratch-account","attempt":3,"revision":"9912c69c+review-fixup-working-tree","digest":"f83cc214a645e7a69cdfde7e97bef145e049e4b632cbb92679026cd91f9bca8f","resolution":"Rechecked launch and resume with the effective executor assignment propagated before scratch lease issuance.","observed":"Launch and resume bound their scratch lease to selected-executor; existing CLI identity, fake read/write, profile, App denial and executor-inheritance checks passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/identity.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/identity.txt":"8f55727af0df549ec4a80883a55c4d51efbc81cb24e35f0e6c1892e8fcb0075a"},"verdict":"pass"},
{"id":"authority","attempt":4,"revision":"9912c69c+review-fixup-working-tree","digest":"d9ce27606f4800e9718d36747d2f0c80a3c577f48679d5b22481e0270ce3d3e5","resolution":"Rechecked broker scope and identity normalization after replacing repeated GitHub provider literals with the package constant.","observed":"The full credential package passed with race detection; the PR identity selector passed across backendapp, GitHub, executor and CLI-shim packages.","evidence":["~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/identity-final.txt","~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/gitcredentials-race-final.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/identity-final.txt":"c9ba882d50255bcbf9565487a86e8cb6dbecc2c8ee0a4f6cf70465419a9492ac","~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/gitcredentials-race-final.txt":"42ed847397cf66d88eb7c3e54b2956c920ad7b8301579a1ed2efdcfa273a2523"},"verdict":"pass"},
{"id":"scratch-account","attempt":4,"revision":"9912c69c+review-fixup-working-tree","digest":"d9ce27606f4800e9718d36747d2f0c80a3c577f48679d5b22481e0270ce3d3e5","resolution":"Rechecked launch and resume on the guarded executor assignment after normalizing the GitHub provider ID.","observed":"The selected executor lease and fake CLI account behavior passed across the launch and resume selector; missing access and profile controls remained covered.","evidence":["~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/identity-final.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup/identity-final.txt":"c9ba882d50255bcbf9565487a86e8cb6dbecc2c8ee0a4f6cf70465419a9492ac"},"verdict":"pass"}
,
{"id":"authority","attempt":5,"revision":"9912c69c+review-fixup-final-working-tree","digest":"31450a4e7f9badcc1c0ed662bf35380737b549971e80fdb2996f3e3b0b395e40","resolution":"Retain a monotonic generation high-water mark across disconnects and synchronize PAT replacement with resolver reads.","observed":"Disconnect/reconnect generation, stale reissue, and PAT-resolution race tests passed; SQL guard and required-store conformance passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup-final/scratch-backend-validation.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup-final/scratch-backend-validation.txt":"d3e3a40505024282a5d1015c75f1b51c206197613afcd6088e53fca05ee42f72"},"verdict":"pass"},
{"id":"scratch-account","attempt":5,"revision":"9912c69c+review-fixup-final-working-tree","digest":"31450a4e7f9badcc1c0ed662bf35380737b549971e80fdb2996f3e3b0b395e40","resolution":"Persist the selected executor under the launch-state guard before issuing the scratch lease for launch and resume.","observed":"The selected executor assignment and lease scope passed launch/resume regressions; named-account and PAT routing, denied fallback, profile controls, and configuration environment collection passed.","evidence":["~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup-final/scratch-backend-validation.txt"],"sha256":{"~/.cache/kdev-control/runs/c1674ee7/pr-6140-fixup-final/scratch-backend-validation.txt":"d3e3a40505024282a5d1015c75f1b51c206197613afcd6088e53fca05ee42f72"},"verdict":"pass"}
]
```

### PR review fixup

The launch and resume regressions first failed because the lease used
`previous-executor` instead of the server-resolved `selected-executor`.
Guarded persistence now records the effective assignment before issuance, so
the existing strict broker check remains intact.

```bash
(cd apps/backend && go test -count=1 -trimpath -tags fts5 ./internal/orchestrator/executor -run '^(TestScratchGitHubCLILaunchUsesResolvedExecutorAssignment|TestScratchGitHubCLIResumeUsesResolvedExecutorAssignment|TestScratchGitHubCLI)$')
```

Result: passed. Launch and resume both issued the selected executor scope and
persisted that assignment; existing scratch CLI identity, denied fallback,
profile override, App, and executor-inheritance cases passed.

The full PR-diff lint also identified repeated GitHub provider literals in the
broker and identity resolver. A package-level provider constant now covers the
scratch scope and identity checks.

```bash
(cd apps/backend && go test -count=1 -trimpath -tags fts5 ./internal/gitcredentials)
```

Result: passed.

The disconnect/reconnect race is closed with a persistent generation
high-water mark and a shared lock around PAT replacement and resolution. The
scratch scope is issued for the executor assignment already persisted under
the launch guard. Verification including configuration environment collection:

```bash
(cd apps/backend && go test -count=1 -trimpath -tags fts5 ./internal/gitcredentials ./internal/backendapp ./internal/github ./internal/orchestrator/executor ./cmd/agentctl ./internal/agentctl/server/config -run 'Test(ScratchGitHubCLI|ConfigureGitHubCredentialBroker|ApplyGitCredentialSnapshot|GitHubCLIShim|CollectAgentEnv|WorkspaceCredentialGenerationSurvivesDisconnect|ScratchReissueCapabilityCannotCrossConnectionLifetime|WorkspacePATResolutionWaitsForConnectionReplacement|WorkspaceConnectionGenerationPersistsAfterDisconnectAndSchemaReplay)')
(cd apps/backend && go test -race -count=1 -trimpath -tags fts5 ./internal/github -run 'Test(WorkspaceCredentialGenerationSurvivesDisconnect|ScratchReissueCapabilityCannotCrossConnectionLifetime|WorkspacePATResolutionWaitsForConnectionReplacement|WorkspaceConnectionGenerationPersistsAfterDisconnectAndSchemaReplay)')
(cd apps/backend && go run -trimpath ./cmd/sqlguard ./internal && go test -race -count=1 -trimpath ./internal/persistence/storeconformance)
```

Result: all three commands passed, including the config package, `CollectAgentEnv`
tests, workspace generation/PAT rotation races, SQL guard, and store conformance.
`KANDEV_TEST_POSTGRES_DSN` was not configured, so PostgreSQL-specific coverage
was unavailable.
