---
id: "02-transport"
specification_version: 1
title: "Prove Sprite 2 compatibility"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-SPRITE-RUNTIME-001
acceptance_criteria:
  - AC-EXECUTORS-SPRITE-RUNTIME-001.1
  - AC-EXECUTORS-SPRITE-RUNTIME-001.2
  - AC-EXECUTORS-SPRITE-RUNTIME-001.3
system_design:
  - ../../specs/executors/system-design/sprite-runtime.md
---

# Task 02: Prove Sprite 2 compatibility

## Summary

Restore the production path for mixed backend generations. This order gates the rest of the rollout.

## In scope

Reproduce the exact 413 and 409 responses with the pinned SDK before selecting a supported client. Test both direct and pooled paths. Use the private exec proof only if the supported client lacks a working path. Cover every ProxyPort caller, file read and write, proxy cancellation, and mandatory network policy. Extend the existing ExplicitResume harness on a disposable organization. Require a real backend assertion, scrubbed output, named cleanup and a follow-up lookup. Document tested credential types and limitations.

## Out of scope

Changing organization defaults, upgrading retained disks, production credentials or public tunnels.

## Acceptance

1. Only verified complete files become visible with intended modes. Failure leaves no partial executable or leaked private data.
2. Both generations retain identity, files and ordered responses. No extra VM, public listener or leaked proxy remains.
3. Explain the missing capability without token exposure, replacement or policy downgrade.

## Scenarios

```json
{
  "version": 1,
  "inputs": ["apps/backend/internal/agent/runtime/lifecycle/executor_sprites_pending_stop_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_resume_guard_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_explicit_resume_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
    "apps/backend/go.mod",
    "apps/backend/go.sum",
    "apps/backend/internal/agent/runtime/lifecycle/durable_state_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_backend.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_backend_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_credentials.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_fallback_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_helpers.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_lifecycle_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_network.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_policy_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_remote_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transfer.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_transport_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_build_local_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_build_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_cleanup_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_fixture_helpers_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_harness_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_idle_resume_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_sprite_config_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_support_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_ws_test.go",
    "docs/plans/sprite-controller-recovery/preflight.md",
    "docs/public/executors.md"
  ],
  "scenarios": [
    {
      "id": "large-upload",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.1"],
      "owner": "02-transport",
      "setup": "Exercise the pinned SDK ceiling and partial or corrupt writes, then stream a payload larger than 16 MiB through the supported Sprite 2 command path.",
      "action": "Upload the built helper, a small mock binary and private fixture files.",
      "expected": "Only verified complete files become visible with intended modes. Failure leaves no partial executable or leaked private data.",
      "check": "Preflight records the pinned SDK's 413/409 failures. TestSpritesLargeUploadUsesSupportedTransport and the transfer atomicity, corruption and cleanup tests verify exact bytes, digests, permissions and safe failure.",
      "surfaces": []
    },
    {
      "id": "mixed-backends",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.2"],
      "owner": "02-transport",
      "setup": "Create a disposable Sprite 2 through the real executor and provide one retained, owner-verified Sprite 1 with its exact execution, task and session IDs. Change tracked and untracked files.",
      "action": "Run ExplicitResume on v2 and production RecoverInstancesDetailed against the retained v1 fixture. Run the idle-owner duplicate-Resume case against a second disposable v2 fixture.",
      "expected": "Both generations retain identity, files and ordered responses. The retained v1 fixture is never deleted. Duplicate Resume creates no extra owner or Sprite, public listener or leaked proxy.",
      "check": "ExplicitResume reads the provider backend as sprites_2; the retained v1 path reads sprites_1 and exercises production recovery through its private proxy. Capture Git/file readback, native/execution IDs, ordered request IDs, exact prompt/submission counts, provider Sprite-name set and cleanup of only the fixture-owned v2 resources.",
      "surfaces": []
    },
    {
      "id": "restricted-token",
      "ac": ["AC-EXECUTORS-SPRITE-RUNTIME-001.3"],
      "owner": "02-transport",
      "setup": "Use a separate fresh list-only fm2_ credential against the named disposable v2 Sprite, and keep the mandatory-policy rejection as an independent test.",
      "action": "List the known resource, then attempt private exec with the list-only credential.",
      "expected": "Listing succeeds, private exec is denied with an HTTP permission status, the error is sanitized, no fallback or resource mutation occurs, and the list-only credential is absent from the backend child environment.",
      "check": "The tagged restricted-token path requires KANDEV_REMOTE_CONTINUITY_SPRITES_LIST_ONLY_TOKEN, records no credential value, and verifies HTTP 401/403. Local tests cover denial, list failure, unexpected success and non-permission errors; mandatory policy rejection remains independently checked.",
      "surfaces": []
    }
  ]
}
```

## Verification

Start with the failing large-upload case. A listener can open before its first request fails. Verify real WebSocket output and a second independent connection after closing the first. Save the before and after results and the independent observations named in each scenario. Require executed assertions and record any skipped prerequisite as a gap.

Every live Sprite scenario requires `SPRITES_API_TOKEN` to be a fresh scoped `fm2_` credential and `KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG=1`. Run `IdleOwnerDuplicateResumeLateResponse` with that credential alone. Run `Sprite2Resume` with an additional temporary read-only child in `KANDEV_REMOTE_CONTINUITY_SPRITES_LIST_ONLY_TOKEN`. This checks the build profile, restricted exec, loss of the host and guest controllers, file preservation and a distinct follow-up. The full `ExplicitResume` case additionally requires the retained Sprite 1 identity fields. It validates prerequisites before starting the controller. An independent Sprite 2 run cannot certify mixed-backend recovery.

