---
id: "01-declare-pi-session-target"
title: "Declare Pi's container session target"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-PI-REMOTE-AUTH-001
  - REQ-AGENTS-PI-REMOTE-AUTH-002
  - REQ-EXECUTORS-REMOTE-DOCKER-002
acceptance_criteria:
  - AC-AGENTS-PI-REMOTE-AUTH-001.1
  - AC-AGENTS-PI-REMOTE-AUTH-002.1
  - AC-AGENTS-PI-REMOTE-AUTH-002.3
  - AC-EXECUTORS-REMOTE-DOCKER-002.4
  - AC-EXECUTORS-REMOTE-DOCKER-002.5
system_design:
  - ../../specs/agents/system-design/pi-remote-auth.md
  - ../../specs/executors/system-design/remote-docker-container-inputs.md
---

# Task 01. Declare Pi's container session target

## Summary

Set Pi's `SessionDirTarget` to `/root/.pi` so the Local Docker session bind
mount carries the seeded `auth.json` and selected `pi.config` files. Update the
Remote Docker tests that pinned Pi as the empty-target case.

## Scope

1. Add `container_pi_session_mount_test.go` in
   `apps/backend/internal/agent/runtime/lifecycle/` with
   `TestLocalDockerPiSessionMountCarriesSeededFiles`:
   - Use `seedTestHostHome` and write `.pi/agent/auth.json`,
     `settings.json`, and `models.json`.
   - Seed with `seedAgentSessionDir(ctx, agents.NewPiACP(),
     InstanceSessionRoot(kandevHome, id), log, []string{"pi.config"}, false, nil)`.
   - Call `localContainerHostFiles{commandBuilder: NewCommandBuilder(),
     kandevHomeDir: kandevHome}.SessionDir(agents.NewPiACP(), id)`.
   - Assert target `/root/.pi`, and assert that the source contains
     `agent/auth.json`, `agent/settings.json`, and `agent/models.json` with
     the input bytes.
2. Run the test and confirm that it fails on the empty target.
3. In `apps/backend/internal/agent/agents/pi_acp.go`, add
   `SessionDirTarget: "/root/.pi"` next to `SessionDirTemplate`. Pin both
   values in `pi_acp_test.go`.
4. In `remote_docker_inputs_test.go`:
   - Rename `TestRemoteInputsDeliverPiConfigWithoutSessionTarget` to
     `TestRemoteInputsDeliverPiConfig`. In managed mode, expect the
     `root/.pi/` directory, `root/.pi/agent/auth.json` with the merged
     content, and both bundle files. In executor mode, expect only the helper
     and the two bundle files.
   - Add `TestRemoteInputsDeliverBundlesWithoutSessionTarget`. It uses a
     test-only wrapper around `agents.NewPiACP()` whose `Runtime()` clears
     `SessionDirTarget`, and keeps the old assertions: a bundle under
     `/root`, no session directory, and no `auth.json`.
5. Update the Pi sentence in the Remote Docker section of
   `docs/public/executors.md`. Pi now declares a target, so remove the
   "such as Pi" example. Add Local Docker delivery to the Pi remote
   credentials description if that page has one.

## Acceptance

- Local Docker managed mode mounts `<instance>/.pi` at `/root/.pi`. That
  directory contains the seeded `agent/auth.json` and the selected bundle
  files with mode `0600`.
- Remote Docker managed mode delivers Pi's session dir, `auth.json`, and the
  bundle. Executor mode on both Docker executors delivers only the bundle
  under `/root/.pi/agent/`.
- The empty-target bundle path keeps its test coverage.

## Verification

Red step, from the repository root:

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestLocalDockerPiSessionMountCarriesSeededFiles$' ./internal/agent/runtime/lifecycle)
```

After the fix, from the repository root:

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestLocalDockerPiSessionMount|TestRemoteInputs|TestExecutorModeRemoteInputsDeliverBundlesWithoutAuth|TestSeedAgentSessionDir|TestCreateSeedAndStart|TestUploadPortableConfigBundles)' ./internal/agent/runtime/lifecycle)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run 'Pi' ./internal/agent/agents)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle)
bash scripts/lint-go-changed apps/backend/internal/agent/agents/pi_acp.go apps/backend/internal/agent/agents/pi_acp_test.go apps/backend/internal/agent/runtime/lifecycle/container_pi_session_mount_test.go apps/backend/internal/agent/runtime/lifecycle/remote_docker_inputs_test.go
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
node scripts/validate-public-docs.mjs
git diff --check
```

Optional manual check: on a Local Docker profile with a root-run Pi image,
select both Pi options. Start a fresh task, confirm that `session/new`
succeeds with the custom provider, and confirm that the three files exist
under `/root/.pi/agent/`.

## Files likely touched

- `apps/backend/internal/agent/agents/pi_acp.go`
- `apps/backend/internal/agent/agents/pi_acp_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/container_pi_session_mount_test.go` (new)
- `apps/backend/internal/agent/runtime/lifecycle/remote_docker_inputs_test.go`
- `docs/public/executors.md`

## Dependencies

None.

## Risks

The target assumes the default root-run image. Remote Docker managed mode now
copies Pi's `auth.json`, as `AC-AGENTS-PI-REMOTE-AUTH-001.1` requires.

## Parallelism

`sequential`

## Inputs

- [Plan](plan.md)
- [Pi remote credentials design](../../specs/agents/system-design/pi-remote-auth.md#container-session-directory)

## Results

- RED: `TestLocalDockerPiSessionMountCarriesSeededFiles` failed before the fix;
  `SessionDir` returned an empty target, so the seeded files could never reach
  the container.
- GREEN: `PiACP.Runtime()` declares `SessionDirTarget` `/root/.pi` with
  `SessionDirTemplate` `{home}/.pi`, pinned by
  `TestPiACPSessionDirTargetMountsConfiguration`. The new Local Docker test
  passes and reads `agent/auth.json`, `agent/settings.json`, and
  `agent/models.json` from the seeded session source with the input bytes and
  mode `0600`.
- `TestRemoteInputsDeliverPiConfig` now asserts managed mode creates
  `root/.pi/`, seeds `root/.pi/agent/auth.json`, and copies both bundle files;
  executor mode delivers only the helper and the bundle.
  `TestRemoteInputsDeliverBundlesWithoutSessionTarget` keeps the empty-target
  path covered with a test-only Pi wrapper.
- The targeted lifecycle cases, the full `internal/agent/runtime/lifecycle`
  package, the `internal/agent/agents` Pi cases, `go build ./...`, `gofmt`, and
  `scripts/lint-go-changed` passed.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py
  --all`, `node scripts/validate-public-docs.mjs`, and `git diff --check`
  passed.
- The optional manual Local Docker check with a root-run Pi image was not run.
- Review fixup: managed credential seeding now honors an explicit authorized
  file-copy selection on both Docker executors. Disabling **Copy auth files**,
  including an environment-secret-only selection, leaves host credential files
  out while the selected bundle still arrives; legacy implicit-managed
  profiles keep automatic seeding.
  `TestManagedAuthFileMethodsHonorsExplicitSelection`,
  `TestDockerSessionSeedHonorsExplicitManagedSelection`, and
  `TestRemoteInputsHonorExplicitManagedFileSelection` cover file-copy disabled,
  environment-secret-only, another-agent selection, and legacy implicit
  seeding. The full lifecycle package, build, Go lint, and document validators
  passed again.
