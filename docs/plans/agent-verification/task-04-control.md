---
id: "04-control"
title: "Exercise isolated journeys"
status: done
wave: 4
depends_on: ["03-readiness"]
plan: "plan.md"
requirements:
  - REQ-PLATFORM-AGENT-VERIFICATION-004
acceptance_criteria:
  - AC-PLATFORM-AGENT-VERIFICATION-004.1
  - AC-PLATFORM-AGENT-VERIFICATION-004.2
system_design:
  - ../../specs/platform/system-design/agent-verification.md
---

# Task 04 Exercise isolated journeys

## Summary

Build control-kandev with isolated start, doctor, synthetic setup, diagnostics and stop. Map all three pilot routes to real page objects, entry points, recovery and observed effects. Reuse browser controls.

## In scope

Exercise isolated journeys under the mapped design section, including the checks below.

## Out of scope

Product UI changes, external publication and unrelated suite expansion.

## Acceptance

- Exercise test_isolation and test_readiness with failed startup and unrelated processes. Run the managed cases then follow the map from a fresh isolated start, checking task readback, correlated stream and retained history. Record actual desktop and phone observations. Stop only the owned instance.
- Record observations and unresolved gaps alongside the command outcomes.

## Verification

```bash
node --test scripts/kdev-control.test.mjs
(cd apps/web && pnpm e2e:run --host tests/task/create-task.spec.ts tests/chat/composer-focus-after-send.spec.ts tests/session/pause-resume-recovery.spec.ts -- --trace on)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome tests/session/mobile-pause-resume-recovery.spec.ts -- --trace on)
node scripts/kdev-control.mjs start --isolated
node scripts/kdev-control.mjs doctor
# Exercise the three mapped journeys before teardown.
node scripts/kdev-control.mjs stop
python3 scripts/lint-harness-files.test.py
python3 .github/scripts/lint-harness-files.py --all
```

## Files likely touched

.agents/skills/control-kandev/, scripts/kdev-control.mjs, scripts/kdev-control.test.mjs, apps/web/e2e/pages/

## Dependencies

03-readiness

## Risks

A healthy process may lack an interactive workspace. Require usable state and bounded waits.

## Parallelism

Sequential.

## Inputs

[Design](../../specs/platform/system-design/agent-verification.md) and [implementation plan](plan.md).

## Results

Three control tests, 23 harness tests and harness lint passed. The host runner passed 22 desktop and 3 phone cases. Isolated start, doctor and stop passed after fixing binary discovery, socket replacement and process exit handling. See pilot observations below.

## Pilot observations

On the working tree based on 0e1d832901d5, the automatic runner began
cross-compilation. Stopped it and selected the host project explicitly.
The managed cases showed one linked session, a visible mock reply, focus
after consecutive sends and successful resumption. Phone queue state
survived reload and required explicit restart. Local Playwright traces
were inspected before the next run replaced them.

Desktop simplicity and visuals passed for the seeded creation flow.
Preselected repository and profile allowed direct submission. Start task
was the clear accent action beside Cancel. On the phone recovery screen
the composer remained reachable above navigation and the messages wrapped
inside the viewport. The synthetic /slow cancellation also displayed a
no-output warning suggesting a resend. This confusing feedback merits
separate investigation before extrapolating from a mock command to real
provider behavior. No product UI was modified.

Review verification ran `node --test scripts/kdev-control.test.mjs` (seven
passed) and the start, doctor and stop commands above. Sending SIGINT after
backend.pid appeared returned 130. The owned process, temporary home and
checkout state were gone. SIGTERM is covered by the launcher regression.
With PLAYWRIGHT_BROWSERS_PATH pointing to an empty location, startup failed
at readiness. The private run's startup.json retained a browser launch
diagnosis and service error indicators after teardown.
