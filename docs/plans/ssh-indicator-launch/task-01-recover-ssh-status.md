---
id: "01-recover-ssh-status"
specification_version: 1
title: "Recover SSH status during launch"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-EXECUTORS-TASK-STATUS-001
acceptance_criteria:
  - AC-EXECUTORS-TASK-STATUS-001.1
  - AC-EXECUTORS-TASK-STATUS-001.2
  - AC-EXECUTORS-TASK-STATUS-001.3
  - AC-EXECUTORS-TASK-STATUS-001.4
  - AC-EXECUTORS-TASK-STATUS-001.5
  - AC-EXECUTORS-TASK-STATUS-001.6
system_design:
  - ../../specs/executors/system-design/task-status-indicators.md
---

# Task 01. Recover SSH status during launch

## Summary

An early status read can succeed before SSH runtime information exists.
Correct the cache and keep open disclosures accurate through startup and recovery.

## In scope

- Extend the existing status data type with the WebSocket session field
  `state`. Keep it distinct from `remote_state` and Kubernetes `session_state`.
  Apply the [SSH classification and retry limits](../../specs/executors/system-design/task-status-indicators.md#ssh-startup-and-recovery)
  only to live SSH reads. Use `isWebSocketRequestTimeoutError` for timeouts.
- Track the short retry budget per exact scope. Make `settled` accept a delay
  with the existing default. Keep the deadline through visibility changes.
  Join pending reads. Prevent stale settlement from moving a newer deadline.
- Keep the live read outcome separate from provider facts. Reuse
  `task:loadingStatus`, `task:unknown` and `task:remoteExecutorStatusUnavailable`.
  Deduplicate the failure message. Preserve prior facts during refresh.

## Out of scope

No new endpoint, store, component timer, translation key, user setting or
remote action. No change to session launch, resume or agent lifetime.

## Acceptance

1. A pending launch converges in place on the next checked result, with
   one retry sequence per visible scope. No false warning or healthy state.
2. Browser failures cannot invent a check time or imply lost SSH connectivity.
   A checked negative state remains visible. Success removes transient errors.
3. Hidden, unmounted, replaced and duplicate consumers respect existing
   boundaries. Confirmed results keep their 90-second refresh schedule.

## ASCII UI preview

[Full views](plan.md#ascii-ui-preview). UI-01, desktop hover or keyboard focus
(AC .1/.2/.3/.5/.6). UI-02, phone task picker tap (AC .4/.5/.6).

```text
UI-01   Task [SSH]        UI-02   Tasks behind drawer
        SSH Loopback              | SSH Loopback     [X] |
        Status  Loading...        | Status  Loading...   |
             -> running           |      -> running      |
        Last check  just now      | Last check  just now |

Read failure in either view
Status   Unknown
Error    Remote executor status is unavailable.
```

Arrows indicate replacement in place. Keep the anchor, fixed drawer header,
scrolling body and safe area. Reuse the current `TouchStatusDisclosure` and
the `mobile-menu-sheet.tsx` layout pattern. Labels and spacing are illustrative.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/hooks/domains/session/remote-executor-status-resource.ts",
    "apps/web/hooks/domains/session/remote-executor-status-refresh.ts",
    "apps/web/hooks/domains/session/use-remote-executor-status.ts",
    "apps/web/hooks/domains/session/remote-executor-status-resource.test.ts",
    "apps/web/hooks/domains/session/remote-executor-status-transport.test.ts",
    "apps/web/components/task/remote-cloud-tooltip.tsx",
    "apps/web/components/task/remote-executor-task-status-summary.tsx",
    "apps/web/components/task/remote-cloud-tooltip.test.tsx",
    "apps/web/components/task/remote-cloud-tooltip-primitives.test.tsx",
    "apps/web/components/task/task-item.tsx",
    "apps/web/components/kanban-card-content.tsx",
    "apps/web/lib/ws/request-error.ts",
    "apps/web/lib/executor-icons.ts",
    "apps/web/e2e/tests/settings/ssh-task-status.spec.ts",
    "apps/web/e2e/tests/settings/mobile-ssh-task-status.spec.ts",
    "apps/web/e2e/tests/settings/ssh-task-status-helpers.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/pages/session-page.ts",
    "apps/web/e2e/tests/settings/kubernetes-task-environment.spec.ts",
    "apps/web/e2e/tests/settings/mobile-kubernetes-task-environment.spec.ts",
    "apps/web/e2e/tests/settings/kubernetes-task-environment-helpers.ts",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/fixtures/backend.ts",
    "apps/web/e2e/helpers/ssh-managed-fixture.ts",
    "apps/web/e2e/helpers/api-client.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh.go"
  ],
  "scenarios": [
    {
      "id": "shared-read",
      "owner": "01-recover-ssh-status",
      "ac": ["AC-EXECUTORS-TASK-STATUS-001.1","AC-EXECUTORS-TASK-STATUS-001.2","AC-EXECUTORS-TASK-STATUS-001.5","AC-EXECUTORS-TASK-STATUS-001.6"],
      "risk": "high",
      "cadence": "early",
      "setup": "Use a fake clock and two subscribers for the same SSH session.",
      "action": "Join a pending read, return CREATED without a check, advance time and vary the next reply.",
      "expected": "One bounded sequence recovers or exhausts. Hidden, unsubscribed and obsolete scopes cannot trigger competing reads.",
      "check": "Focused Vitest resource and transport cases. Record call counts, schedule and snapshot fields.",
      "surfaces": []
    },
    {
      "id": "real-launch",
      "owner": "01-recover-ssh-status",
      "ac": ["AC-EXECUTORS-TASK-STATUS-001.1","AC-EXECUTORS-TASK-STATUS-001.2","AC-EXECUTORS-TASK-STATUS-001.3","AC-EXECUTORS-TASK-STATUS-001.4","AC-EXECUTORS-TASK-STATUS-001.5"],
      "prerequisites": ["Rusty", "rootless Podman", "OpenSSH", "Chromium"],
      "setup": "Use a private Kandev instance and real loopback SSH executor with the mock agent.",
      "action": "Start a task in the browser. Inspect the new row during launch and keep the disclosure open through the first runtime result.",
      "expected": "The same document updates to checked running status without a second gesture. Dismissal preserves selection and focus.",
      "check": "Run the Rusty procedure below. Correlate captures with session, SSH process and WebSocket evidence. Run the existing shared disclosure E2E checks.",
      "surfaces": ["desktop/launch","desktop/running","phone/drawer-pending","phone/drawer-running"]
    },
    {
      "id": "status-loss",
      "owner": "01-recover-ssh-status",
      "ac": ["AC-EXECUTORS-TASK-STATUS-001.3","AC-EXECUTORS-TASK-STATUS-001.4","AC-EXECUTORS-TASK-STATUS-001.6"],
      "verification_kind": "simulated",
      "setup": "After the normal run, use a separate active SSH task and a controlled status request.",
      "action": "Drop one outbound indicator request, allow recovery and separately supply a checked disconnect.",
      "expected": "Unknown and a safe error appear without a fabricated check. Automatic recovery clears them. Real negative status takes precedence over agent activity.",
      "check": "Use the fault procedure and the tooltip component tests. Keep simulated proof separate.",
      "surfaces": ["desktop/timeout","desktop/recovered","phone/timeout","phone/recovered"]
    }
  ]
}
```

## Verification

Run from the root on Rusty. Check for duplicate jobs first. Keep each job
inside its verified scope and hold the shared lock until all its work ends.
Use the same wrapper for retries. Stop if either limit differs.

```bash
set -e
ssh_indicator_check() {
  systemd-run --user --scope -p MemoryMax=4G -p MemorySwapMax=0 -- \
    flock "$XDG_RUNTIME_DIR/kandev-goal-heavy.lock" bash -ec '
      g=/sys/fs/cgroup$(cut -d: -f3 /proc/self/cgroup)
      test "$(cat "$g/memory.max")" = 4294967296
      test "$(cat "$g/memory.swap.max")" = 0
      export GOMAXPROCS=2 GOFLAGS=-p=1 GOMEMLIMIT=2GiB NODE_OPTIONS=--max-old-space-size=2560
      exec "$@"
    ' bash "$@"
}
ssh_indicator_check true
if ! python3 -c 'import yaml' 2>/dev/null; then
  yaml_dirs=(/nix/store/*-python3.13-pyyaml-*/lib/python3.13/site-packages)
  export PYTHONPATH="${yaml_dirs[0]}${PYTHONPATH:+:$PYTHONPATH}"
  python3 -c 'import yaml'
