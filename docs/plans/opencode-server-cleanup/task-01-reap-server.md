---
id: "01-reap-server"
specification_version: 1
title: "Reap the private OpenCode server"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENTCTL-INSTANCE-STOP-001
acceptance_criteria:
  - AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.11
  - AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12
system_design:
  - ../../specs/platform/system-design/agentctl-instance-stop.md
---

# Task 01: Reap the private OpenCode server

## Summary

Reproduce the detached server leak at the Linux process-manager boundary.
Make stop success depend on confirmed exit of each verified private server.

## In scope

- Use a test helper in a temporary directory with an ACP parent and a direct
  child running the same binary as `serve --stdio --port 0`. Use Setsid,
  readiness sockets and independent exit observation. The child should ignore
  EOF and TERM and keep stderr open. Register cleanup before assertions.
- In `stopAgentProcessLocked`, pin the server before closing the adapter,
  using the existing manager lock, generation and live agent identity.
  Follow the [private server design](../../specs/platform/system-design/agentctl-instance-stop.md#private-opencode-servers).
  Join bounded child cleanup with the existing group result. Close rejected
  and completed descriptors, including on partial failures.
- Retry in `finishStoppedProvider`. Guard `ProviderTerminationConfirmed`,
  start admission and prepared runtime release until pending ownership clears.
  Preserve normal group handling and provider-only workspace resources.
  Keep idle delivery streams reclaimable. Permit a matching replacement
  receipt to retry pending cleanup. Retry a stopping Sprite owner through
  the control API after the instance listener closes. Update the cleanup guide.

## Out of scope

No live task operations, host quota changes, new idle policy, generic
descendant killing, provider protocol changes or cross-restart discovery.
No user interface changes. Sprite Resume uses the existing owner-scoped
control call when the old instance is already stopping.

## Acceptance

1. A successful stop after stalled startup leaves neither the launcher nor
   its verified private server live. Normal child exit remains successful.
2. A concurrent session, a nonmatching helper and a reused identity receive
   no signal. Every captured target must resolve independently.
3. Failed or cancelled cleanup preserves the original pending target and
   blocks replacement. Retry completes once and a duplicate stop is harmless.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_journal.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations_test.go",
    "apps/backend/internal/agentctl/server/api/provider_retirement.go",
    "apps/backend/internal/agentctl/server/process/provider_protocol.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/provider_replacement.go",
    "apps/backend/internal/agentctl/server/process/managed_startup_evidence.go",
    "apps/backend/internal/agentctl/server/process/provider_stop.go",
    "apps/backend/internal/agentctl/server/process/provider_start.go",
    "apps/backend/internal/agentctl/server/process/acp_preview.go",
    "apps/backend/internal/agentctl/server/process/acp_preview_test.go",
    "apps/backend/internal/agentctl/server/process/manager_workspace_restart_test.go",
    "apps/backend/internal/agentctl/server/process/provider_replacement_test.go",
    "apps/backend/internal/agentctl/server/process/testmain_test.go",
    "apps/backend/internal/agentctl/server/process/agent_process_identity.go",
    "apps/backend/internal/agentctl/server/process/turn_process_group_inventory.go",
    "apps/backend/internal/agentctl/server/process/procattr_linux.go",
    "apps/backend/internal/agentctl/server/process/opencode_server_linux.go",
    "apps/backend/internal/agentctl/server/process/opencode_server_other.go",
    "apps/backend/internal/agentctl/server/process/opencode_server_linux_test.go",
    "apps/backend/internal/agentctl/server/process/manager_killgroup_test.go",
    "apps/backend/internal/agentctl/server/process/provider_protocol_test.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/instance/manager_shutdown_test.go",
    "apps/backend/internal/common/processidentity/processidentity_linux.go",
    "apps/backend/internal/agent/agents/opencode_acp.go",
    "apps/backend/internal/agentctl/PROCESS-CLEANUP.md",
    "docs/decisions/2026-12-26-opencode-server-ownership.md"
  ],
  "scenarios": [
    {
      "id": "isolate-owner", "owner": "01-reap-server",
      "ac": ["AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12"],
      "risk": "high", "cadence": "early",
      "setup": "Run two independent launchers with identical server arguments and an unrelated detached child. Supply stale birth, ambiguous parent, wrong provider and missing pidfd cases.",
      "action": "Stop only the selected generation and check each signal destination.",
      "expected": "Only the proven server can be signaled. Controls remain responsive and unavailable identity never permits numeric kill.",
      "check": "Linux TestOpenCodeServerOwnership with independent child liveness and signal records.",
      "surfaces": []
    },
    {
      "id": "retry-stop", "owner": "01-reap-server",
      "ac": ["AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12"],
      "setup": "Pin a server and force a signal failure or cancellation after the main group exits.",
      "action": "Check release and replacement guards, retry stop with a fresh context, then repeat.",
      "expected": "The first stop reports incomplete cleanup. Only the original target is retried. Confirmed exit releases handles once and permits replacement.",
      "check": "Linux TestOpenCodeServerRetry and existing instance port retention regression.",
      "surfaces": []
    },
    {
      "id": "stop-detached-server", "owner": "01-reap-server",
      "ac": ["AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.11", "AC-PLATFORM-AGENTCTL-INSTANCE-STOP-001.12"],
      "cadence": "focused",
      "setup": "Start a ready detached helper that stalls before session creation. Include a naturally exiting control and an independent workspace process.",
      "action": "Exercise StopForTeardown after failed startup and StopAgentProcess in separate cases. Check retirement during ACP fallback.",
      "expected": "On success both managed identities have exited and provider-only stop leaves workspace resources alive. No server remains across repeated cycles.",
      "check": "Linux TestOpenCodeServerStop using process exit evidence independent of manager state.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run on Linux with procfs and pidfds. Use a deterministic Go helper without
provider credentials or a system-wide limit change. Start with the first
command and retain the failing live-child assertion. Check isolation early
before integrating stop. The highest risk is signaling a second task with
the same binary and arguments. Require a live response from that control
after cleanup. Keep bounded output showing the observed exit, survivor,
pending and retry outcomes in the private run directory.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestOpenCodeServerStop$' ./internal/agentctl/server/process)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^TestOpenCodeServerOwnership$' ./internal/agentctl/server/process)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestOpenCodeServer(Stop|Ownership|Retry)|TestLegacyRestart|TestLegacyRestartReplacesLaunchScopedPluginLease|TestSessionShutdownPendingCleanup|TestProviderTerminationRequiresCompletedReaping|TestWaitForProcessExit_ReapsProcessGroupAfterLeaderExit|TestStopInstanceRetainsPortAfterProcessTeardownFailure)$' ./internal/agentctl/server/process ./internal/agentctl/server/instance)
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -run '^(TestOpenCodeServer(Stop|Ownership|Retry)|TestMCPProviderReplacementConcurrentWorkspaceStart)$' ./internal/agentctl/server/process)
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -run '^(TestProviderReplacementControlFencesConfigurationAndStop|TestMCPProviderReplacementRejectsNewProviderRequests|TestProviderReplacementRejectsStaleControlCatalog|TestRemoteContinuitySpritesReclaimsOnlyStoppedJournalOwner|TestSpriteJournalOwnerReclaimRequiresResumeAttempt)$' ./internal/agentctl/server/process ./internal/agentctl/server/api ./internal/agent/runtime/lifecycle)
make -C apps/backend build-agentctl
git diff --check
```

Record the lifecycle results against the three scenarios above. Provider
replacement and replay of stop use retry-stop. Concurrent ownership uses
isolate-owner. Both stop entry points use stop-detached-server. Pause,
message delivery and fresh-service recovery have no new durable state or
entry point here. Broader race and lint coverage lives in backend-tests.yml.
All required scenario evidence is local.

## Files likely touched

Under `apps/backend/internal/agentctl/server/process/` change `manager.go`,
`provider_stop.go`, `provider_start.go` and `acp_preview.go`.
Add `opencode_server_linux.go`,
`opencode_server_other.go` and `opencode_server_linux_test.go`.
Update `apps/backend/internal/agentctl/PROCESS-CLEANUP.md`.

## Dependencies

None.

## Risks

PID reuse, parent exit during inspection, a stale retry after replacement,
descriptor leaks, and multiplying the stop timeout by the number of children.
Verify the whole operation stays bounded and never wait for a worker that
requires the held manager lock.

## Parallelism

sequential

## Inputs

- [Instance stop requirement](../../specs/platform/requirements/agentctl-instance-stop.md)
  and [ownership decision](../../decisions/2026-12-26-opencode-server-ownership.md).
- Reuse the process fixtures in `manager_killgroup_test.go` and the pidfd
  validation pattern in `internal/common/processidentity/processidentity_linux.go`.

## Results

The Linux verification commands above passed on the unstaged candidate.
Before the fix, the first command left a live detached server after both
ordinary teardown and provider-only stop. The combined fixture also showed
that cancellation returned success. The preview retirement case reproduced
the leak independently before that stop path was changed. The same cases
passed after the fix, including the concurrent workspace start race check.

The isolated binary check used a private Go test overlay and a temporary
home. Injecting EMFILE into inotify_init1 with strace produced a live
server at the session deadline. The manager stopped it without a prompt.
No user task, workspace policy or host resource limit changed.

Review exposed incomplete retries after a temporary pidfd failure, during
replacement and through idle reclaim. The regressions failed before the
corrections and passed afterward. The negotiated fallback fixture checked
the original server at replacement launch. The race and build checks and
the isolated inotify failure reproduction also passed again.

```json
[
  {
    "id": "isolate-owner",
    "attempt": 1,
    "revision": "7a331d2f95940047d9a7c85586b31390d350bc59 + unstaged worktree",
    "digest": "838046ca51feb2d24f438ca40cc499b74ad5be942fe55d5a7919b1d18b4eccf6",
    "observed": "The matching detached server exited. An identical server under another launcher and a different port under the same launcher answered pings. Stale parent identity, missing pidfd and a different provider preserved the controls.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/ownership.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/ownership.log": "7d446bfbc8e0e02762d247e1005d2687b067ffdbe30455a1e83fca3cc971e864",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log": "ed94f152b47ef98fd0a8713fe82a4c91f487740d34720b98d73497834fd11ee9"
    },
    "verdict": "pass"
  },
  {
    "id": "retry-stop",
    "attempt": 1,
    "revision": "7a331d2f95940047d9a7c85586b31390d350bc59 + unstaged worktree",
    "digest": "838046ca51feb2d24f438ca40cc499b74ad5be942fe55d5a7919b1d18b4eccf6",
    "observed": "Cancelled stop reported incomplete cleanup after launcher exit. The server still answered and replacement and release were blocked. A fresh stop removed the server, a duplicate succeeded, and the instance retention regression passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/combined.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/combined.log": "1885c38f33931ecf7d10f7dd9b6bb4bf83ae68327082d2bed95876b35ae9b145",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log": "ed94f152b47ef98fd0a8713fe82a4c91f487740d34720b98d73497834fd11ee9"
    },
    "verdict": "pass"
  },
  {
    "id": "stop-detached-server",
    "attempt": 1,
    "revision": "7a331d2f95940047d9a7c85586b31390d350bc59 + unstaged worktree",
    "digest": "838046ca51feb2d24f438ca40cc499b74ad5be942fe55d5a7919b1d18b4eccf6",
    "observed": "Full teardown, provider-only stop and ACP fallback retirement left no live private server. A workspace terminal survived provider-only stop. Isolated OpenCode 2.3.2 hung at session creation under injected EMFILE and its detached server exited after StopForTeardown.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/stop.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/combined.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/build.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/diff.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/real-final.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/real-syscalls.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red-full.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red-preview.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/stop.log": "2b798a310c311116e60bef110553207bdfb8d5affce2755b1194cf5fb93a04ba",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/combined.log": "1885c38f33931ecf7d10f7dd9b6bb4bf83ae68327082d2bed95876b35ae9b145",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/race.log": "ed94f152b47ef98fd0a8713fe82a4c91f487740d34720b98d73497834fd11ee9",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/build.log": "aa85af1b1b52b0f7bc09cf08b280dd5c441ee1a848a3148241f5a4acdcd95a68",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/diff.log": "d01365ca96778761ef88ce996c1625320c928aeba2873d2f9f35759bb0532a77",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/real-final.log": "adb6093238f56b13cc3c83ca8998cb32478f85c940fc9f84245dda11cd51d647",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/real-syscalls.log": "fef4b975775889d8abc60173fe35a0bc43a030201ef47221ec94e573917321a6",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red.log": "5cf18ca8f22881bf6107baf139484ede80e8952665e5328f599eab392c1c2e3a",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red-full.log": "263ea8a7f0de996559540d0e021e461c18bc69adca8c185f5e92721494592db5",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red-preview.log": "4c449a3bbf888e6c85cc721a95f0af9d76eecc81f26ddb362f73d5966adae3c2"
    },
    "verdict": "pass"
  },
  {
    "id": "isolate-owner",
    "attempt": 2,
    "revision": "b910a70f5793d17e37a089696d15d8eb229730bf + unstaged worktree",
    "digest": "7647b244f86635ad2180f9a3c17a254f00b03897e1d6def8bd47d8ef287a520b",
    "observed": "A stale retained birth token left the control responsive after a new pidfd opened. The unrelated provider, sibling launch and same-launcher control also survived.",
    "resolution": "Check the original birth identity after reopening the pidfd. Close mismatches without signaling.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/ownership.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/ownership.log": "3fa6bc0a83fd94a6fbb101be64b019bc75db999799f37b7dc8089ec9c29df34b",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/race.log": "4f2226972e0085e686edfbb88636c236ae6a3f5f6ef11eb5a24331c04944967c"
    },
    "verdict": "pass"
  },
  {
    "id": "retry-stop",
    "attempt": 2,
    "revision": "b910a70f5793d17e37a089696d15d8eb229730bf + unstaged worktree",
    "digest": "7647b244f86635ad2180f9a3c17a254f00b03897e1d6def8bd47d8ef287a520b",
    "observed": "The initial interrupted cleanup blocked start and release. A new pidfd allowed retry. Stale replacement tuples were rejected. A matching tuple, idle stream reclaim and Sprite owner retry with the old listener closed passed.",
    "resolution": "Retry handle acquisition and allow pending cleanup through existing retirement and owner-scoped reclaim paths.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red2.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/combined.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/adjacent.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/red2.log": "67e4af8a1da8b69277aaba1063298ff1624b34c0e8f2867551fb69304f4753e2",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/combined.log": "0dfbe0c7097205aa044130f14b984b6e7d50173754d3b2dd3a8d22bbcdb82a67",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/adjacent.log": "b276ff15ce1e1d006898ddd89cf40c51da786f4244a1ebdb3b9ccbbfaa1485b4",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/race.log": "4f2226972e0085e686edfbb88636c236ae6a3f5f6ef11eb5a24331c04944967c"
    },
    "verdict": "pass"
  },
  {
    "id": "stop-detached-server",
    "attempt": 2,
    "revision": "b910a70f5793d17e37a089696d15d8eb229730bf + unstaged worktree",
    "digest": "7647b244f86635ad2180f9a3c17a254f00b03897e1d6def8bd47d8ef287a520b",
    "observed": "The preview server exited before the negotiated v1 replacement started. Both generations were stopped. Real OpenCode again stalled after inotify failure and the detached child exited on teardown.",
    "resolution": "Exercise the ACP negotiation and verify the preview PID at replacement launch. Recheck full teardown after the retry changes.",
    "evidence": [
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/fallback.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/stop.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/combined.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/race.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/build.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/diff.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/real-final.log",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/real-syscalls.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/fallback.log": "bdd009a795bcc630327bc925ea66df5d39edc1b844c20caab3a8d85adf00d395",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/stop.log": "24688091b62ba3c21ea93737c9e1a8c66d211bfe8bde2ce78518d416a3ea05e8",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/combined.log": "0dfbe0c7097205aa044130f14b984b6e7d50173754d3b2dd3a8d22bbcdb82a67",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/race.log": "4f2226972e0085e686edfbb88636c236ae6a3f5f6ef11eb5a24331c04944967c",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/build.log": "98255d5b662e2ef4db98fd49e2e363c1f10216c5c97fdd27ae6a8e1dcc3b53ab",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/diff.log": "d01365ca96778761ef88ce996c1625320c928aeba2873d2f9f35759bb0532a77",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/real-final.log": "dc1a61b763c13447a6df0c49a8c256646a7ff9a527f70e6d273c5328d968d0ad",
      "~/.cache/kdev-control/runs/opencode-cleanup-7a331d2f95-4a06ee1f/retry/real-syscalls.log": "58adda436e338cf6c640a92f339f56cb325fd2abeefa07df3878affb08ccddc0"
    },
    "verdict": "pass"
  }
]
```