For a separate Sprites 1 organization, supply its fixture-scoped credential through `KANDEV_REMOTE_CONTINUITY_SPRITES_V1_TOKEN`. When omitted, the retained fixture must belong to the primary organization. The test only uses the extra credential for that named fixture and excludes it and the list-only credential from the controller environment. Keep the fixture owner marker, execution, task and session checks in both cases.

```bash
(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run '^Test(RemoteContinuitySprites|Sprites)' -count=1 -timeout=10m)
(cd apps/backend && go test -trimpath -race -tags remote_continuity_e2e -run '^Test(RemoteContinuitySpritesLiveConfigSeparatesFixturesAndCredentials|RemoteContinuitySpritesLiveConfigRequiresOnlyExecutionCredentialForSprite2Scenarios|RemoteContinuitySpritesListOnlyProbeUsesOnlyRestrictedCredential|RemoteContinuityGoBuildObservationSamplesAndCleansUp|RemoteContinuityGoBuildObservationPreservesFailuresAndCleansUp|RemoteContinuityGoBuildReadbackAndControllerMemory|RemoteContinuityGoBuildFixtureRunsMakeAndCompilerReadbackLocally|RemoteContinuityGoBuildSampleScriptKeepsUnreadablePSIUnknown|RemoteContinuityGoBuildObservationRejectsIncompleteHostSamples|RemoteContinuityGoBuildProcessCleanupChecksStopAndReadback|RemoteContinuitySpritesCleanupNeverOwnsRetainedFixture|RemoteContinuityWSClientKeepsDuplicateResumeResponsesCorrelated|RemoteContinuityBuildEnvironmentScopesSpritesToken|ValidateRemoteContinuitySpritesCredential)$' -count=1 -timeout=5m ./internal/agent/runtime/lifecycle)
make -C apps/backend build-kandev build-agentctl-linux build-mock-agent-linux
(cd apps/backend && \
  KANDEV_REMOTE_CONTINUITY_BACKEND_BINARY="$PWD/bin/kandev" \
  KANDEV_REMOTE_CONTINUITY_MOCK_AGENT_BINARY="$PWD/bin/mock-agent-linux-amd64" \
  KANDEV_REMOTE_CONTINUITY_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" \
  go test -trimpath -tags sprites_e2e,fts5 -run '^TestSpritesE2ERemoteContinuity$/^IdleOwnerDuplicateResumeLateResponse$' -count=1 -v -timeout=20m ./internal/agent/runtime/lifecycle)
(cd apps/backend && \
  KANDEV_REMOTE_CONTINUITY_BACKEND_BINARY="$PWD/bin/kandev" \
  KANDEV_REMOTE_CONTINUITY_MOCK_AGENT_BINARY="$PWD/bin/mock-agent-linux-amd64" \
  KANDEV_REMOTE_CONTINUITY_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" \
  go test -trimpath -tags sprites_e2e,fts5 -run '^TestSpritesE2ERemoteContinuity$/^Sprite2Resume$' -count=1 -v -timeout=20m ./internal/agent/runtime/lifecycle)
(cd apps/backend && \
  KANDEV_REMOTE_CONTINUITY_BACKEND_BINARY="$PWD/bin/kandev" \
  KANDEV_REMOTE_CONTINUITY_MOCK_AGENT_BINARY="$PWD/bin/mock-agent-linux-amd64" \
  KANDEV_REMOTE_CONTINUITY_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" \
  go test -trimpath -tags sprites_e2e,fts5 -run '^TestSpritesE2ERemoteContinuity$/^(ExplicitResume|IdleOwnerDuplicateResumeLateResponse)$' -count=1 -v -timeout=20m ./internal/agent/runtime/lifecycle)
(cd apps/backend && \
  KANDEV_REMOTE_CONTINUITY_BACKEND_BINARY="$PWD/bin/kandev" \
  KANDEV_REMOTE_CONTINUITY_MOCK_AGENT_BINARY="$PWD/bin/mock-agent-linux-amd64" \
  KANDEV_REMOTE_CONTINUITY_AGENTCTL_LINUX_BINARY="$PWD/bin/agentctl-linux-amd64" \
  go test -trimpath -tags sprites_e2e,fts5 -run '^TestSpritesE2ERemoteContinuity$' -count=1 -v -timeout=30m ./internal/agent/runtime/lifecycle)
git diff --check
```

## Files likely touched

- `apps/backend/go.mod`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_helpers.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_network.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/executor_sprites_e2e_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/remote_continuity_e2e_scenario_test.go`
- `docs/public/executors.md`

## Dependencies

None.

## Risks

A listener can open before its first request fails. Verify real WebSocket output and a second independent connection after closing the first.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/executors/requirements/sprite-runtime.md), [system design](../../specs/executors/system-design/sprite-runtime.md), [provider preflight](preflight.md) and the existing fixtures listed above. Include any additional touched sources and tests in the scenario inputs before recording evidence.

## Results

Local verification passed:

- `(cd apps/backend && go test -trimpath -race ./internal/agent/runtime/lifecycle -run '^Test(RemoteContinuitySprites|Sprites)' -count=1 -timeout=10m)` passed after the transport test fixture fix. `02-transport-race-verbose-iteration-2.txt` preserves the earlier fixture failure; `02-transport-race-iteration-2.txt` is the final exact command result. `02-transport-boundaries-iteration-2.txt` names the Sprite 2 file read and active-bridge cancellation checks.
- `make -C apps/backend build-agentctl-linux build-mock-agent-linux` passed.
- The tagged credential guard subtests passed for missing, unscoped, missing-disposable-org and authorized fixture cases.
- `git diff --check`, changed-Go `gofmt` check, `python3 scripts/plan.py validate docs/plans/sprite-controller-recovery`, `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
- The required tagged `ExplicitResume` command compiled but exited at the fresh credential prerequisite because `SPRITES_API_TOKEN` and `KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG` are unset. It made no provider request. The final output is `~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt`.

