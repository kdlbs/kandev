---
created: 2026-12-08
status: complete
requirements:
  - REQ-EXECUTORS-REMOTE-DOCKER-002
  - REQ-AGENTS-PI-REMOTE-AUTH-002
system_design:
  - ../../specs/executors/system-design/remote-docker-container-inputs.md
  - ../../specs/agents/system-design/pi-remote-auth.md
legacy_specs: []
---

# Deliver Pi configuration to Remote Docker

## Overview

With **Copy Pi settings and models** selected, a fresh Remote Docker task
needs both files in the Pi agent directory before ACP session creation.
The reported Pi session fails during `session/new`, after the container and
`agentctl` start. [GitHub issue #5780](https://github.com/kdlbs/kandev/issues/5780)

## Root cause and evidence

`PiACP.Runtime()` sets `SessionDirTemplate` to `{home}/.pi` and leaves
`SessionDirTarget` empty. `remoteContainerInputs.addAgentSession` returns
on the empty target before reading `agent_config_bundles`.
The return skips the declared `pi.config` files.

A temporary Go test on `6d1c5df764ee` wrote both files to a fake Kandev host
home.
It selected `pi.config` through launch metadata and called `DeliverLaunchInputs`
with a recording Docker archive writer. The archive contained `agentctl` and
omitted both Pi files in managed and executor authentication modes.
The Codex archive, executor authentication, and warm-resume controls passed.

A second temporary test called the existing portable configuration uploader
with `defaultAgentHomePath`. Docker Engine 26.1.5 extracted both files at
`/root/.pi/agent/` in a created Alpine container with UID/GID `0` and mode
`0600`. The test read the files back before startup and removed the container.

## Scope and design

Remote Docker owns when and where the launch archive delivers files.
The Pi capability owns the paths in the bundle. This repair covers fresh
provisioning, including **Reset Environment**, for the default root-run image
and Pi directory. [Container inputs requirements](../../specs/executors/requirements/remote-docker-container-inputs.md)
[Pi configuration requirements](../../specs/agents/requirements/pi-remote-auth.md)

In `remote_docker_inputs.go`, use `defaultAgentHomePath` when the target is
empty. Use `containerHomeForSession` when the agent declares a target.
Route the empty target through the existing bundle upload and warning path.
Keep dedicated directory creation and credential seeding gated on a declared
target and the applicable authentication policy.

The fresh launch hook passes one archive to the daemon between container
creation and startup. When a preserved container restarts, the helper-only
hook leaves its Pi settings and models in place.

| Remote Docker launch | Archive contents |
|---|---|
| Pi, `pi.config` selected, either authentication mode | Helpers and both declared files under `/root/.pi/agent/` |
| Pi, selection empty | Helpers |
| Declared session-directory target | Files at the home resolved from that target, with credential delivery governed by authentication mode |
| Restart of a preserved container | Helpers |

## Verification

| Acceptance criteria | Evidence |
|---|---|
| `AC-EXECUTORS-REMOTE-DOCKER-002.4`, `AC-EXECUTORS-REMOTE-DOCKER-002.5`, `AC-AGENTS-PI-REMOTE-AUTH-002.1` | `TestRemoteInputsDeliverPiConfigWithoutSessionTarget` covers Pi archive entries with and without selection. `TestRemoteInputsCreateTheSessionDirWithNoCredentials`, `TestRemoteInputsMatchCodexContainerLayout`, and `TestExecutorModeRemoteInputsDeliverBundlesWithoutAuth` cover declared targets. |
| `AC-EXECUTORS-REMOTE-DOCKER-002.6`, `AC-AGENTS-PI-REMOTE-AUTH-002.3` | `TestCreateSeedAndStartSeedsBeforeStart` covers fresh launches. `TestRemoteInputsRedeliverOnlyHelpersOnResume` and `TestRemoteReconnectDelegateRedeliversTheHelper` cover preserved containers. |
| `AC-EXECUTORS-REMOTE-DOCKER-002.7` | `TestUploadPortableConfigBundlesWarnsAndContinuesForMissingFiles` and `TestReportPortableConfigWarningsPublishesOptionalCopyWarning` cover skipped files and progress warnings. |

Run the existing Remote Docker launch-and-resume case in the `containers`
Playwright project to exercise the SSH daemon path. The work order gives the
exact Go and Playwright commands.

## Work orders

- [x] [Task 01. Deliver selected bundles with an empty session target](task-01-deliver-pi-config.md) (done)

## Verification results

The document catalog, specification lint, and PR documentation coverage
preflight passed. Implementation verification passed: the red/green Pi
regression test, the targeted Remote Docker cases, the full
`internal/agent/runtime/lifecycle` package, `go build ./...`, `gofmt`,
`scripts/lint-go-changed`, the document validators, and the `containers`
Playwright launch-and-resume case. The work order records the details.

Review follow-up passed: the portable configuration selection now comes from
the authorized executor profile, and the uploader copies only the launched
agent's declared bundles. `TestRemoteInputsRequireAuthorizedProfileBundles`
and `TestRemoteInputsScopeBundlesToTheLaunchedAgent` cover both findings, and
the full lifecycle package, build, lint, and document validators passed again.
PR review follow-up also tightened the saved-selection test input and scoped
the requirement and Pi reconnect wording to the behavior each executor
actually has.

## Risks

The `/root` destination follows the default Docker home. Custom image users
and home overrides can require a different destination or file ownership.
The archive probe covers file delivery. A Pi ACP session also needs the
configured provider and its launch environment.
