---
id: "05-opencode-v2-credential-inspection"
specification_version: 1
title: "Fix OpenCode V2 destination credential inspection and failure classification"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-OPENCODE-AUTH-001
acceptance_criteria:
  - AC-EXECUTORS-OPENCODE-AUTH-001.1
  - AC-EXECUTORS-OPENCODE-AUTH-001.3
  - AC-EXECUTORS-OPENCODE-AUTH-001.7
  - AC-EXECUTORS-OPENCODE-AUTH-001.9
  - AC-EXECUTORS-OPENCODE-AUTH-001.10
system_design:
  - ../../specs/executors/system-design/opencode-v2-credentials.md
---

# Task 05: Fix OpenCode V2 destination credential inspection and failure classification

## Summary

Fix destination OpenCode V2 credential inspection in `agentctl` so it runs with the final destination session environment and tolerates non-credential npm stdout noise while remaining fail-closed on real store errors, surface safe stage/reason diagnostics instead of opaque `Cause: unknown`, and register `OPENCODE_API_KEY` in `providerEnvAliases["opencode-acp"]`.

## In scope

- `apps/backend/internal/agentctl/server/process/opencode_credentials.go`:
  - Pass the session's final destination environment (`m.cfg.AgentEnv` + `m.cfg.StripEnv`, matching ACP startup per `AC-EXECUTORS-OPENCODE-AUTH-001.10`, plus `npm_config_loglevel=error` and `npm_config_update_notifier=false`) to `openCodeCredentialStorePath`, `inspectOpenCodeCredentials`, and `ImportOpenCodeCredentials`.
  - Harden stdout parsing for `debug paths db` (select the validated absolute path line when npm prints benign preamble lines) while continuing to reject missing, relative, truncated, or multi-path ambiguous output and non-zero exit status (fail-closed per `AC-EXECUTORS-OPENCODE-AUTH-001.7`).
  - Log safe non-secret diagnostic metadata (operation stage: `store_path` vs `export` vs `import`, exit code, and classified npm error code if any — never stdout/stderr credential bytes).
- `apps/backend/internal/agentctl/server/api/opencode_credentials.go` and `apps/backend/internal/agent/runtime/agentctl/opencode_credentials.go`:
  - Return and preserve an allowlisted safe error code/message (`store_path_unresolved`, `credential_export_failed`, `credential_store_locked`, `agent_not_idle`, `unsupported_runtime`) instead of collapsing every HTTP 500 into `"destination OpenCode credential inspection failed"`.
- `apps/backend/internal/agent/runtime/lifecycle/opencode_credentials.go` and `apps/backend/internal/orchestrator/executor/launch_failure.go`:
  - Wrap credential provisioning failures in a typed `BootstrapFailure` with safe allowlisted reason and actionable guidance (without exposing credentials or raw output) so the UI no longer renders `Cause: unknown / Reason: unclassified`.
- `apps/backend/internal/agent/remoteauth/provider_env.go`:
  - Add `"OPENCODE_API_KEY"` to `providerEnvAliases["opencode-acp"]` and `DefaultProviderEnvKeys()` so users who explicitly supply an OpenCode Console/Go API key via profile env get proper managed-intent recognition.

## Out of scope

- Changing OpenCode V1 `auth.json` file-copy behavior (`AC-EXECUTORS-OPENCODE-AUTH-001.4`).
- Replacing OpenCode V2's standalone export/import merge contract or adding an OAuth broker.

## Acceptance