Current final refresh on 2026-12-18: all four requested tagged harness gaps are implemented: retained Sprite 1 plus fresh Sprite 2, a distinct list-only credential path, actual Make/compiler readback with host measurements, and interrupted idle-owner duplicate Resume with a held late response. Local fake/race tests and the tagged package compile pass. The rebuilt current binaries are inventoried. The exact live command stops at the absent primary scoped credential before provider access. This refresh supersedes the earlier iteration-4 audit that recorded those harness gaps as missing; prior attempts and audit remain preserved.

Current scenario-scope refresh on 2026-12-18: basic Sprite 2 cases now require only the mandatory primary scoped credential and disposable-org marker. ExplicitResume alone loads the retained Sprite 1 and separate list-only fixtures, validating them before any provider operation. The independent idle-owner command reaches only the primary credential gate in this environment; the local regression and tagged compile pass. No provider request was made.

```json
[
  {
    "id": "large-upload",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "c496fe60e17758fb526931391b1e70b3ece9864a9ce65edccb1d05eae0ef8d4f",
    "observed": "The pinned SDK preflight reproduced the Sprite 2 HTTP 413 file ceiling and HTTP 409 legacy route failures. TestSpritesLargeUploadUsesSupportedTransport then streamed and verified an exact 17 MiB payload over the versioned WebSocket exec route. Atomic publication, corrupt payload, symlink boundary and cleanup tests passed. Earlier failed attempts remain in the evidence directory, including the initial unsupported API version, fixture framing errors and reconnect race; the verbose race rerun passes.",
    "evidence": [
      "docs/plans/sprite-controller-recovery/preflight.md",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-unit-iteration-11-red-v2-sdk.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-lifecycle-race-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-iteration-6.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-1.txt"
    ],
    "sha256": {
      "docs/plans/sprite-controller-recovery/preflight.md": "4f26bebb332f4ffec4fb6c1da7199c1c0d6af22ca86f95aee33851e08bb5589e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-unit-iteration-11-red-v2-sdk.txt": "329c57ad6e745a5317e74597ba4639705f08f9a60abc93d9ddf6dd4d9efbea1b",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-lifecycle-race-iteration-1.txt": "c4f810c22cc353574484cd909fc1849da5081311459c88bb60912c717108953f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-iteration-4.txt": "c054198ac758710aa25363543643c7d923c27c1a1060e5af6e6341d865b0722e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-iteration-6.txt": "21e696d214352f56c2dd4e4da65a1670f831341bbbca2696415a07f6e80ba1b0",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-1.txt": "432496b780b0e28649789089dacf3ffe2515982197d53f579f61ee4821a2af55"
    },
    "verdict": "pass"
  },
  {
    "id": "large-upload",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "fd6a937c8cfe64690362d638d918c5b2cf1b4af0dba8ae17f5efed83f3e0b985",
    "observed": "After adding versioned Sprite 2 file-read coverage and active-relay cancellation assertions, the exact race suite passed. The 17 MiB upload, verified atomic promotion, corruption rejection, path boundaries, read bytes and canceled-connection cleanup all pass in the local provider fixture.",
    "evidence": [
      "docs/plans/sprite-controller-recovery/preflight.md",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-boundaries-iteration-2.txt"
    ],
    "sha256": {
      "docs/plans/sprite-controller-recovery/preflight.md": "4f26bebb332f4ffec4fb6c1da7199c1c0d6af22ca86f95aee33851e08bb5589e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-2.txt": "10e601e861a4fba7b94c1e1f7b21afb5a944a7a46f717e5f627f7fc7c6c55b16",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-iteration-2.txt": "c0bb5f64dee276f45d0b7e9c150d601eb4d41b2359531402a3aeda4d130a56fd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-boundaries-iteration-2.txt": "171d10e9ce312f6c0a3f702219683e360b798f9b7415e832eac8f659a5010a54"
    },
    "verdict": "pass",
    "resolution": "The input digest changed when the Sprite 2 read and in-flight cancellation cases were added. The updated boundary tests and exact race suite now pass."
  },
  {
    "id": "mixed-backends",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "c496fe60e17758fb526931391b1e70b3ece9864a9ce65edccb1d05eae0ef8d4f",
    "observed": "Local v1 recovery, v2 private relay, independent connection, listener cleanup and session ownership assertions passed. The required production ExplicitResume run compiled but stopped before any provider request because SPRITES_API_TOKEN and KANDEV_REMOTE_CONTINUITY_SPRITES_DISPOSABLE_ORG were unset. Live v2 stream, detach, reload, follow-up turn, retained files and provider cleanup remain unverified.",
    "evidence": [
      "docs/plans/sprite-controller-recovery/preflight.md",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-1.txt"
    ],
    "sha256": {
      "docs/plans/sprite-controller-recovery/preflight.md": "4f26bebb332f4ffec4fb6c1da7199c1c0d6af22ca86f95aee33851e08bb5589e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-1.txt": "432496b780b0e28649789089dacf3ffe2515982197d53f579f61ee4821a2af55",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-1.txt": "3f685d050eb9d5a07c385f968ab82399162e2a3de307f0dc8a46340f04d4d68d"
    },
    "verdict": "blocked"
  },
  {
    "id": "mixed-backends",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "fd6a937c8cfe64690362d638d918c5b2cf1b4af0dba8ae17f5efed83f3e0b985",
    "observed": "The expanded race run found that the fake provider treated stdin EOF from cancellation of the third active bridge as a premature close. The first two completed relay streams, Sprite 2 file read and all other selected Sprite tests passed in this run.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-2.txt": "10e601e861a4fba7b94c1e1f7b21afb5a944a7a46f717e5f627f7fc7c6c55b16"
    },
    "verdict": "fail",
    "resolution": "The fixture now distinguishes expected EOF from cancellation on the third established bridge. The targeted boundary tests and exact full race rerun pass."
  },
  {
    "id": "mixed-backends",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "fd6a937c8cfe64690362d638d918c5b2cf1b4af0dba8ae17f5efed83f3e0b985",
    "observed": "The local v1 recovery, v2 command transport, file reads, independent relays and active-connection cleanup now pass the exact race suite. Production ExplicitResume compiled but stopped before any provider request because the required fresh scoped token and disposable-organization marker are unset. Live v2 stream, detach, reload, follow-up turn, retained files and provider cleanup remain unverified.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-boundaries-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-boundaries-iteration-2.txt": "171d10e9ce312f6c0a3f702219683e360b798f9b7415e832eac8f659a5010a54",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-iteration-2.txt": "c0bb5f64dee276f45d0b7e9c150d601eb4d41b2359531402a3aeda4d130a56fd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "The relay fixture failure was repaired and local checks now pass. The production scenario is still blocked at its credential prerequisite."
  },
  {
    "id": "restricted-token",
    "attempt": 1,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "c496fe60e17758fb526931391b1e70b3ece9864a9ce65edccb1d05eae0ef8d4f",
    "observed": "The mocked list-only credential fixture and policy rejection tests passed. The Sprite 2 preflight reports missing execution permissions with HTTP status, sanitizes the response body and makes no ProxyPort fallback; mandatory policy rejection stops creation. Live validation of the requested fresh scoped fm2_ credential and capability response is blocked by the same unset disposable test credentials.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-1.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-verbose-iteration-1.txt": "432496b780b0e28649789089dacf3ffe2515982197d53f579f61ee4821a2af55",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-iteration-1.txt": "30c2298cf930ee9cf3cbf434cded80162e4271695b002a89e113810a804ac925",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-1.txt": "3f685d050eb9d5a07c385f968ab82399162e2a3de307f0dc8a46340f04d4d68d"
    },
    "verdict": "blocked"
  },
  {
    "id": "restricted-token",
    "attempt": 2,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "fd6a937c8cfe64690362d638d918c5b2cf1b4af0dba8ae17f5efed83f3e0b985",
    "observed": "The mocked restricted-exec and mandatory-policy rejection tests pass with sanitized HTTP status, no response-body or token leak, and no ProxyPort fallback. The credential guard also passes. The live scoped fm2_ capability test remains blocked because the test token and disposable-org marker are unavailable.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-iteration-2.txt": "c0bb5f64dee276f45d0b7e9c150d601eb4d41b2359531402a3aeda4d130a56fd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-iteration-1.txt": "30c2298cf930ee9cf3cbf434cded80162e4271695b002a89e113810a804ac925",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-iteration-2.txt": "b0143d5c13970f0cb18a1fb1aa3f9ce4d9d82d57e9d95357a739cd39aef56ba1"
    },
    "verdict": "blocked",
    "resolution": "The added local read and active-bridge cancellation tests pass. Live permission evidence still requires the isolated test credential and organization marker."
  },
  {
    "id": "large-upload",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ba7069e4c400d7e95ec5a405268f214f9a4dcbb1d297cb773141345dec68befe",
    "observed": "The exact race-detected transport suite passes current large-upload, transfer atomicity/corruption/path, Sprite 2 file-read, relay-cancellation and mocked policy cases. The current backend, Linux agentctl and mock-agent binaries rebuilt successfully; the tagged credential guard passes. Provider checks remain separately blocked at their prerequisite gate.",
    "evidence": [
      "docs/plans/sprite-controller-recovery/preflight.md",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-build-refresh-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-refresh-iteration-3.txt"
    ],
    "sha256": {
      "docs/plans/sprite-controller-recovery/preflight.md": "4f26bebb332f4ffec4fb6c1da7199c1c0d6af22ca86f95aee33851e08bb5589e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt": "cd4a6289c1beba95686bb07455ede2702ec7c6cca1bc8edb73e3fe6991f57f78",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-build-refresh-iteration-3.txt": "65e51077bfff97fd3e74519a41d92828a6e93b949318da6cd9708d6539872b29",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-refresh-iteration-3.txt": "76809fbf307bb81bc99fe90bcf1b1241aab747b716f1420b51988450f00e946d"
    },
    "verdict": "pass",
    "resolution": "The current-input local transport and upload evidence passes; provider-specific scenarios remain separate gates."
  },
  {
    "id": "mixed-backends",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ba7069e4c400d7e95ec5a405268f214f9a4dcbb1d297cb773141345dec68befe",
    "observed": "Local Sprite 1 fake recovery and Sprite 2 transport tests pass. The live ExplicitResume fixture now compiles with owner-checked remote controller loss, host loss, retained file/native-session checks and a distinct follow-up with exact prompt/submission counts. The exact tagged command stopped before any provider request because the fresh scoped token and disposable-org marker are unset. The live entrypoint still provisions only a new Sprite 2; no real retained Sprite 1 backend was exercised.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-3.md",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-refresh-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-prerequisites-iteration-3.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt": "cd4a6289c1beba95686bb07455ede2702ec7c6cca1bc8edb73e3fe6991f57f78",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-3.md": "b090ef5b9dc9d683d84c8a883ec7ed1e778604ca45b2e6c19c10cb20bbe1c435",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-refresh-iteration-3.txt": "76809fbf307bb81bc99fe90bcf1b1241aab747b716f1420b51988450f00e946d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt": "2b7cfa8b1af46d7e00161d8d652a9704e4b829a2cb177eb4858bd35b6aa00424",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-prerequisites-iteration-3.txt": "364e32286990ed4f9946598fe0c946c07bbe27a83beec339de97667cbb1b21f0"
    },
    "verdict": "blocked",
    "resolution": "Run the revised Sprite 2 scenario with isolated credentials, then supply a retained Sprite 1 fixture and capture independent provider/backend readback before claiming mixed-generation parity."
  },
  {
    "id": "restricted-token",
    "attempt": 3,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ba7069e4c400d7e95ec5a405268f214f9a4dcbb1d297cb773141345dec68befe",
    "observed": "The mocked restricted-exec and mandatory-policy rejection cases and all credential-validator subtests pass. No real list-only credential is configured, and the tagged live entrypoint has no separate list-only credential input; live capability denial and sanitization therefore remain unverified.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-refresh-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-3.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-race-refresh-iteration-4.txt": "cd4a6289c1beba95686bb07455ede2702ec7c6cca1bc8edb73e3fe6991f57f78",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-credential-guard-refresh-iteration-3.txt": "76809fbf307bb81bc99fe90bcf1b1241aab747b716f1420b51988450f00e946d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-refresh-iteration-3.txt": "2b7cfa8b1af46d7e00161d8d652a9704e4b829a2cb177eb4858bd35b6aa00424",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-3.md": "b090ef5b9dc9d683d84c8a883ec7ed1e778604ca45b2e6c19c10cb20bbe1c435"
    },
    "verdict": "blocked",
    "resolution": "Use a separately issued list-only credential in a disposable test organization and exercise real provider denial without fallback or token output."
  },
  {
    "id": "large-upload",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ba7069e4c400d7e95ec5a405268f214f9a4dcbb1d297cb773141345dec68befe",
    "observed": "The refreshed race-detected lifecycle suite passes the 17 MiB Sprite 2 upload, verified atomic promotion, corruption rejection, path/symlink boundaries, Sprite 2 reads, relay cancellation, and selected local transport cases. The current backend, Linux agentctl and mock-agent binaries rebuilt; all four credential-guard cases passed; scoped Go lint across 41 changed Go files reported 0 issues. These are local/mock results only.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-build-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-credential-guard-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-scoped-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-full-attempt-4-aborted.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-plan-validate.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-docs-validate.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-spec-lint.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-diff-gofmt.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt": "6f60250b4d0721b3da758f7dbd2f1fc5f5f4e776501caf2f6819c7ea9724087c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-build-iteration-4.txt": "acb30cae882108e3d854d720ff7f15459dce07137b63003680d10576b4236410",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-credential-guard-iteration-4.txt": "30c2298cf930ee9cf3cbf434cded80162e4271695b002a89e113810a804ac925",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-scoped-iteration-5.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt": "90091d8901a2a2af3aa736d7e5bd2fd03f01f1ca352d2b5e58016f46b2491b02",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-go-lint-full-attempt-4-aborted.txt": "86c6fdb06daa0a9207835b20df664ae89291d04770f2b96ecf1088d609ac7b79",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-plan-validate.txt": "0e290ea31c100b2b545091d5147de4e81f37dfad8cbaf9d792a5f71757f53bb3",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-docs-validate.txt": "560ef4fec5a3ed4efd514236465e536c93b227d094bf61bf9ae08d2911ef9135",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-spec-lint.txt": "24ae7e9cee590624a3fb10ce2efa3e6675afbc288672128ed7c19611efecadce",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/final-diff-gofmt.txt": "7993f3d454eae10f63c614c7e8e486b48c3f6386781359c4aaa692e563c02bbd"
    },
    "verdict": "pass",
    "resolution": "The full-backend lint extra audit was interrupted after 11m06s during package loading and is preserved as a non-pass; the required changed-Go lint passed."
  },
  {
    "id": "mixed-backends",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ba7069e4c400d7e95ec5a405268f214f9a4dcbb1d297cb773141345dec68befe",
    "observed": "The exact tagged ExplicitResume command with the current backend binary exited at the missing fresh scoped credential gate before any provider request. Its source verifies remote agentctl loss, host SIGKILL, native session identity, dirty tracked/untracked file hashes, a distinct follow-up, and prompt/submission counts. The audit confirms the live entrypoint provisions only a new Sprite 2 and has no real retained Sprite 1 fixture.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-4.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-prerequisites-iteration-4.txt": "90091d8901a2a2af3aa736d7e5bd2fd03f01f1ca352d2b5e58016f46b2491b02",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-4.md": "d85f4fa375795e26382a0fae891dd4ae20be17309415c29972e8c3ba2de1fcc2"
    },
    "verdict": "blocked",
    "resolution": "Run after secure isolated credentials are configured and the live harness accepts a designated, owner-verified retained Sprite 1 fixture; verify both backend identities, ordered responses, files, no extra VM, and cleanup."
  },
  {
    "id": "restricted-token",
    "attempt": 4,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "ba7069e4c400d7e95ec5a405268f214f9a4dcbb1d297cb773141345dec68befe",
    "observed": "Local mocked restricted-exec sanitization and mandatory-policy rejection remain covered by the passing transport race suite. The current tagged live entrypoint accepts only SPRITES_API_TOKEN and has no separate list-only credential input. The exact live command stopped before provider access, so real list-only denial and token-safe error output are unverified.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-4.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-race-iteration-5.txt": "6f60250b4d0721b3da758f7dbd2f1fc5f5f4e776501caf2f6819c7ea9724087c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-final-live-e2e-iteration-4.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-4.md": "d85f4fa375795e26382a0fae891dd4ae20be17309415c29972e8c3ba2de1fcc2"
    },
    "verdict": "blocked",
    "resolution": "Add or supply a dedicated list-only credential fixture and exercise the real provider denial against a fixture-owned resource; assert no fallback, token exposure, resource mutation, or policy downgrade."
  },
  {
    "id": "large-upload",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "98672afe363a420766e3108fac6331d9356cffd58837eec431aeffd52f9a13b3",
    "observed": "The current race-detected transfer boundary tests pass the supported 17 MiB upload, file read and restricted-exec/no-fallback assertions. The pinned SDK 413/409 preflight and exact payload/atomicity documentation remain recorded in preflight.md.",
    "evidence": [
      "docs/plans/sprite-controller-recovery/preflight.md",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-transfer-boundaries-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt"
    ],
    "sha256": {
      "docs/plans/sprite-controller-recovery/preflight.md": "4f26bebb332f4ffec4fb6c1da7199c1c0d6af22ca86f95aee33851e08bb5589e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-transfer-boundaries-current-final-iteration-1.txt": "772243510eb169ec1768121907e8cddfe2d386394f7a1d5ae6172ec5ec59e988",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd"
    },
    "verdict": "pass",
    "resolution": "The current input digest is covered by the focused transport race tests and broad lifecycle race rerun; older SDK and fixture failures remain preserved."
  },
  {
    "id": "mixed-backends",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "98672afe363a420766e3108fac6331d9356cffd58837eec431aeffd52f9a13b3",
    "observed": "The real Sprite 1 retained fixture and Sprite 2 ExplicitResume path are implemented and the tagged package compiles. Local fake-provider tests verify fixture configuration, identity/call safety, duplicate response correlation and cleanup. The exact live command exits at the missing scoped fm2_ credential gate before any provider request, so real mixed-generation file/session readback, interruption, prompt counts and cleanup have not run.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-current-binary-inventory-final-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-current-final-iteration-1.txt": "4cdb843f90ec67e6cfaa37c5c8d0b2a0113fcfb74702e1bb25039b6fde8bbe7d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-current-final-iteration-1.txt": "09d24a7fea91e440a48756c6925f315305444a87c15bb526a738f86fd619f2de",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt": "4fc7783d5921897a21d6a59f5c9f3406f2bececed268c116da017eefd9da5f5c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-current-binary-inventory-final-iteration-2.txt": "cdf2015d82abbb6b800547049baff700e048e406c03dfc9f80087f77d450320d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md": "7f6e7c9b1912cf77ee387f02e5da7dc7cfc201d3d1ea7128ee03946fc0feefd9"
    },
    "verdict": "blocked",
    "resolution": "Run both tagged provider subtests in the dedicated disposable organization after securely provisioning the separate scoped credentials and owner-verified retained Sprite 1 fixture."
  },
  {
    "id": "restricted-token",
    "attempt": 5,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "98672afe363a420766e3108fac6331d9356cffd58837eec431aeffd52f9a13b3",
    "observed": "The separate list-only credential path and local denial/failure sanitation cases pass under race detection. No live list-only token is configured, so actual list success, provider HTTP 401/403, unchanged resource and owner marker, and child-environment exclusion have not been verified against Sprite.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-current-binary-inventory-final-iteration-2.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-current-final-iteration-1.txt": "4cdb843f90ec67e6cfaa37c5c8d0b2a0113fcfb74702e1bb25039b6fde8bbe7d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt": "4fc7783d5921897a21d6a59f5c9f3406f2bececed268c116da017eefd9da5f5c",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-current-binary-inventory-final-iteration-2.txt": "cdf2015d82abbb6b800547049baff700e048e406c03dfc9f80087f77d450320d",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-5.md": "7f6e7c9b1912cf77ee387f02e5da7dc7cfc201d3d1ea7128ee03946fc0feefd9"
    },
    "verdict": "blocked",
    "resolution": "Keep the provider denial blocked until a distinct list-only scoped fm2_ credential is used against the designated disposable v2 fixture."
  },
  {
    "id": "large-upload",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "8cdcbcfab9baa2d087ef561ff294404437fee6644e044274bc860a2baf9db85f",
    "observed": "The scenario-scoped config regression and focused race-detected upload/read/restricted-exec boundary tests pass. A basic Sprite 2 path no longer parses unrelated V1/list-only inputs; transfer code and large-upload assertions are unchanged.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-transfer-boundaries-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-go-lint-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-gofmt-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-diff-check-scenario-config-fix-iteration-1.txt"
    ],
    "verdict": "pass",
    "resolution": "The work-order input digest changed with scenario-specific test configuration; current local config and transfer evidence passes. Prior provider SDK/transport attempts remain preserved.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-transfer-boundaries-current-final-iteration-1.txt": "772243510eb169ec1768121907e8cddfe2d386394f7a1d5ae6172ec5ec59e988",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/01-02-04-05-lifecycle-race-current-final-iteration-1.txt": "50fdba84f242e4ca1d58c9bc2ad6805035ff97abc7ddd3d511f5acc4685bb1dd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-go-lint-scenario-config-fix-iteration-1.txt": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-gofmt-scenario-config-fix-iteration-1.txt": "4a4ad1b2e38a3b7c742139de3a2816bac871ab1777d057c3fefdb55895f026d6",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-diff-check-scenario-config-fix-iteration-1.txt": "7e62a729ba7f670676ab0fd8234e42c5a05091d447027abf91854d95b4937a3f"
    }
  },
  {
    "id": "mixed-backends",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "8cdcbcfab9baa2d087ef561ff294404437fee6644e044274bc860a2baf9db85f",
    "observed": "ExplicitResume still requires and validates the retained Sprite 1 fixture and separate list-only credential before provider operations. Its mixed-backend, retained-file, prompt/submission, Go-build and restricted-token assertions remain in the full path and compile. Provider execution is blocked at the mandatory absent primary credential.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-6.md",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt"
    ],
    "verdict": "blocked",
    "resolution": "Run the documented full Sprite continuity set after securely provisioning the dedicated credentials and owner-verified retained Sprite 1 fixture.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt": "4aa2e46718f47be7cbda4032f88585e5d7528cdc71271a77be0664896626944e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-6.md": "ae0b9f0c5ee3226fad119cacef190223a974f76f500a566af013536b261c36b7",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-live-e2e-current-prerequisite-gate-iteration-3.txt": "4fc7783d5921897a21d6a59f5c9f3406f2bececed268c116da017eefd9da5f5c"
    }
  },
  {
    "id": "restricted-token",
    "attempt": 6,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "8cdcbcfab9baa2d087ef561ff294404437fee6644e044274bc860a2baf9db85f",
    "observed": "Separate list-only permission, sanitation and no-fallback fakes still pass. The real provider denial remains part of ExplicitResume and is not skipped; it has not run because the mandatory primary credential is absent.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-6.md"
    ],
    "verdict": "blocked",
    "resolution": "Run the preserved ExplicitResume restricted-token assertions with the distinct list-only scoped credential after the required primary gate passes.",
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-local-harness-scenario-config-fix-iteration-1.txt": "bcdf87a439909a35e84a2981f77e369c0c0e8414a13fec8ca7cc3d5d0940b983",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprites-tag-compile-scenario-config-fix-iteration-1.txt": "4aa2e46718f47be7cbda4032f88585e5d7528cdc71271a77be0664896626944e",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-sprite2-independent-live-prerequisite-gate-fix-iteration-1.txt": "ac5bd06db10cc04a7eb52fea56a700dc3bfa5e97f7e53f665b8a77487f4586eb",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/02-transport-harness-audit-iteration-6.md": "ae0b9f0c5ee3226fad119cacef190223a974f76f500a566af013536b261c36b7"
    }
  },
  {
    "id": "large-upload",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d8c50a232c748231745d7aa15816699f0220d0c8a8920e8a7ba1b21589aae2a1",
    "observed": "The managed binary ran on Sprite 2. Local race tests covered large transfers, atomic publication, mode and digest checks, corrupt input and symlink rejection.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log": "fe94d931d4810537d197fcbe6b177f70dd7a7ec745a6f282cf10acbf76ab8593",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt": "659a0e36754c75d8dd77b6f22f90f0d987d1e37af8dd3b2427259141191ebd1a"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "mixed-backends",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d8c50a232c748231745d7aa15816699f0220d0c8a8920e8a7ba1b21589aae2a1",
    "observed": "The separate retained Sprite 1 fixture is still required by 02-transport. Live v2 checks and local version routing do not establish live v1 continuity.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt": "659a0e36754c75d8dd77b6f22f90f0d987d1e37af8dd3b2427259141191ebd1a",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log": "fe94d931d4810537d197fcbe6b177f70dd7a7ec745a6f282cf10acbf76ab8593"
    },
    "verdict": "blocked",
    "resolution": "Run ExplicitResume with a designated retained Sprite 1 fixture and scoped credentials for both organizations."
  },
  {
    "id": "restricted-token",
    "attempt": 7,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "d8c50a232c748231745d7aa15816699f0220d0c8a8920e8a7ba1b21589aae2a1",
    "observed": "A list-only child credential listed the test Sprite but could not execute a private command. Tests covered sanitized denial, no fallback, credential exclusion and required policy.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797638364.log": "fe94d931d4810537d197fcbe6b177f70dd7a7ec745a6f282cf10acbf76ab8593",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-1660449.txt": "659a0e36754c75d8dd77b6f22f90f0d987d1e37af8dd3b2427259141191ebd1a"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "large-upload",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "291d1fbcf3f9e9675244a0e9e31cbf1873913ae0df02be12fa0de1f03fa3d9b0",
    "observed": "The managed binary ran on Sprite 2. Local race tests covered large transfers, atomic publication, mode and digest checks, corrupt input and symlink rejection.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log": "36d3000a17bae7a8ec954ec476c4e202c136fb8b64ec953e1620e73f8bc6e33b",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt": "f81e0ffa921ac15d5f3f4dc10f3f4ea2629d84823c4ef67da576b31426c823f7",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log": "098a3cf11e6c7973450cb3933edf56334454e9fc4d76eb6718c5c4b13d384a89"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "mixed-backends",
    "attempt": 9,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "291d1fbcf3f9e9675244a0e9e31cbf1873913ae0df02be12fa0de1f03fa3d9b0",
    "observed": "The separate retained Sprite 1 fixture is still required by 02-transport. Live v2 checks and local version routing do not establish live v1 continuity.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log": "36d3000a17bae7a8ec954ec476c4e202c136fb8b64ec953e1620e73f8bc6e33b",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt": "f81e0ffa921ac15d5f3f4dc10f3f4ea2629d84823c4ef67da576b31426c823f7",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log": "098a3cf11e6c7973450cb3933edf56334454e9fc4d76eb6718c5c4b13d384a89"
    },
    "verdict": "blocked",
    "resolution": "Run ExplicitResume with a designated retained Sprite 1 fixture and scoped credentials for both organizations."
  },
  {
    "id": "restricted-token",
    "attempt": 8,
    "revision": "ebeb80d0720df1bc15dc5aa5c51f25f0804c3a66",
    "digest": "291d1fbcf3f9e9675244a0e9e31cbf1873913ae0df02be12fa0de1f03fa3d9b0",
    "observed": "A list-only child credential listed the test Sprite but could not execute a private command. Tests covered sanitized denial, no fallback, credential exclusion and required policy.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797640246.log": "36d3000a17bae7a8ec954ec476c4e202c136fb8b64ec953e1620e73f8bc6e33b",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-v2-(Sprite2Resume|IdleOwnerDuplicateResumeLateResponse)-2024831.txt": "f81e0ffa921ac15d5f3f4dc10f3f4ea2629d84823c4ef67da576b31426c823f7",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-lint-refactor.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-backend-1797640245.log": "098a3cf11e6c7973450cb3933edf56334454e9fc4d76eb6718c5c4b13d384a89"
    },
    "verdict": "pass",
    "resolution": "Verified against current inputs."
  },
  {
    "id": "large-upload",
    "attempt": 9,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "bdc14ccebff1cdf0e0e92e730e71e1dca8cf22df33df7b26fe98648ea56d2d57",
    "observed": "Managed controller and mock-agent uploads passed. The private relay handled independent connections and SDK cancellation.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-default-sdk.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-v1-command.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-ExplicitResume-2712900.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-2924533.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3055339.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-default-sdk.log": "3bbb64127512cc8aa6b4fab4f60717b4bfca8602b9f750a8a1edba28e8b9f904",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-v1-command.log": "21292608ddc028b1f25b137ab43be3d1fe6245de36048e497e635f38a14570e4",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-ExplicitResume-2712900.txt": "241ea458dee3fd69f894f0064dab70a9c5e83e9232432819eb15122990fa53b2",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-2924533.txt": "f3b9b3d33c4df95fd813750023c326b0eae72fcb55b756566bbd373f2039ef72",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3055339.txt": "47d18de4bff0e074dd815ea118db15206f6592b561cee8fde0b330c8b58ee240"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  },
  {
    "id": "mixed-backends",
    "attempt": 10,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "bdc14ccebff1cdf0e0e92e730e71e1dca8cf22df33df7b26fe98648ea56d2d57",
    "observed": "The pooled v1 SDK connection failed twice. With dedicated WebSockets, ExplicitResume recovered the retained v1 controller through its private proxy and checked the exact IDs, Git status and file round trip before and after v2 recovery. The v2 conversation and hashes survived both controller losses. The duplicate request kept one owner and one dispatch.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-default-sdk.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-v1-command.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-ExplicitResume-2712900.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-2924533.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3055339.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-default-sdk.log": "3bbb64127512cc8aa6b4fab4f60717b4bfca8602b9f750a8a1edba28e8b9f904",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-v1-command.log": "21292608ddc028b1f25b137ab43be3d1fe6245de36048e497e635f38a14570e4",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-ExplicitResume-2712900.txt": "241ea458dee3fd69f894f0064dab70a9c5e83e9232432819eb15122990fa53b2",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-2924533.txt": "f3b9b3d33c4df95fd813750023c326b0eae72fcb55b756566bbd373f2039ef72",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3055339.txt": "47d18de4bff0e074dd815ea118db15206f6592b561cee8fde0b330c8b58ee240"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  },
  {
    "id": "restricted-token",
    "attempt": 9,
    "revision": "a3301a9d5de01eee93e3a5a4c4568cebd2449b3e",
    "digest": "bdc14ccebff1cdf0e0e92e730e71e1dca8cf22df33df7b26fe98648ea56d2d57",
    "observed": "Listing succeeded and private execution was denied without fallback. The three v1 command paths now sanitize provider failures.",
    "evidence": [
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-default-sdk.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-v1-command.log",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-ExplicitResume-2712900.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-2924533.txt",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3055339.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-regression-race-1797647005.log": "fc2ccb36dc6323e6356df480f441b08ec9b7e116a2b7e610b18a48e5699e26a1",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3417487.txt": "89dacf6631033ada74473dfc116850d00d18d9d60b558d7a753ea2c107a8313f",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/ci-lifecycle-retry.log": "e4d45c73223e8443e7c42b6f5c96b6978d2806268b443c96d401fd0e5e3e4bbd",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-default-sdk.log": "3bbb64127512cc8aa6b4fab4f60717b4bfca8602b9f750a8a1edba28e8b9f904",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/red-v1-command.log": "21292608ddc028b1f25b137ab43be3d1fe6245de36048e497e635f38a14570e4",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-ExplicitResume-2712900.txt": "241ea458dee3fd69f894f0064dab70a9c5e83e9232432819eb15122990fa53b2",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-2924533.txt": "f3b9b3d33c4df95fd813750023c326b0eae72fcb55b756566bbd373f2039ef72",
      "~/.cache/kdev-control/runs/sprite-controller-recovery-20261217/live-mixed-.*-3055339.txt": "47d18de4bff0e074dd815ea118db15206f6592b561cee8fde0b330c8b58ee240"
    },
    "verdict": "pass",
    "resolution": "Verified on the integrated branch on 2026-12-19."
  }
]
```

