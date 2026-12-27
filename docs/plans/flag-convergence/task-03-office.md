---
id: 03-office
title: Office session verdict settlement
status: done
wave: 3
depends_on: [02-routing]
plan: plan.md
requirements:
  - REQ-PLATFORM-CONVERGENCE-002
acceptance_criteria:
  - AC-PLATFORM-CONVERGENCE-002.2
system_design:
  - ../../specs/platform/system-design/flag-convergence.md
---

# Office session verdict settlement

## Summary and scope

Remove the verdict flag and disabled legacy branch. Update Office specs and tests. Leave non-Office scheduling and replacement policy intact.

Likely files under apps/backend and apps/web include internal/backendapp/main.go, internal/office/service/agent_error_session_verdict.go and its tests.
Retire the exact key and environment name across profiles.yaml, config, registry, typed web defaults, tests and docs. Keep override rows inert.

## Acceptance and risks

- AC-PLATFORM-CONVERGENCE-002.2 Inject successor, failed and cancelled sessions, a missed event, transient read failure and duplicate timeout. Verify persisted run ownership and count replacements independently.
- AC-PLATFORM-CONVERGENCE-002.2 Restart while pending and verify eventual settlement without duplicate dispatch. Disable Office and verify the global scheduler still runs.


## Verification

Run from the root after frozen install. Extend the named suites before changing behavior. Build the web and host fixtures with the managed runner before raw checks on a fresh checkout.

```sh
(cd apps/backend && go test -trimpath ./internal/office/service ./internal/backendapp -run 'AgentError|Verdict|Office|GlobalSchedul')
```

## Results

- Revision `1d1def0c9404` with a dirty working tree (implementation changes, no retries).
- Removed `features.officeAgentErrorSessionVerdict` from typed config, profiles, registry and wiring; exact key and environment name are in the retired identity set and old rows remain inert.
- The verdict guard is always installed by Office startup (`activateOfficeServices`) and the immediate-disabled branch is removed; disabled Office still runs the global scheduler unchanged.
- Reopened during review remediation for read-error and restart-pending convergence semantics; closed after the post-change checks below passed on the dirty working tree based on revision `1d1def0c9404`.
- Read errors at failure time now keep the run claimed and park the failure with the durable `agent_error.deferred` run-event marker for bounded retry; they no longer fail immediately or infer a successor. Claimed-run lookup errors while consuming a parked failure also keep the entry and reschedule.
- Startup reconciliation and late terminal session events act only on a current claimed run whose latest marker is `agent_error.deferred`; late terminal events without a genuine pending marker do not race the `AgentFailed` fallback. Reconciliation verifies persisted session state and current claimed-run ownership before applying the conditional failure transition, keeps successor claims, and parks session/claim read errors for bounded retry. A pending-marker read error now fails startup reconciliation so the next startup retries instead of abandoning the pending run; a test restores the event log and reconciles successfully without a new session event.
- Tests now cover failure-time session read errors recovering to both failure and successor verdicts, restart after failure-time read error, restart while still pending converging a missed failure verdict, restart late failure event settling once with duplicate-event idempotence, claim-read errors preserving pending, late failure events without pending not racing fallback, duplicate events racing the timeout dispatching at most once, and marker read failure followed by restore reconciliation with one replacement dispatch.
- CI review remediation: deferred marker writes use strict persistence with bounded retry and serialize with pending-entry consumption so superseded cannot be overtaken; `applyDeferredFailure` errors propagate through startup reconciliation and re-park in-process failures; startup reconciliation now runs after the workflow dispatcher is wired. Added deterministic marker-order, marker-retry (ordinary pending and session-read-error branches), startup-apply-error, and wiring-order tests.
- `go test -trimpath -count=1 ./internal/office/service ./internal/backendapp -run 'AgentError|Verdict|Office|GlobalSchedul'` passed; full `internal/office/service` and `internal/backendapp` suites passed (including pre-existing takeover, delayed state, confirmed failure, legacy disabled path removal, missed event and recheck error cases). Verdict: restart and read-error convergence demonstrated and guard enabled.
