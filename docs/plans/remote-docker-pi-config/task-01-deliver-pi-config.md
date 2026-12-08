---
id: "01-deliver-pi-config"
title: "Deliver selected bundles with an empty session target"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-REMOTE-DOCKER-002
  - REQ-AGENTS-PI-REMOTE-AUTH-002
acceptance_criteria:
  - AC-EXECUTORS-REMOTE-DOCKER-002.4
  - AC-EXECUTORS-REMOTE-DOCKER-002.5
  - AC-EXECUTORS-REMOTE-DOCKER-002.6
  - AC-EXECUTORS-REMOTE-DOCKER-002.7
  - AC-AGENTS-PI-REMOTE-AUTH-002.1
  - AC-AGENTS-PI-REMOTE-AUTH-002.3
system_design:
  - ../../specs/executors/system-design/remote-docker-container-inputs.md
  - ../../specs/agents/system-design/pi-remote-auth.md
---

# Task 01. Deliver selected bundles with an empty session target

## Summary

Deliver selected portable configuration when a Remote Docker agent has an
empty session-directory target. Pi is the regression case. Its two files
belong under the default home in the existing pre-start archive.

## Scope

1. Add `TestRemoteInputsDeliverPiConfigWithoutSessionTarget` to
   `remote_docker_inputs_test.go`. Use `agents.NewPiACP()`, a temporary home,
   and `newRemoteInputsForTest`.
2. Write synthetic `settings.json`, `models.json`, and `auth.json` in
   `.pi/agent`. Call `DeliverLaunchInputs` with `MetadataKeyAgentConfigBundles`
   set to `["pi.config"]` in each authentication mode. Inspect the entries
   through `recordingArchiveWriter`.
3. In `addAgentSession`, resolve the home from a declared target or use
   `defaultAgentHomePath` for an empty target. Reuse the bundle-only path
   for an empty target and for `authmode.Executor`. Keep `EnsureDir` and
   `seedAgentSessionArchive` under their existing target and authentication
   conditions.
4. Update the Remote Docker section of `docs/public/executors.md`. Describe
   the container home as the destination for selected portable configuration.

## Acceptance

- In each authentication mode, the archive delivered at `/` contains
  `agentctl` and exactly the two Pi bundle files for this fixture.
  Both files retain their input bytes and mode `0600`. With an empty bundle
  selection, the fixture receives only the helper.
- Declared targets use their existing paths and authentication rules.
  Missing optional files use the existing preparation warning.
- Fresh creation and reset use launch input delivery before startup.
  A restart of preserved compute uses helper delivery and keeps its files.

## Verification

Add the Pi regression first. Run this command from the repository root.
The selected cases must fail on the missing archive entries before the fix.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestRemoteInputsDeliverPiConfigWithoutSessionTarget$' ./internal/agent/runtime/lifecycle)
```

After the fix, run these checks from the repository root.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestRemoteInputs|TestRemoteContainerMountsNothing|TestExecutorModeRemoteInputsDeliverBundlesWithoutAuth|TestRemoteReconnectDelegateRedeliversTheHelper|TestCreateSeedAndStart|TestUploadPortableConfigBundles|TestReportPortableConfigWarnings)' ./internal/agent/runtime/lifecycle)
bash scripts/lint-go-changed apps/backend/internal/agent/runtime/lifecycle/remote_docker_inputs.go apps/backend/internal/agent/runtime/lifecycle/remote_docker_inputs_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
git diff --check
```

In a fresh worktree, install the locked web dependencies before the
existing Remote Docker smoke test. The test uses the disposable SSH fixture
and the local Docker daemon.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && KANDEV_E2E_CONTAINERS=1 pnpm e2e:run --host --project containers tests/remote-docker/remote-docker-task.spec.ts --grep 'launches a container on the remote daemon and reattaches on resume')
```

For the reported ACP scenario, use a disposable Remote Docker profile and a
root-run Pi image. Define a test provider in the service user's
`models.json` and supply its key through the launch environment.
Select **Copy Pi settings and models** and start Pi with that model.
Verify that `session/new` succeeds. Edit the model configuration in the
container, then stop and resume the task. Verify that the edit persists.
Reset the environment and verify that Pi receives the current host files.

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/container.go`
- `apps/backend/internal/agent/runtime/lifecycle/docker_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/portable_config_uploader.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_docker_inputs.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_docker_inputs_test.go`
- `docs/public/executors.md`

## Dependencies

None.

## Risks

The archive uses the default root-run Docker image layout. Pi's separate
authentication-file copy and custom home paths have their own contracts.

## Parallelism

`sequential`

## Inputs

- [Remote Docker container inputs design](../../specs/executors/system-design/remote-docker-container-inputs.md#session-directory-and-credentials)
- [Pi bundle declarations](../../specs/agents/system-design/pi-remote-auth.md#declarations)
- [Investigation and test mapping](plan.md#root-cause-and-evidence)

## Results

- RED: `TestRemoteInputsDeliverPiConfigWithoutSessionTarget` failed before the
  fix in both authentication modes; the archive carried only
  `usr/local/bin/agentctl`.
- GREEN: the same case passes. The helper and both `pi.config` files are
  delivered under `root/.pi/agent/` with mode `0600`, and no session directory
  or `auth.json` entry appears. An empty selection delivers only the helper.
- The targeted Remote Docker cases, the full `internal/agent/runtime/lifecycle`
  package, `go build ./...`, `gofmt`, and `scripts/lint-go-changed` passed.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py
  --all`, `node scripts/validate-public-docs.mjs`, and `git diff --check`
  passed.
- Smoke: the `containers` Playwright case `launches a container on the remote
  daemon and reattaches on resume` passed on the disposable SSH fixture and
  the local Docker daemon (19.9s, 1.1m total including build).
- Review fix P1: Remote Docker portable configuration selection now comes from
  the authorized `ExecutorProfileConfig`/`ExecutorProfileResolved` carried on
  the launch request. An unresolved profile or an empty saved selection
  disables the copy, so task metadata cannot select service-owned
  `models.json`. `TestRemoteInputsRequireAuthorizedProfileBundles` covers both
  opt-out cases and a saved selection through `buildDockerContainerConfig`.
- Review fix P2: `UploadPortableConfigBundles` skips bundle IDs the launched
  agent does not declare, so a shared profile's Codex selection no longer
  produces an `unknown_bundle` warning on a Pi launch.
  `TestRemoteInputsScopeBundlesToTheLaunchedAgent` covers another agent's
  bundle alone, both selections, and a missing Pi file warning.
- PR review follow-up: the saved-selection case now passes `tc.metadata`, so
  the test proves the authorized profile alone controls delivery. The Remote
  Docker requirement scopes readability to the root-run image account, and the
  Pi bundle lifecycle separates Remote Docker's helper-only reconnect from the
  executors that refresh credentials and environment.