Current-input refresh on 2026-12-18: the transport race suite, credential guard, current backend/helper builds, and scoped lint pass. The revised ExplicitResume source injects managed agentctl and host loss, verifies native identity and dirty-file hashes, and counts one distinct follow-up. The exact live command remains blocked before provider access. See the coverage audit for mixed-backend, list-only, compiler, and idle-owner gaps.

Current-input refresh on 2026-12-18: the lifecycle race suite, credential guard, backend/helper builds and scoped changed-Go lint pass. The exact tagged ExplicitResume command stops before provider access because the scoped token and disposable-org marker are unset. Coverage audit iteration 4 records that mixed v1/v2, list-only denial, live Go compiler/Make inheritance and idle journal-owner/double-Resume/late-response fixtures are not present in the live entrypoint. The refreshed transport race command uses the current input digest; prior attempts and the interrupted full-lint extra audit remain preserved. Final plan validation covered 7 work orders, docs validation covered 504 decisions and 2336 specifications, spec lint passed, git diff --check passed, and 41 changed Go files are gofmt-clean. Final plan validation covered 7 work orders, docs validation covered 504 decisions and 2336 specifications, spec lint passed, git diff --check passed, and 41 changed Go files are gofmt-clean.

Live verification on 2026-12-19. The new dedicated organization supports the Sprite 2 launch, file transfer, private relay and restricted credential checks. The harness supports separate organization credentials. The separate retained Sprite 1 fixture is still required by 02-transport.

The final refactor passed the focused race suite, tagged lint, the Linux backend build and both live Sprite 2 scenarios on 2026-12-19.

On 2026-12-19 the mixed run and full provider suite passed using separate credentials. See [preflight](preflight.md) for the failed pooled connection and the inventory check.
