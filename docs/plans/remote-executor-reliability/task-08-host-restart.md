---
id: "08-host-restart"
specification_version: 1
title: "Recover real tasks after controller shutdown"
status: in_progress
wave: 6
depends_on: ["02-sprites", "03-remote-docker", "04-ssh-kubernetes", "05-plugins", "06-offline-policy", "07-recovery-ui"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-REMOTE-CONTINUITY-006
acceptance_criteria:
  - AC-PLATFORM-REMOTE-CONTINUITY-006.1
  - AC-PLATFORM-REMOTE-CONTINUITY-006.2
system_design:
  - ../../specs/platform/system-design/remote-executor-continuity.md
---
# Task 08: Recover real tasks after controller shutdown

## Summary

Close remaining restart wiring gaps with a repeatable isolated host lifecycle fixture, real provider transport and independent readback.

## In scope

Disposable Kandev data directory, real Sprite, mock agent, separate observer, numbered output, dirty files and a second session. Extend executor_sprites_e2e_test.go with TestSpritesE2ERemoteContinuity and the scenarios below. Capture the failure before changing behavior.

Use isolated SSH credentials and a disposable host, a dedicated Docker endpoint, a test cluster with a disposable namespace and claims, and the in-tree plugin fixture. Require a prefix-scoped cleanup command for non-Sprites provider resources; the Sprites fixture records and deletes each exact Sprite it created, then verifies it is absent. Extend both restore-reconnect specs with a remote continuity restart case. Have the fixture reopen the same test database and serve the verified live or stopped session. Compare rendered events with the independent receipt inventory. Keep browser fixture results distinct from provider evidence.

## Out of scope

Operating on the user's controller, personal repositories or existing provider resources.

### Provider fixture contract

Keep Sprites in sprites_e2e. Add TestRemoteContinuityHostRestart under a separate remote_continuity_e2e build tag in a new remote_continuity_e2e_test.go in lifecycle. Register this file in scenario inputs when created. Use named subtests SSH, RemoteDocker, KubernetesManagedPVC, KubernetesExistingClaim, KubernetesEphemeral and PluginFixture. Use the existing test-only provider configuration and isolate each run with a unique workspace and resource prefix. Never use a default production cluster, daemon or SSH host. Abort a selected live case with an explicit prerequisite error if the designated disposable target is missing. Do not treat skipped tests as evidence.

For each provider launch the real backend as a child with its own ports, home and database, then send SIGTERM and SIGKILL in separate trials. Restart with the same home after verifying child exit. Keep the provider worker outside that process group. For journaled owners require one dispatch and exactly 1,000 ordered unique messages after two interruptions. For limited owners require an explicit unverified result. Compare independent file hashes only where resource retention applies. Repeat with the original worker absent and verify no automatic replacement of ambiguous owners. Capture the browser state on desktop and phone after reopening the task.

## Acceptance

- Remote progress while offline, exact owner after restart, all messages once, matching hashes and one prompt after reload.
- Correct paused, stopped, unavailable or completed state. No ghost process, lost ownership, automatic resend or cross-session leakage.

## Scenarios

```json
{"version": 1, "inputs": ["apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go", "apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go", "apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go", "apps/backend/internal/agent/runtime/lifecycle/task08_remote_recovery_test.go", "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go", "apps/backend/cmd/mock-agent/handler.go", "apps/web/e2e/fixtures/backend.ts", "apps/web/e2e/tests/system/restore-reconnect.spec.ts", "apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts", "docs/specs/tasks/requirements/prevent-agent-autostart-on-open.md", "docs/specs/tasks/requirements/queued-session-ownership.md", "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_test.go", "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_support_test.go", "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go", "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_cleanup_test.go", "apps/web/e2e/helpers/remote-continuity-restart.ts", "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_fixture_helpers_test.go", "apps/backend/internal/orchestrator/turn_status_record.go", "apps/backend/internal/orchestrator/turn_status_record_test.go", "apps/backend/internal/orchestrator/remote_continuity_projection.go", "apps/backend/internal/task/models/session_continuity.go"], "scenarios": [{"id": "host-restart-recovery", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-006.1"], "owner": "08-host-restart", "setup": "Disposable Kandev data directory, real Sprite, mock agent, separate observer, numbered output, dirty files and a second session", "action": "Send one prompt, observe first receipt, terminate only the disposable controller gracefully and abruptly in separate runs. Drop again mid-replay", "expected": "Remote progress while offline, exact owner after restart, all messages once, matching hashes and one prompt after reload", "check": "executor_sprites_e2e_test.go / TestSpritesE2ERemoteContinuity and remote_continuity_e2e_test.go / TestRemoteContinuityHostRestart", "surfaces": ["desktop", "phone"]}, {"id": "host-restart-failure", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-006.2"], "owner": "08-host-restart", "setup": "Disposable Kandev data directory, real Sprite, mock agent, separate observer, numbered output, dirty files and a second session", "action": "Repeat with provider outage, helper death, explicit Stop and a short controlled interruption", "expected": "Correct paused, stopped, unavailable or completed state. No ghost process, lost ownership, automatic resend or cross-session leakage", "check": "executor_sprites_e2e_test.go / TestSpritesE2ERemoteContinuity and remote_continuity_e2e_test.go / TestRemoteContinuityHostRestart", "surfaces": ["desktop", "phone"]}, {"id": "restart-no-dispatch", "ac": ["AC-PLATFORM-REMOTE-CONTINUITY-006.1"], "owner": "08-host-restart", "setup": "One live remote, one stopped ACP session, a protected queued destination and recorded counters", "action": "Restart without opening a page. Then open each task with both auto-start preference values. Explicitly Resume an eligible stopped session", "expected": "Zero automatic starts, resumes and queued sends from restart. Opening a live task reattaches seamlessly. Stopped sessions respect preference and queue guards. Explicit Resume preserves ACP identity and settles only eligible unknown prompts without resend", "check": "TestSpritesE2ERemoteContinuity and TestRemoteContinuityHostRestart counters plus both restore-reconnect specs", "surfaces": ["desktop", "phone"]}]}
```

## Verification

Run from the repository root. Use a disposable Sprite with credentials supplied privately. Run the short cases with a real isolated controller. The user excluded the eight-hour run and physical phone checks. The overnight scenario remains optional and does not count as evidence for a short run. Verify from a separate observer while the host is down. Reopen the same database, compare projected messages with SQL and inspect both browser layouts. Run equivalent isolated cases on SSH, remote Docker, both Kubernetes storage classes and the plugin fixture using the matrix in the plan. Record unavailable infrastructure as blocked, never passed. Remove only fixture-owned resources and check inventory afterward.

```bash
make -C apps/backend build build-agentctl-linux
(cd apps/backend && KANDEV_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" go test -trimpath -tags 'fts5 sprites_e2e' ./internal/agent/runtime/lifecycle -count=1 -v -run '^TestSpritesE2ERemoteContinuity$/(HostRestartRecovery|HostRestartFailure|ExplicitResume|RestartNoDispatch)$' -timeout 30m)
(cd apps/backend && KANDEV_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" go test -trimpath -tags 'fts5 remote_continuity_e2e' ./internal/agent/runtime/lifecycle -count=1 -v -run '^TestRemoteContinuityHostRestart$' -timeout 26h)
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm e2e:run --host tests/system/restore-reconnect.spec.ts -- --grep 'remote continuity restart')
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/system/mobile-restore-reconnect.spec.ts -- --grep 'remote continuity restart')
# Optional overnight trial. Run separately from the short Sprites suite.
(cd apps/backend && KANDEV_REMOTE_CONTINUITY_RUN_OVERNIGHT=1 go test -trimpath -tags 'fts5 sprites_e2e' ./internal/agent/runtime/lifecycle -count=1 -v -run '^TestSpritesRemoteContinuityOvernight$' -timeout 26h)
git diff --check
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/manager_interaction.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_recovery_evidence.go`
- `apps/backend/internal/agent/runtime/lifecycle/task08_remote_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_cleanup_test.go`
- `apps/backend/cmd/mock-agent/handler.go`
- `apps/web/e2e/fixtures/backend.ts`
- `apps/web/e2e/tests/system/restore-reconnect.spec.ts`
- `apps/web/e2e/tests/system/mobile-restore-reconnect.spec.ts`
- `docs/specs/tasks/requirements/prevent-agent-autostart-on-open.md`
- `docs/specs/tasks/requirements/queued-session-ownership.md`

## Dependencies

02-sprites, 03-remote-docker, 04-ssh-kubernetes, 05-plugins, 06-offline-policy, 07-recovery-ui.

## Risks

A mocked restart can conceal transport failure. Record real shutdown timestamps, provider identity, resource counts, hashes, SQL and rendered history.

## Parallelism

`sequential`

## Inputs

[Requirements](../../specs/platform/requirements/remote-executor-continuity.md) · [Design](../../specs/platform/system-design/remote-executor-continuity.md) · [Provider matrix](plan.md#technical-approach). Include new source and test paths in scenario inputs before recording results.

## Results

- A post-merge Sprite retest passed both controller shutdown modes and the no-dispatch case. Explicit Resume exposed a retained idle delivery stream that blocked idle reclaim. After correcting admission accounting, the stopped-helper regression and live Resume retest passed.
- Fresh review trials passed `TestSpritesE2ERemoteContinuity/HostRestartRecovery` in separate graceful and forced controller shutdowns. Each trial stopped two controller processes while the same Sprite was working. The third controller projected the same 1,000 messages in order, exactly once. The tracked edit, untracked file, and Git status matched. The test removed and verified absence of each disposable Sprite.
- The live `ExplicitResume` case passed after reclaiming the stopped prior helper that still held the journal. It invoked the Resume button's request, kept the original native session, and recorded one original prompt and delivery submission.
- Live Sprites tests passed the missing-worker and explicit Stop cases. The no-dispatch case passed after binding the queued prompt to its committed workflow route. Restart and passive task opens left session, execution, prompt, submission, and queue counts unchanged. Auto-run remained disabled for the queued prompt.

- On 2026-12-16 the user narrowed the live check to a short shutdown of a separate controller, with no overnight or physical phone requirement. An independent probe used two new disposable Sprites, the built controller and agentctl, and the repository mock ACP agent. It submitted one bulk prompt, stopped the entire controller process, verified process exit and closed port, and sampled output directly on the Sprite before restarting Kandev on a different port with the same data directory.
- Graceful shutdown at 17:08:10 UTC. Output grew from 110 to 1,000 while offline. Forced kill at 17:09:00 UTC. Output grew from 117 to 1,000 while offline. In both runs the REST history across 21 pages contained exactly the same ordered 1–1,000 sequence as SQL, with one original prompt, submission, completed turn and completion message. The session reported connected, verified and completed. SHA-256 of a modified tracked file and an untracked file matched before shutdown, offline, after replay and through Kandev file reads. A subsequent message got one reply on the original execution with only one remote agent launch. All disposable Sprites were removed.
- Two earlier stalled workspaces also resumed from 495 and 960 projected messages and passed the same history, file and follow-up checks. This covers short controller outages with a live worker, not provider deletion, a paid model or prolonged outages. Other providers still need live verification.

- The repository test `TestSpritesE2ERemoteContinuity/HostRestartRecovery/signal-SIGTERM` also passed on a new real Sprite with the `fts5 sprites_e2e` build tags. It stopped the isolated controller twice, first after one numbered message and again after two. The final replay contained all 1,000 in order. Both hashes and the exact dirty Git status matched. The test verified deletion of its marked Sprite and exited successfully with the goroutine leak check enabled. The forced kill evidence above comes from the independent probe.

### Earlier runs
- The Kubernetes Sandbox suspension scenario passed in CI. A separate shared-pod restart test timed out twice before passing on retry. Both failed runs discarded completion callbacks with an empty resume identity. The focused raced-resume test reproduced the missing identity and passed after binding the restored execution before checking readiness. The resume, cancellation and recovery checks passed locally. This does not cover the unattended provider trials.


- Added `TestSpritesE2ERemoteContinuity` in `executor_sprites_e2e_test.go` (under `sprites_e2e`) with `HostRestartRecovery`, `HostRestartFailure`, `RestartNoDispatch` and `Overnight` subcases, using the shared restart harness.
- Added `TestRemoteContinuityHostRestart` in `remote_continuity_e2e_test.go` (under `remote_continuity_e2e`) with the required named subtests `SSH`, `RemoteDocker`, `KubernetesManagedPVC`, `KubernetesExistingClaim`, `KubernetesEphemeral`, and `PluginFixture`. The harness launches the real backend binary as an isolated child with its own home, database, ports and process group; sends SIGTERM and SIGKILL in separate trials; checks child exit and same-home restart; runs one prompt with 1,000 numbered messages and a second session; writes dirty files and compares SHA-256 hashes when retention applies; requires an explicit unverified/limited result for ephemeral storage; removes the original worker to verify no automatic replacement; checks explicit Stop and restart-without-opening dispatch invariants; and supports the at-least-eight-hour overnight wait with a completed short task and a budget-limited turn.
- Live prerequisite contract: binaries via `KANDEV_REMOTE_CONTINUITY_BACKEND_BINARY`, `KANDEV_REMOTE_CONTINUITY_MOCK_AGENT_BINARY`, `KANDEV_REMOTE_CONTINUITY_AGENTCTL_LINUX_BINARY`; per-provider `_DISPOSABLE=1`, `_EXECUTOR_CONFIG`, `_PROFILE_CONFIG`, `_REMOVE_WORKER_COMMAND` and `_CLEANUP_COMMAND` for SSH, remote Docker, Kubernetes and PluginFixture (with `{{prefix}}` replaced by a unique run prefix), plus optional `_PROFILE_ENV`; Sprites cleanup uses the exact recorded Sprite names and the test token; PluginFixture uses `KANDEV_REMOTE_CONTINUITY_PLUGIN_PACKAGE` or `.build/kandev-plugin-e2e-1.0.0.tar.gz`.
- Build-tag verification passed:
  - `(cd apps/backend && go test -trimpath -tags 'fts5 remote_continuity_e2e' ./internal/agent/runtime/lifecycle -run '^$' -count=1)`
  - `(cd apps/backend && go test -trimpath -tags 'fts5 sprites_e2e' ./internal/agent/runtime/lifecycle -run '^$' -count=1)`
- Explicit prerequisite errors were verified, not skipped: `TestRemoteContinuityHostRestart/SSH` failed fast with a missing binary/target prerequisite error and `TestSpritesE2ERemoteContinuity` failed fast with `prerequisite missing for Sprites continuity: set SPRITES_API_TOKEN for an isolated disposable test organization`.
- Extended `apps/web/e2e/tests/system/restore-reconnect.spec.ts` and `mobile-restore-reconnect.spec.ts` with `remote continuity restart recovers live and stopped sessions ...` inside `helpers/remote-continuity-restart.ts`. The helper seeds live and stopped sessions with matching remote boot state and a valid Sprites profile credential, records independent SQLite message inventory, restarts the worker backend against the same database, compares SQL/API/render inventories, checks connected/verified versus stopped/unverified summary state, and cleans up.
- Task 08 fixture hardening: the dirty-file fixture now initializes Git in the retained workspace, commits a tracked baseline file, modifies that tracked file plus creates an untracked file, and verifies `git status --porcelain --untracked-files=all` independently before and after restart. The restart-no-dispatch scenario seeds real durable deferred-launch ownership plus `queued_messages` (`queued_by=workflow`) and `queue_session_state.auto_run=0`, exercises `session.ensure`/`session.launch` with `activation_source=session_open` for both auto-start values, and compares actual session, execution-row, active-execution, user-prompt, submission, queued-message and auto-run counters before/after restart and task opens. Overnight now requires a persisted `paused_offline_budget` status record and `turn_disposition=paused`, with the paused marker projected from the persisted terminal outcome.
- Playwright browser verification passed: `(cd apps/web && pnpm e2e:run --host --no-build -- tests/chat/detached-episode.spec.ts tests/system/restore-reconnect.spec.ts --grep 'remote continuity')` passed 3 tests; `(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome -- tests/chat/mobile-detached-episode.spec.ts tests/system/mobile-restore-reconnect.spec.ts --grep 'remote continuity')` passed 3 tests; local non-remote detached notice tests passed on both layouts.
- Prior build-tag compile verification passed for `remote_continuity_e2e` and `sprites_e2e`; targeted regression tests passed for journal fail-closed truncation, Sprites/SSH retained journals, Docker confirmed-absence guard, pause projection, and turn-status persistence. The updated harness compiled with both tags enabled. The focused cleanup-command and child-environment tests passed. A disposable Sprite retained all 3,017 events across a helper restart with a mock agent. Full controller restart and overnight provider verification remain blocked.
- Earlier prerequisites before the isolated Sprites run included no `SPRITES_API_TOKEN`, no disposable SSH host or credentials, no dedicated remote Docker endpoint, no Kubernetes cluster/kubectl or disposable namespace/claims, no packaged plugin fixture target, and no live provider/overnight run. Real provider, real host-restart, and overnight acceptance evidence remains blocked until those designated disposable fixtures are supplied.
- Harness QA repair: non-Sprites live targets now require a cleanup command containing `{{prefix}}`; Sprites fixture names are captured during launch, removed by exact name during cleanup, and checked absent. The isolated backend process filters inherited `SPRITES_API_TOKEN` unless the case is Sprites. Added focused contract tests and registered the cleanup helper as a scenario input.
- Harness QA checks: `gofmt -l` and `git diff --check` passed. The focused tagged Go test was started with `-p=1`, `GOMAXPROCS=2`, `GOMEMLIMIT=1600MiB`, `nice -n 10`, and private `/dev/shm` temporary directories, but remained queued on the shared Go build lock for five minutes and was interrupted before producing output. This check is blocked, not passed. No provider credential was inspected and no live resource was created.

```json
[{"id":"host-restart-recovery","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"7e5201a0755f6aa97dc3d6aea2868d307a81f976d0a3eed01df471dd1a45d86e","observed":"Build-tag fixtures compile under remote_continuity_e2e and sprites_e2e; browser restore-reconnect restart scenarios passed on chromium and mobile-chrome. Live disposable provider targets and real shutdown runs remain blocked; explicit prerequisite checks fail fast.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_test.go","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_support_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_test.go":"b8eb29254eca20fda0769042a2eda283649dbe15aebc036bdeeebb071259551f","apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go":"c4b244ce3e045d54c7b2df91172792ac629875573e2408b69f40ace6fa732833","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_support_test.go":"ed73a3f214ea8b39d495a6efd2878d971c412fd78fcb8010881f0c782998ce70"},"verdict":"blocked"},{"id":"host-restart-failure","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"7e5201a0755f6aa97dc3d6aea2868d307a81f976d0a3eed01df471dd1a45d86e","observed":"Dirty-file Git baseline/status checks, protected queue seeds/counters and strict paused overnight outcome assertions are implemented and desktop/mobile browser restart fixtures passed. Live provider outage/helper-death/Stop and 8h overnight runs remain blocked by unavailable disposable infrastructure.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_fixture_helpers_test.go","apps/backend/internal/orchestrator/turn_status_record_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_test.go":"b8eb29254eca20fda0769042a2eda283649dbe15aebc036bdeeebb071259551f","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go":"5ce67a9f916139da28d57ddb8a1cb25274af979e6709cb191899c392dbb31afb","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_fixture_helpers_test.go":"b19282f0f129fdbf246ab870ce23c466513831a1c59d74c185548169d37e3087","apps/backend/internal/orchestrator/turn_status_record_test.go":"ff822018af373ffaba3dd78b8641e5c3359a8b7f0c53240e48386ce28c8b93de"},"verdict":"blocked"},{"id":"restart-no-dispatch","attempt":1,"revision":"pluginsdk/v0.9.0-25-gbe4b7e352d4f-dirty","digest":"7e5201a0755f6aa97dc3d6aea2868d307a81f976d0a3eed01df471dd1a45d86e","observed":"Restart-no-dispatch fixture now seeds real deferred-launch ownership plus queued workflow messages/auto_run=0, exercises passive ensure/launch guards for both auto-start values, and compares actual DB counters before/after restart/opening. Browser restore-reconnect scenarios passed desktop and mobile; live provider run remains blocked.","evidence":["apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go","apps/web/e2e/helpers/remote-continuity-restart.ts","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_fixture_helpers_test.go"],"sha256":{"apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go":"5ce67a9f916139da28d57ddb8a1cb25274af979e6709cb191899c392dbb31afb","apps/web/e2e/helpers/remote-continuity-restart.ts":"5f3ab47b8462efc337b9032d5f2cd84aad5c6f25f4bfc0d95b19b10ff4656996","apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_fixture_helpers_test.go":"b19282f0f129fdbf246ab870ce23c466513831a1c59d74c185548169d37e3087"},"verdict":"blocked"}]
```