- Destination `OpenCodeCredentialStatus` and `ImportOpenCodeCredentials` execute with the configured destination `AgentEnv` (including `HOME`/`XDG_*`/`OPENCODE_DB` overrides) while host export remains isolated to controller env (`AC-EXECUTORS-OPENCODE-AUTH-001.10`).
- Benign `npx`/`npm` preamble lines on first-time `@opencode/cli` execution no longer break `debug paths db` path resolution, while genuinely non-zero exits, unreadable stores, or malformed JSON still fail closed (`AC-EXECUTORS-OPENCODE-AUTH-001.7`).
- A credential inspection or import failure produces a typed, safe `BootstrapFailure` naming the failing stage without leaking any secret value or raw CLI output (`AC-EXECUTORS-OPENCODE-AUTH-001.3`, `.9`).

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/agentctl/server/process/opencode_credentials.go","apps/backend/internal/agentctl/server/process/opencode_credentials_test.go","apps/backend/internal/agentctl/server/api/opencode_credentials.go","apps/backend/internal/agentctl/server/api/opencode_credentials_test.go","apps/backend/internal/agent/runtime/agentctl/opencode_credentials.go","apps/backend/internal/agent/runtime/agentctl/opencode_credentials_test.go","apps/backend/internal/agent/runtime/lifecycle/opencode_credentials.go","apps/backend/internal/agent/runtime/lifecycle/opencode_credentials_test.go","apps/backend/internal/orchestrator/executor/launch_failure.go","apps/backend/internal/agent/remoteauth/provider_env.go","apps/backend/internal/agent/remoteauth/admission_auth_mode_test.go","apps/backend/internal/agent/runtime/lifecycle/bootstrap_failure.go","apps/backend/internal/common/opencode/credentials.go","apps/backend/internal/common/opencode/npm_output.go","apps/backend/internal/orchestrator/executor/opencode_credential_launch_failure_test.go","apps/backend/internal/task/models/launch_errors.go","apps/web/components/task/chat/session-bootstrap-cause-detail-fields.ts","apps/web/components/task/chat/session-bootstrap-opencode-recovery.ts","apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts","apps/web/components/task/chat/session-bootstrap-recovery-model.ts","apps/web/src/locales/en/task.json","apps/web/src/locales/fr/task.json","apps/web/src/locales/ja/task.json","apps/web/src/locales/ko/task.json","apps/web/src/locales/pseudo/task.json","apps/web/src/locales/pt-pt/task.json","apps/web/src/locales/zh-cn/task.json","apps/web/src/locales/zh-hk/task.json","apps/web/src/locales/zh-tw/task.json"],"scenarios":[{"id":"agentctl-opencode-env-and-preamble-parsing","ac":["AC-EXECUTORS-OPENCODE-AUTH-001.1","AC-EXECUTORS-OPENCODE-AUTH-001.7","AC-EXECUTORS-OPENCODE-AUTH-001.10"],"owner":"05-opencode-v2-credential-inspection","setup":"agentctl manager configured with destination AgentEnv overrides (HOME/XDG_DATA_HOME/OPENCODE_DB) and fake OpenCode CLI helper emitting optional npm notice lines vs corrupt/non-zero store error","action":"call OpenCodeCredentialStatus and ImportOpenCodeCredentials","expected":"subprocess inherits destination AgentEnv, succeeds cleanly when benign npm notice precedes the absolute db path, and fails closed with safe stage code on corrupt/non-zero output without leaking secret tokens","check":"Go tests in agentctl/server/process and agentctl/server/api","surfaces":[]},{"id":"opencode-credential-bootstrap-failure-classification","ac":["AC-EXECUTORS-OPENCODE-AUTH-001.3","AC-EXECUTORS-OPENCODE-AUTH-001.9"],"owner":"05-opencode-v2-credential-inspection","setup":"OpenCodeCredentialStatus returns HTTP 500 with safe stage code and synthetic secret in raw body","action":"provisionOpenCodeCredentials and buildLastAgentError process the failure","expected":"typed BootstrapFailure preserves allowlisted stage/reason and omits synthetic secret; OPENCODE_API_KEY is recognized in ProviderEnvKeys for opencode-acp","check":"Go tests in agent/runtime/agentctl, agent/runtime/lifecycle, and agent/remoteauth","surfaces":[]}]}
```

## Verification

- `agentctl-opencode-env-and-preamble-parsing`: Go tests verifying destination `AgentEnv` propagation, npm preamble resilience, fail-closed corrupt store rejection, and zero secret disclosure.
- `opencode-credential-bootstrap-failure-classification`: Go tests verifying allowlisted HTTP error propagation, typed `BootstrapFailure` classification, and `OPENCODE_API_KEY` registration.

```bash
(cd apps/backend && go test -trimpath \
  ./internal/agentctl/server/process \
  ./internal/agentctl/server/api \
  ./internal/agent/runtime/agentctl \
  ./internal/agent/runtime/lifecycle \
  ./internal/agent/remoteauth \
  -run 'Test.*OpenCodeCredential|Test.*ProviderEnv|Test.*AdmissionAuthMode')