fi
(cd apps && ssh_indicator_check pnpm install --frozen-lockfile)
files=(hooks/domains/session/remote-executor-status-{resource,transport}.test.ts
       components/task/remote-cloud-tooltip{,-primitives}.test.tsx)
(cd apps/web && ssh_indicator_check pnpm exec vitest run "${files[@]}")
(cd apps/web && ssh_indicator_check pnpm exec oxlint -c oxlint.config.mjs --deny-warnings \
  hooks/domains/session/remote-executor-status-{resource,refresh}.ts \
  components/task/{remote-cloud-tooltip,remote-executor-task-status-summary}.tsx "${files[@]}")
(cd apps/web && ssh_indicator_check pnpm run i18n:check)
ssh_indicator_check scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project chromium tests/settings/kubernetes-task-environment.spec.ts -- --retries=0
ssh_indicator_check scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --project mobile-chrome tests/settings/mobile-kubernetes-task-environment.spec.ts -- --retries=0
ssh_indicator_check python3 scripts/list-docs.py validate
ssh_indicator_check python3 scripts/lint-spec-files.py --all
git diff --check
```

**Shared read.** Run the Vitest line first with the regression and unchanged
production code. In “rechecks an incomplete SSH launch shared by two consumers”
expect a second read at 1,500 ms. The current cache should leave only one.
Record the actual failure. Test the final unsubscribe during an in-flight read,
one subscriber leaving, visibility restoration, budget exhaustion, a session
switch with late completion and the return to normal cadence. In “distinguishes
an SSH timeout from a checked failure” use a real `WebSocketRequestTimeoutError`.
Cover repeated timeout, offline transport, and checked `disconnected` with
`is_agent_running: true`. Assert no raw diagnostic or synthetic check time.
Run the combined checks on stable inputs.

**Managed SSH regression.** Run each managed command above with
`ssh-task-status.spec.ts` in place of `kubernetes-task-environment.spec.ts`,
retaining the mobile prefix. Use the same candidate bundle. The helper uses
an unselected SSH task and simulates its status replies. Expect loading,
one timeout, then a checked result, with no second gesture. Keep this
separate from the real launch. Check the browser error payload and the
in-flight retry in the focused tests.

**Real launch.** Run the following isolated Playwright procedure inside
`ssh_indicator_check bash --noprofile --norc` with the candidate build. Keep
the lock until teardown. Use private temporary scripts for this local
Podman reproduction. The standard Docker fixture does not set the requested
container limits. Record the exact local invocation and inputs in Results.

1. Use a disposable home, database, repository, free loopback ports and key
   pair. Reuse matching binaries. If missing, run
   `make -C apps/backend build-kandev build-agentctl build-agentctl-linux build-mock-agent-linux`
   inside the locked scope. Install the Linux mock agent as `mock-agent` on the target.
   Start only the SSH target with rootless `podman run --memory=4g --memory-swap=4g -p 127.0.0.1::22`.
   Verify `memory.max` and `memory.swap.max` inside the container before setup.
   Use key-only sshd, SFTP, forwarding and an in-container Git origin.
2. Use the isolated E2E backend with Office disabled and the candidate SPA.
   Use `createTestedSSHRoute`, `sshBinding` and `ApiClient` to configure the
   actual SSH profile. Start observation before the first navigation. Create
   a regular task from New Task with a 30-second mock turn. Run normally first.
3. Hover the new sidebar glyph immediately. Keep it open. Record the document
   time origin, exact task and session IDs, status replies, SSH session port,
   remote processes, agent reply and visible status. Check keyboard focus and
   Escape. Repeat on the Pixel 5 layout via Tasks and the status drawer.
   Confirm no selection change, clipping or horizontal overflow. If startup
   is too fast, use a separate slow prepare hook to observe the pending state.
   Label this controlled timing separately. A healthy first reply alone cannot
   prove recovery from an incomplete one.
4. **Status loss.** On each viewport intercept only one outgoing
   `task.session.status` read for the test indicator. Keep the agent running.
   Observe the ten-second timeout and automatic recovery without another
   gesture. Verify a separate explicit negative result in the component tests.
   Do not treat this simulation as evidence of a natural timeout.
5. Inspect each capture against UI-01 and UI-02. Record separate simplicity
   and visual quality judgments, environment, commands, timing and evidence
   hashes. Remove only the owned browser, backend, container and credentials.
   Confirm live services remain active.

## Files likely touched

Under `apps/web/hooks/domains/session/`, change the resource, refresh scheduler
and resource and transport tests listed in Scenarios. Under
`apps/web/components/task/`, change the tooltip, status summary and tooltip
tests. Retain the existing layout. Update scenario inputs if the scope changes.

## Dependencies

None. All scenarios block implementation completion.

## Risks

The highest risk is a test that hides stale status by hovering again.
Capture the continuous disclosure and request sequence. Verify the non-SSH
schedule and explicit backend errors independently.

## Parallelism

sequential

## Inputs

[Requirement](../../specs/executors/requirements/task-status-indicators.md),
[design](../../specs/executors/system-design/task-status-indicators.md),
[baseline and proposed views](plan.md). The real baseline used Rusty and
commit `53e9dccbfb7f`. It cannot verify the candidate.

## Results

The baseline failed six focused assertions. The first revision passed 46
focused tests, changed-file lint and localization checks. The two managed
Kubernetes journeys passed with retries disabled. They check shared UI
behavior only.

Review exposed two further failures. A response containing a session lookup
error was cached as a success. The next request also cleared the browser
error too early. Both regression checks failed before correction. All 47
focused tests now pass. Both managed SSH tests passed with retries disabled,
including automatic recovery in an unselected task row. The desktop test
checks the visible tooltip instead of its hidden accessibility copy.

The combined Vite build reached the 4 GiB cap. For local checks, build each
browser worker separately with Vite and pass its URL to the main Vite build.
Use the same E2E flags and run both managed commands with `--no-build`
in place of `--reuse-build`. Clear inherited KANDEV_ and AGENTCTL_ variables and set
KANDEV_SERVER_HOST to 127.0.0.1. The first managed attempt lacked the
plugin fixture. After packaging it, a readiness check failed because the
runner inherited a non-loopback bind address. Both passed in isolation.

On Rusty, run `ssh_indicator_check bash "$D/normal.sh"` first, then
`ssh_indicator_check bash "$D/real.sh"` with
`D=$PWD/.tmp/ssh-fix` exported. The private runner uses the procedure above,
the host E2E backend and a local Node 24 Bookworm container with key-only OpenSSH.
The backend binds to loopback. The target has a separate 4 GiB limit and
zero swap. The remote mock agent runs a 30-second turn. Chromium uses a
1450 by 890 desktop and an emulated Pixel 5. The timeout case suppresses
one status request on each page. The agent and SSH transport remain live.
The first desktop run caught a normal pending launch. The initial phone
locator matched a hidden row. The next run scoped it to the Tasks dialog.
For the paired startup captures only, a one-time 1.8 s delay in the target
SSH startup script kept the initial state visible. No status reply was edited.
On a later observation after recovery, the desktop tooltip closed when
the other task finished. The badge stayed green. The phone drawer stayed
open. Both views had already shown the recovered status without input.

```json
[
  {
    "id": "shared-read",
    "attempt": 1,
    "revision": "9b74a86d9703 with the candidate changes identified by the digest",
    "digest": "b634a99e596cbb6b86ea3b5a3e9cb64de94873d8ef7c9a2385d15e993eb6d884",
    "observed": "The original reader failed six assertions. The candidate passed 46 tests. Two listeners shared one pending read. The first retry ran at 1,500 ms. Three retries exhausted the startup budget. A check restored the 90-second interval. Leaving, hiding and switching scopes did not start competing reads.",
    "evidence": [
      ".tmp/ssh-fix/red",
      ".tmp/ssh-fix/green",
      ".tmp/ssh-fix/lint",
      ".tmp/ssh-fix/i18n"
    ],
    "verdict": "pass",
    "sha256": {
      ".tmp/ssh-fix/red": "0b9fd433583a16e63bd09e7ed168ad9bfd6976d23204a7ff994a89193bbdbbed",
      ".tmp/ssh-fix/green": "e0166d22f538794019918dfc725a6e200adbbc877fa88836026220ebbb7d38af",
      ".tmp/ssh-fix/lint": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      ".tmp/ssh-fix/i18n": "ae2d458214083ac635b1538887861b9b903da4739b6cbf7c34891387f0725f74"
    }
  },
  {
    "id": "real-launch",
    "attempt": 1,
    "revision": "9b74a86d9703 with the candidate changes identified by the digest",
    "digest": "b634a99e596cbb6b86ea3b5a3e9cb64de94873d8ef7c9a2385d15e993eb6d884",
    "observed": "On a normal launch, CREATED preceded STARTING on port 41001. The open tooltip changed from loading to running without another hover. The mock agent returned SSH finished and entered WAITING_FOR_INPUT. With a one-time 1.8 s startup delay on the SSH target, both desktop and phone showed loading until runtime checks arrived. Document origins did not change.",
    "evidence": [
      ".tmp/ssh-fix/hidden-row",
      ".tmp/ssh-fix/timeout-log",
      ".tmp/ssh-fix/timeline",
      ".tmp/ssh-fix/desktop",
      ".tmp/ssh-fix/mobile",
      ".tmp/ssh-fix/real.sh",
      ".tmp/ssh-fix/browser.ts",
      ".tmp/ssh-fix/split.mjs"
    ],
    "verdict": "pass",
    "review": {
      "desktop/launch": {
        "capture": ".tmp/ssh-fix/desktop-launch.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single hover exposed startup.",
        "visual_verdict": "pass",
        "visual": "Muted text fits the anchored tooltip. There is no premature warning."
      },
      "desktop/running": {
        "capture": ".tmp/ssh-fix/desktop-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open tooltip updated without a second hover. Escape dismissed the keyboard view.",
        "visual_verdict": "pass",
        "visual": "The check and timestamp line up below the host name."
      },
      "phone/drawer-pending": {
        "capture": ".tmp/ssh-fix/phone-drawer-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap opened the drawer over the task list.",
        "visual_verdict": "pass",
        "visual": "The loading row and close button are visible above the safe area."
      },
      "phone/drawer-running": {
        "capture": ".tmp/ssh-fix/phone-drawer-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "Status changed in place. Close returned focus and kept the selected task.",
        "visual_verdict": "pass",
        "visual": "The extra check row fits without horizontal scrolling or obscuring Close."
      }
    },
    "sha256": {
      ".tmp/ssh-fix/hidden-row": "d6fe1c34bbac6d5f449acf9e2c2253120e114eb0546b947c119feba003f7c938",
      ".tmp/ssh-fix/timeout-log": "1bbe293dfe927e0b7d7b7b793346477169d64afa128aab9b851928f4aa42666a",
      ".tmp/ssh-fix/timeline": "73e77f29dc971a7456fe76fc14adc8920ba82529379cab166a74c1ac299fec59",
      ".tmp/ssh-fix/desktop": "c87bfbbe32a77d2513c042239dc78f43b623164a59839cfe651d6d495bee9179",
      ".tmp/ssh-fix/mobile": "b238521b7f782ad60b2b7e99ccbaa173407ad8c05b3c02cdc3ed07d3a120832f",
      ".tmp/ssh-fix/real.sh": "ba525146d48c6fe45312097d1cc8d4b370b2159d5e20ab21ed97a57ba8af4641",
      ".tmp/ssh-fix/browser.ts": "52d29c082e81b03f5e2991189de3a5ac4996bdcbbd48a0c8dce6b26a7fd231f9",
      ".tmp/ssh-fix/split.mjs": "2f732f879319d7bb68c0e39996192b6cf70d88facd5039c5643305a47d62594d",
      ".tmp/ssh-fix/desktop-launch.png": "0584c29dc3089ca46a91544b132b9d7262652f59f7ff9449d91bb1bc30865c1a",
      ".tmp/ssh-fix/desktop-running.png": "35f7bc012f243438c0831ba507ac8cfe9d480f49754b6970766ae34dd55413fa",
      ".tmp/ssh-fix/phone-drawer-pending.png": "9392595708c18aa5d35ef8254218ca7d0270bc175fe290f8e3439340e77ec361",
      ".tmp/ssh-fix/phone-drawer-running.png": "7ee4f01bfd077d3fb405dcd6a5a608bc8119c22afd8cdd4827f781ee3e991cd9"
    }
  },
  {
    "id": "status-loss",
    "attempt": 1,
    "revision": "9b74a86d9703 with the candidate changes identified by the digest",
    "digest": "b634a99e596cbb6b86ea3b5a3e9cb64de94873d8ef7c9a2385d15e993eb6d884",
    "observed": "One outgoing status read per browser was suppressed for the second task. After ten seconds each view showed Unknown and a single error without a check time. The automatic retry restored the checked state. This was simulated. Separate component tests showed checked disconnects and agentctl-down with agent activity.",
    "evidence": [
      ".tmp/ssh-fix/timeout-log",
      ".tmp/ssh-fix/green",
      ".tmp/ssh-fix/normal.sh",
      ".tmp/ssh-fix/timeout.ts"
    ],
    "verdict": "pass",
    "review": {
      "desktop/timeout": {
        "capture": ".tmp/ssh-fix/desktop-timeout.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single error explains the unknown status.",
        "visual_verdict": "pass",
        "visual": "The error wraps in two lines below Unknown. The sidebar glyph stays neutral."
      },
      "desktop/recovered": {
        "capture": ".tmp/ssh-fix/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery required no further hover.",
        "visual_verdict": "pass",
        "visual": "The error disappears. The green check and real check time fit the tooltip."
      },
      "phone/timeout": {
        "capture": ".tmp/ssh-fix/phone-timeout.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failure is visible without scrolling.",
        "visual_verdict": "pass",
        "visual": "The message fits on two lines and the close button remains clear."
      },
      "phone/recovered": {
        "capture": ".tmp/ssh-fix/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "No second tap was needed.",
        "visual_verdict": "pass",
        "visual": "The two rows fit below the header without clipping."
      }
    },
    "sha256": {
      ".tmp/ssh-fix/timeout-log": "1bbe293dfe927e0b7d7b7b793346477169d64afa128aab9b851928f4aa42666a",
      ".tmp/ssh-fix/green": "e0166d22f538794019918dfc725a6e200adbbc877fa88836026220ebbb7d38af",
      ".tmp/ssh-fix/normal.sh": "848bb6c89458c640f40768890cb6070b337de8e1832be2950341e901f7be0188",
      ".tmp/ssh-fix/timeout.ts": "05783d563095bec8e7e5cf9452373d5c571f665b8a5014c6e7c7aab7ad358e61",
      ".tmp/ssh-fix/desktop-timeout.png": "8827aec02363ce419d7b9b6d362738bc3895cdad40e19c82bd85d9962c58e879",
      ".tmp/ssh-fix/desktop-recovered.png": "cffa5a29f43f5db6b738f1de91d219bb98133a8267ae67b14791dba2c5bce62f",
      ".tmp/ssh-fix/phone-timeout.png": "3dd30722f66b58d4ef4983e8871f24799477c82257d499b512b3ed1161492086",
      ".tmp/ssh-fix/phone-recovered.png": "7e3b144decd4baab91e510514b594c020c7783849c6ef964cad9046bdf68102f"
    }
  },
  {
    "id": "shared-read",
    "attempt": 2,
    "revision": "7340702c6716 with the candidate changes identified by the digest",
    "digest": "d8bad3379088069dcdcebc9c53c373e1759c6e8ce35e2bf85884106d53bacaf5",
    "observed": "The original reader failed six assertions. The candidate passed 47 tests, including two new failures reproduced on the first revision. Two listeners shared one pending read. The first retry ran at 1,500 ms. Three retries exhausted the startup budget. A check restored the 90-second interval. Leaving, hiding and switching scopes did not start competing reads.",
    "evidence": [
      ".tmp/ssh-fix/red2",
      ".tmp/ssh-fix/green",
      ".tmp/ssh-fix/lint",
      ".tmp/ssh-fix/i18n"
    ],
    "verdict": "pass",
    "resolution": "Kept read errors through retries and classified session lookup failures.",
    "sha256": {
      ".tmp/ssh-fix/red2": "f73da51112c12e86af4ab331556816759e9629312fa89ac30243bbcb3aff00d6",
      ".tmp/ssh-fix/green": "9cb3aa966ad60943f0e0035cebdf2aca8f7f3d2beaac4c77fb8aef1d75e7956f",
      ".tmp/ssh-fix/lint": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      ".tmp/ssh-fix/i18n": "ae2d458214083ac635b1538887861b9b903da4739b6cbf7c34891387f0725f74"
    }
  },
  {
    "id": "real-launch",
    "attempt": 2,
    "revision": "7340702c6716 with the candidate changes identified by the digest",
    "digest": "d8bad3379088069dcdcebc9c53c373e1759c6e8ce35e2bf85884106d53bacaf5",
    "observed": "On a normal launch, CREATED preceded STARTING on port 41001. The first tooltip already showed checked running while the agent started. The mock agent returned SSH finished and entered WAITING_FOR_INPUT. With a one-time 1.8 s startup delay on the SSH target, both desktop and phone showed loading until runtime checks arrived. Document origins did not change.",
    "evidence": [
      ".tmp/ssh-fix/hidden-row",
      ".tmp/ssh-fix/timeout-log",
      ".tmp/ssh-fix/timeline",
      ".tmp/ssh-fix/desktop",
      ".tmp/ssh-fix/mobile",
      ".tmp/ssh-fix/real.sh",
      ".tmp/ssh-fix/browser.ts",
      ".tmp/ssh-fix/split.mjs"
    ],
    "verdict": "pass",
    "resolution": "Repeated the isolated launch and verified the open tooltip and drawer after the review changes.",
    "review": {
      "desktop/launch": {
        "capture": ".tmp/ssh-fix/desktop-launch.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single hover exposed startup.",
        "visual_verdict": "pass",
        "visual": "Muted text fits the anchored tooltip. There is no premature warning."
      },
      "desktop/running": {
        "capture": ".tmp/ssh-fix/desktop-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "The open tooltip updated without a second hover. Escape dismissed the keyboard view.",
        "visual_verdict": "pass",
        "visual": "The check and timestamp line up below the host name."
      },
      "phone/drawer-pending": {
        "capture": ".tmp/ssh-fix/phone-drawer-pending.png",
        "simplicity_verdict": "pass",
        "simplicity": "One tap opened the drawer over the task list.",
        "visual_verdict": "pass",
        "visual": "The loading row and close button are visible above the safe area."
      },
      "phone/drawer-running": {
        "capture": ".tmp/ssh-fix/phone-drawer-running.png",
        "simplicity_verdict": "pass",
        "simplicity": "Status changed in place. Close returned focus and kept the selected task.",
        "visual_verdict": "pass",
        "visual": "The extra check row fits without horizontal scrolling or obscuring Close."
      }
    },
    "sha256": {
      ".tmp/ssh-fix/hidden-row": "d6fe1c34bbac6d5f449acf9e2c2253120e114eb0546b947c119feba003f7c938",
      ".tmp/ssh-fix/timeout-log": "00a5bf2ce49d1f5a242833a78c575c3499de5bab389b94654d1f91a833ea6ee5",
      ".tmp/ssh-fix/timeline": "7f25ed39a539cd2182ba7fdd2d37747c21a90852292b12d6e9d5f372e2e35f34",
      ".tmp/ssh-fix/desktop": "09e9dbb1ef226486a509be64c76f07490f3df906c43c8fd7eb6fd719a6612e01",
      ".tmp/ssh-fix/mobile": "d327acacea174b4461fed2b8035371b4156d02dc5ff17ef2c0aba1e2c2b0de6a",
      ".tmp/ssh-fix/real.sh": "ba525146d48c6fe45312097d1cc8d4b370b2159d5e20ab21ed97a57ba8af4641",
      ".tmp/ssh-fix/browser.ts": "52d29c082e81b03f5e2991189de3a5ac4996bdcbbd48a0c8dce6b26a7fd231f9",
      ".tmp/ssh-fix/split.mjs": "2f732f879319d7bb68c0e39996192b6cf70d88facd5039c5643305a47d62594d",
      ".tmp/ssh-fix/desktop-launch.png": "26cf5cffa520214ae7aaa3e6a0c1148f6e628d3195e9c6fc71ab9c19a8ae3dd6",
      ".tmp/ssh-fix/desktop-running.png": "df233fbe38aa9073de8d81701d2ddcf8bdafb0aaa4fadb379abc2f1d81620aac",
      ".tmp/ssh-fix/phone-drawer-pending.png": "a4951a264dd92bb285264163f5a7b453b268a8f18543b899697a6cd4331af01b",
      ".tmp/ssh-fix/phone-drawer-running.png": "ca70cefad39055a1b96391402c7c4acb14941bce4af51598f74a80a98fe89501"
    }
  },
  {
    "id": "status-loss",
    "attempt": 2,
    "revision": "7340702c6716 with the candidate changes identified by the digest",
    "digest": "d8bad3379088069dcdcebc9c53c373e1759c6e8ce35e2bf85884106d53bacaf5",
    "observed": "One outgoing status read per browser was suppressed for the second task. After ten seconds each view showed Unknown and a single error without a check time. The automatic retry restored the checked state. This was simulated. Separate component tests showed checked disconnects and agentctl-down with agent activity.",
    "evidence": [
      ".tmp/ssh-fix/after-blur",
      ".tmp/ssh-fix/timeout-log",
      ".tmp/ssh-fix/green",
      ".tmp/ssh-fix/normal.sh",
      ".tmp/ssh-fix/timeout.ts",
      ".tmp/ssh-fix/ssh-desktop",
      ".tmp/ssh-fix/ssh-mobile",
      ".tmp/ssh-fix/lint-e"
    ],
    "verdict": "pass",
    "resolution": "Added managed desktop and phone regression tests and repeated the simulated loss on a live SSH task.",
    "review": {
      "desktop/timeout": {
        "capture": ".tmp/ssh-fix/desktop-timeout.png",
        "simplicity_verdict": "pass",
        "simplicity": "A single error explains the unknown status.",
        "visual_verdict": "pass",
        "visual": "The error wraps in two lines below Unknown. The sidebar glyph stays neutral."
      },
      "desktop/recovered": {
        "capture": ".tmp/ssh-fix/desktop-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Recovery required no further hover.",
        "visual_verdict": "pass",
        "visual": "The error disappears. The green check and real check time fit the tooltip."
      },
      "phone/timeout": {
        "capture": ".tmp/ssh-fix/phone-timeout.png",
        "simplicity_verdict": "pass",
        "simplicity": "The failure is visible without scrolling.",
        "visual_verdict": "pass",
        "visual": "The message fits on two lines and the close button remains clear."
      },
      "phone/recovered": {
        "capture": ".tmp/ssh-fix/phone-recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "No second tap was needed.",
        "visual_verdict": "pass",
        "visual": "The two rows fit below the header without clipping."
      }
    },
    "sha256": {
      ".tmp/ssh-fix/after-blur": "ea7299eab14682a269100bf54a90af397a1bd566b62b803a2bdbacd5067c103e",
      ".tmp/ssh-fix/timeout-log": "00a5bf2ce49d1f5a242833a78c575c3499de5bab389b94654d1f91a833ea6ee5",
      ".tmp/ssh-fix/green": "9cb3aa966ad60943f0e0035cebdf2aca8f7f3d2beaac4c77fb8aef1d75e7956f",
      ".tmp/ssh-fix/normal.sh": "84f78ed3323e209a86bd6aef8e3da8dc9bf36303fd6f9e1f1a0c994596ee93d4",
      ".tmp/ssh-fix/timeout.ts": "49514ec40e0764861ab665853cda09e441b20b95f0734e0f5c83fb50f557b36b",
      ".tmp/ssh-fix/ssh-desktop": "19da2ae265cbcd58bb363c9d6a171eb223f9839749ff86f96f1e81044b9a795d",
      ".tmp/ssh-fix/ssh-mobile": "1b0036be036a1f24f9e98377c8fba5238fd3b8b363513634af3114b0faeccf14",
      ".tmp/ssh-fix/lint-e": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      ".tmp/ssh-fix/desktop-timeout.png": "3f4d8ad268254805ac0fb4d614e09779b7eec44a72f6fb6edd8fa0b1675dba61",
      ".tmp/ssh-fix/desktop-recovered.png": "1c675293c3fefec1002d5220cc60e685c23b255849542a5a21e8d2ff933a05eb",
      ".tmp/ssh-fix/phone-timeout.png": "c82dd2cd56a8f5c935c0084d9ea7af1d3cd94c6274d1a900c08e55c9fc6fbc7e",
      ".tmp/ssh-fix/phone-recovered.png": "a433e2976e397e36c5748f25108f5f48a55a489fbb5ea5c30eb7d38ca1e5aa3a"
    }
  }
]
```
