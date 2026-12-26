---
id: "01-suspend-and-resume"
specification_version: 1
title: "Suspend and resume an adopted runtime binding"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002
acceptance_criteria:
  - AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.3
  - AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.4
  - AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.8
system_design:
  - ../../specs/platform/system-design/agent-runtime-availability.md
---

# Task 01: Suspend and resume an adopted runtime binding

## In scope

- The adopted monitor keeps checking after non-terminal evidence and stops only on terminal evidence.
- The runtime owner suspends and resumes a binding without changing its epoch or cancelling leases.
- Backend wiring keeps ownership renewal running while suspended.
- Lifecycle does not treat a suspended binding as a lost or retired runtime.
- The monitor and renewal prove ownership before sending the credential, and the monitor confirms the
  recorded process is alive before it reports the server healthy.

## Out of scope

Launched-server exit handling, probe timeouts, UI copy, and prompt retry behavior.

## Scenarios

```json
{
 "version": 1,
 "inputs": [
  "apps/backend/internal/agent/hostutility/manager.go",
  "apps/backend/internal/agent/hostutility/runtime_suspension_test.go",
  "apps/backend/internal/agent/runtime/agentctl/availability.go",
  "apps/backend/internal/agent/runtime/agentctl/endpoint_transport.go",
  "apps/backend/internal/agent/runtime/agentctl/runtime_guard.go",
  "apps/backend/internal/agent/runtime/agentctl/runtime_monitor.go",
  "apps/backend/internal/agent/runtime/agentctl/runtime_monitor_reconnect_test.go",
  "apps/backend/internal/agent/runtime/agentctl/runtime_monitor_test.go",
  "apps/backend/internal/agent/runtime/agentctl/runtime_ownership_proof.go",
  "apps/backend/internal/agent/runtime/agentctl/runtime_ownership_proof_test.go",
  "apps/backend/internal/agent/runtime/agentctl/runtime_suspend.go",
  "apps/backend/internal/agent/runtime/agentctl/runtime_suspend_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_standalone.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager.go",
  "apps/backend/internal/agent/runtime/lifecycle/runtime_replacement.go",
  "apps/backend/internal/agent/runtime/lifecycle/runtime_suspension_test.go",
  "apps/backend/internal/backendapp/agentctl.go",
  "apps/backend/internal/backendapp/agentctl_lifetime_test.go",
  "apps/backend/internal/backendapp/agentctl_reconnect_test.go",
  "apps/backend/internal/backendapp/agentctl_survival_test.go"
 ],
 "scenarios": [
  {
   "id": "reconnect-after-outage",
   "ac": [
    "AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.8"
   ],
   "owner": "01-suspend-and-resume",
   "setup": "adopted server behind a probe that stops answering",
   "action": "keep it silent past the retry window, then let it answer",
   "expected": "renewal continues and the same epoch becomes available again",
   "check": "focused Go tests, reconnect command under Verification",
   "surfaces": []
  },
  {
   "id": "refusals-and-shutdown",
   "ac": [
    "AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.3",
    "AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.8"
   ],
   "owner": "01-suspend-and-resume",
   "setup": "suspended adopted binding",
   "action": "present a foreign owner, rejected credential, changed identity or proven exit, or shut the backend down",
   "expected": "the binding is never restored, nothing unproven is killed, and the loops stop",
   "check": "focused Go tests, refusal command under Verification",
   "surfaces": []
  },
  {
   "id": "retired-and-sent-requests",
   "ac": [
    "AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.4"
   ],
   "owner": "01-suspend-and-resume",
   "setup": "runtime with a lease, a request in flight and an open stream",
   "action": "suspend, resume and retire the binding",
   "expected": "a sent request is delivered once and a retired binding cannot be resumed",
   "check": "focused Go tests, request command under Verification",
   "surfaces": []
  }
 ]
}
```

## Acceptance

AC-PLATFORM-AGENT-RUNTIME-AVAILABILITY-002.8, with regression tests for recovery after the retry window,
renewal during the outage, each terminal refusal, and shutdown while suspended.

## Verification

```bash
# reconnect-after-outage
(cd apps/backend && go test -trimpath -p 2 -race -count=1 -v ./internal/agent/runtime/agentctl ./internal/backendapp ./internal/agent/runtime/lifecycle ./internal/agent/hostutility -run 'ReconnectsAfterOutage|ReportsRecoveryAfterLongOutage|ProvesTheServer|ProvenControlClient|UnansweredChallenge|RuntimeSuspension|CreatedDuringSuspension|SurvivesRuntimeSuspension')
# refusals-and-shutdown
(cd apps/backend && go test -trimpath -p 2 -race -count=1 -v ./internal/agent/runtime/agentctl ./internal/backendapp -run 'NeverReconnects|ProvenExit|ExitIsNotMasked|ShutdownDuringOutage|EndsOnTerminalEvidence|StopsDuringOutage|DeathEvidence|EvidenceTerminal')
# retired-and-sent-requests
(cd apps/backend && go test -trimpath -p 2 -race -count=1 -v ./internal/agent/runtime/agentctl -run 'SuspendedRuntime|SuspensionDelivers|RetiredRuntime|OpenStreamSurvives|InterruptedBySuspension')
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
```

## Results

```json
[
 {
  "id": "reconnect-after-outage",
  "attempt": 1,
  "revision": "4f73e52c867+docs",
  "digest": "3bbf3d46b2a05d0265535fc1804d83de880b52c8b80769e582c2cfd9e7b46667",
  "observed": "Same epoch resumed after the outage and renewal continued; all four packages passed with -race",
  "evidence": [
   "~/.cache/kdev-control/runs/adopted-agentctl-reconnect/reconnect.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/adopted-agentctl-reconnect/reconnect.log": "4aed47b48087ed43922b4feb3dcec53d6019ac1cddfd56120d80b762c8ae982d"
  },
  "verdict": "pass"
 },
 {
  "id": "refusals-and-shutdown",
  "attempt": 1,
  "revision": "4f73e52c867+docs",
  "digest": "3bbf3d46b2a05d0265535fc1804d83de880b52c8b80769e582c2cfd9e7b46667",
  "observed": "Each refusal and proven exit retired the binding; shutdown during an outage stopped the loops",
  "evidence": [
   "~/.cache/kdev-control/runs/adopted-agentctl-reconnect/refusals.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/adopted-agentctl-reconnect/refusals.log": "7207e80e595017996041b5988b783501c769e463d1d2e7b7bb1b05d6594870b9"
  },
  "verdict": "pass"
 },
 {
  "id": "retired-and-sent-requests",
  "attempt": 1,
  "revision": "4f73e52c867+docs",
  "digest": "3bbf3d46b2a05d0265535fc1804d83de880b52c8b80769e582c2cfd9e7b46667",
  "observed": "Sent requests were delivered; a retired binding could not be suspended or resumed",
  "evidence": [
   "~/.cache/kdev-control/runs/adopted-agentctl-reconnect/requests.log"
  ],
  "sha256": {
   "~/.cache/kdev-control/runs/adopted-agentctl-reconnect/requests.log": "787083f58f3273903744d5b5180cfbb9b5d8002196a3d878db220640d1a44c9b"
  },
  "verdict": "pass"
 }
]
```

Red before the change: the monitor stopped probing after its retry budget, a changed process identity
reported `ownership_unverified`, ownership claims stopped after one attempt, and a suspended execution
was retired.

The full `lifecycle` and `backendapp` packages fail on the development host. The same 67 test and
subtest names fail on the unchanged base commit `f576f2dd257`.