```

## Files likely touched

- `apps/backend/internal/agentctl/server/process/opencode_credentials.go`
- `apps/backend/internal/agentctl/server/process/opencode_credentials_test.go`
- `apps/backend/internal/agentctl/server/api/opencode_credentials.go`
- `apps/backend/internal/agentctl/server/api/opencode_credentials_test.go`
- `apps/backend/internal/agent/runtime/agentctl/opencode_credentials.go`
- `apps/backend/internal/agent/runtime/agentctl/opencode_credentials_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/opencode_credentials.go`
- `apps/backend/internal/agent/runtime/lifecycle/opencode_credentials_test.go`
- `apps/backend/internal/orchestrator/executor/launch_failure.go`
- `apps/backend/internal/agent/remoteauth/provider_env.go`
- `apps/backend/internal/agent/remoteauth/admission_auth_mode_test.go`

## Dependencies

None.

## Risks

- Never treat an arbitrary stdout line as a valid DB path if the CLI exited non-zero or returned multiple conflicting paths; only tolerate known benign npm notice/empty lines when exit status is `0` and exactly one valid absolute path line is returned.
- Never copy destination `AgentEnv` into the host-side `openCodeCredentialSource.export` process (`AC-EXECUTORS-OPENCODE-AUTH-001.10`).

## Parallelism

`sequential`

## Inputs

- `docs/specs/executors/requirements/opencode-v2-credentials.md` (`AC-EXECUTORS-OPENCODE-AUTH-001.1`, `.3`, `.7`, `.9`, `.10`)
- `docs/specs/executors/system-design/opencode-v2-credentials.md`
- `apps/backend/internal/agentctl/server/process/opencode_credentials.go`
- `apps/backend/internal/agent/runtime/agentctl/opencode_credentials.go`
- `apps/backend/internal/agent/runtime/lifecycle/opencode_credentials.go`
- `apps/backend/internal/agent/remoteauth/provider_env.go`

## Results

Implemented.

- Destination OpenCode credential read/import commands now use the filtered destination `AgentEnv` and suppress npm preambles (`--loglevel=error`, `npm_config_update_notifier=false`) while preserving fail-closed rejection of malformed, truncated, multi-path, or non-zero output. Safe stage/exit/npm-code diagnostics are logged without credential bytes. The host source export also suppresses npm notices and strips benign preamble lines before JSON validation.
- Added shared allowlisted `internal/common/opencode.CredentialError` codes (`store_path_unresolved`, `credential_export_failed`, `import_failed`, `credential_store_locked`, `agent_not_idle`, `unsupported_runtime`) propagated through agentctl API and client into typed `BootstrapFailure` classes (`opencode_credential_inspection_failed`, `opencode_credential_store_unresolved`). `prepareSessionArgs` failures preserve the operation stage code instead of being reported as unsupported runtime, and capability failures distinguish a confirmed missing helper capability from a failed capability probe.
- Registered `OPENCODE_API_KEY` in `providerEnvAliases["opencode-acp"]` and mapped backend stage-specific safe OpenCode inspection details to localized copy across all 9 shipped locales while preserving the failure stage and keeping raw details hidden.
- Added/updated Go tests across `process`, `api`, `agentctl`, `remoteauth`, `lifecycle`, and `orchestrator/executor`, plus `session-bootstrap-opencode-recovery.ts` Vitest coverage.

Verification:

- Targeted Go suites passed across `internal/agentctl/server/process`, `internal/agentctl/server/api`, `internal/agent/runtime/agentctl`, `internal/agent/remoteauth`, `internal/agent/runtime/lifecycle`, `internal/agent/handlers`, `internal/task/handlers`, `internal/backendapp`, and `internal/orchestrator/executor`, including `(cd apps/backend && go test -trimpath ./internal/agent/runtime/lifecycle ./internal/agent/handlers ./internal/task/handlers ./internal/backendapp -run 'TestOpenCodeCredential|TestReadOnly|TestWorkspaceFile|Test.*GitStatus|TestWorkspaceUpload|TestWsCumulativeDiff|TestWsGitCommits' -count=1)` -> passed (OpenCode credential cases).
- `(cd apps && pnpm --filter @kandev/web exec vitest run components/task/chat/session-bootstrap-recovery-model.test.ts)` and touched-file lint/typecheck -> passed.

```json
[
  {
    "id": "agentctl-opencode-env-and-preamble-parsing",
    "attempt": 1,
    "revision": "de3bedc9cb0afdfd35c791652fd76989b558c877",
    "digest": "cba9d3c8195cac2aef451ddd8ff77ee0719524fbb0f8710c4e2fdd7672b4ec5f",
    "observed": "Agentctl process and API tests verify the filtered destination environment, npm preamble suppression, fail-closed malformed or multi-path output rejection, and allowlisted diagnostics without credential bytes.",
    "evidence": [
      "apps/backend/internal/agentctl/server/process/opencode_credentials_test.go",
      "apps/backend/internal/agentctl/server/api/opencode_credentials_test.go"
    ],
    "verdict": "pass",
    "sha256": {
      "apps/backend/internal/agentctl/server/process/opencode_credentials_test.go": "bf5e1807b3393d0d1571063df44b19305801712bc7e9811a2f0bfb7e6e0a121e",
      "apps/backend/internal/agentctl/server/api/opencode_credentials_test.go": "1c0810e5aabf6e4447b08d59b38ba3dc3bf795245c3f55ed7794800608475475"
    }
  },
  {
    "id": "opencode-credential-bootstrap-failure-classification",
    "attempt": 1,
    "revision": "de3bedc9cb0afdfd35c791652fd76989b558c877",
    "digest": "cba9d3c8195cac2aef451ddd8ff77ee0719524fbb0f8710c4e2fdd7672b4ec5f",
    "observed": "Lifecycle, agentctl client, remoteauth, executor, and frontend recovery-model tests cover typed OpenCode failure classes, missing-capability versus probe-failure detail, alias registration, and localized stage detail for all shipped locales.",
    "evidence": [
      "apps/backend/internal/agent/runtime/agentctl/opencode_credentials_test.go",
      "apps/backend/internal/agent/runtime/lifecycle/opencode_credentials_test.go",
      "apps/backend/internal/orchestrator/executor/opencode_credential_launch_failure_test.go",
      "apps/backend/internal/agent/remoteauth/admission_auth_mode_test.go",
      "apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts"
    ],
    "verdict": "pass",
    "sha256": {
      "apps/backend/internal/agent/runtime/agentctl/opencode_credentials_test.go": "c1afdea5afbabdf9e239261ace8722d0e750e67ec89524384e18d78f188be3c3",
      "apps/backend/internal/agent/runtime/lifecycle/opencode_credentials_test.go": "96cc6bc424addd8a102614d391b46ae4b0b3c5d6b6c909c819aebb18fd48c361",
      "apps/backend/internal/orchestrator/executor/opencode_credential_launch_failure_test.go": "b1f4fa19ced8335cbd6bb98192aaf21ebd1df30e424dc3cbaa4b31a5fdc99ff4",
      "apps/backend/internal/agent/remoteauth/admission_auth_mode_test.go": "d697413ce13f32105a9c6d59cc02365db867e8e823eba4d06a182d48236573ca",
      "apps/web/components/task/chat/session-bootstrap-recovery-model.test.ts": "72ad318da22da659aedc714094c16c3f4a5ada7e6a607ca7e2cc51f36e145628"
    }
  }
]
```
