---
id: "02-launch-acceptance"
specification_version: 1
title: "Return on launch acceptance"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002
acceptance_criteria:
  - AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.1
  - AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.2
  - AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.3
  - AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.4
  - AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.5
system_design:
  - ../../specs/ui/system-design/agent-launch-prompt-composer.md
---

# Task 02: Return on launch acceptance

## Summary

Add opt-in acceptance to `session.launch` and use it from the New Agent and
handoff form for non-passthrough profiles. The dialog closes on acceptance, and
the session tab shows the prompt, progress, and any later failure. Passthrough
profiles retain synchronous launch.

## In scope

- `return_on_accept`, the acceptance callback, and the tracked worker.
- Prompt preview for opted-in starts.
- Durable accepted-launch ownership and restart recovery before an executor is recorded.
- The web request type, start-request builder, and submit hook.
- Recovery guards for a session whose accepted launch is pending.
- Closing the phone sessions sheet after an accepted launch.
- The New Agent steps in `docs/public/sessions-and-review.md`.

## Out of scope

- Other launch callers, preparation speed, and dialog layout.

## Acceptance

- With agent launch blocked, the response returns the created session.
- Early errors keep the draft; late errors appear in the session with its prompt.
- After restart, an accepted launch without an executor record becomes failed and keeps its prompt; a recorded executor follows normal recovery.
- Client disconnect does not cancel the worker; service stop cancels and joins it.

## ASCII UI preview

UI-01 excerpt (AC 002.1, 002.2); see the [full preview](plan.md#ascii-ui-preview).

```text
[1 Opus] [2 Luna *] [+]
           check the plan/specs
v Preparing environment
  .. Approve server: kandev
```

## Scenarios

```json
{"version":1,"inputs":["apps/backend/internal/orchestrator/session_launch.go","apps/backend/internal/orchestrator/session_launch_accept.go","apps/backend/internal/orchestrator/session_launch_accept_test.go","apps/backend/internal/orchestrator/task_operations.go","apps/backend/internal/task/models/models.go","apps/backend/internal/orchestrator/service.go","apps/backend/internal/orchestrator/handlers/handlers.go","apps/backend/internal/agent/runtime/lifecycle/manager.go","apps/backend/internal/agent/runtime/lifecycle/manager_execution.go","apps/backend/internal/agent/runtime/lifecycle/manager_execution_passthrough_test.go","apps/backend/internal/backendapp/main.go","apps/web/lib/services/session-launch-service.ts","apps/web/lib/services/session-launch-helpers.ts","apps/web/components/task/new-session-dialog.tsx","apps/web/components/task/mobile/mobile-sessions-section.tsx","apps/web/components/task/new-session-form-actions.ts","apps/web/components/task/new-session-form-actions.test.ts","apps/web/e2e/tests/session/new-session-acceptance-helpers.ts","apps/web/e2e/tests/session/new-session-dialog.spec.ts","apps/web/e2e/tests/session/mobile-new-session-dialog.spec.ts","docs/public/sessions-and-review.md","docs/specs/ui/requirements/agent-launch-prompt-composer.md","docs/specs/ui/system-design/agent-launch-prompt-composer.md"],"scenarios":[{"id":"accept-before-launch","ac":["AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.1","AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.5"],"owner":"02-launch-acceptance","setup":"agent launch blocked on a channel","action":"submit an opted-in start, then release or stop the service","expected":"one created session returns while blocked and the worker finishes or is joined on stop","check":"focused orchestrator race test","surfaces":[]},{"id":"restart-before-executor","ac":["AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.4"],"owner":"02-launch-acceptance","setup":"an accepted CREATED session with its durable pending marker and prompt preview but no executor record","action":"reconcile the session after backend restart","expected":"the session becomes FAILED and keeps the prompt preview; an existing executor record follows normal recovery","check":"focused orchestrator status test","surfaces":[]},{"id":"reject-keeps-draft","ac":["AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.3"],"owner":"02-launch-acceptance","setup":"launch rejects before acceptance","action":"submit the form","expected":"dialog stays open with its draft and an error toast","check":"orchestrator rejection test and submit hook test","surfaces":[]},{"id":"new-agent-journey","ac":["AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.1","AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.2","AC-UI-AGENT-LAUNCH-PROMPT-COMPOSER-002.4"],"owner":"02-launch-acceptance","setup":"task with one finished session, using successful and failing startup fixtures","action":"start a second agent and reload after failure","expected":"dialog closes on the CREATED response, the new session shows its prompt and progress, and failure retains the prompt with recovery actions","check":"managed Playwright","surfaces":["desktop/preparing","desktop/failed","phone/preparing","phone/failed"]}]}
```

## Verification

The highest-risk failure is an accepted launch that fails without a visible
error. Prove it in the service test before the browser work.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/orchestrator ./internal/orchestrator/handlers -run 'LaunchAccept|InitialPromptPreview|ManualProfile|QuickChatLaunchFailure' -count=1)
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agent/runtime/lifecycle -run 'Passthrough' -count=1)
(cd apps && pnpm install --frozen-lockfile && pnpm --filter @kandev/web test components/task/new-session-form-actions.test.ts components/task/new-session-dialog.test.tsx)
(cd apps/web && pnpm run typecheck && pnpm e2e:run --project chromium tests/session/new-session-dialog.spec.ts)
(cd apps/web && pnpm e2e:run --no-build --project mobile-chrome tests/session/mobile-new-session-dialog.spec.ts)
```

For the focused post-review replay, pass `-- --grep 'closes on acceptance' --retries=0`
to each browser command and run changed-file Go lint with:

```bash
bash scripts/lint-go-changed \
  apps/backend/internal/orchestrator/session_launch.go \
  apps/backend/internal/orchestrator/session_launch_accept.go \
  apps/backend/internal/orchestrator/session_launch_accept_test.go \
  apps/backend/internal/orchestrator/task_operations.go \
  apps/backend/internal/task/models/models.go
```

## Files likely touched

- The scenario inputs above.

## Dependencies

None.

## Risks

- Profile recency is now recorded at acceptance, before the agent has started.
- A terminal-mode session must show its pending state, not a connection error.

## Parallelism

`parallel-safe`

## Inputs

- Launch acceptance section of the system design.
- `initial_prompt_preview_test.go` and `manual_profile_launch_test.go` patterns.

## Results

PR fixup adds restart recovery and retains synchronous passthrough launches.
Before the fixes, the restart regression stayed `CREATED` and the passthrough
request incorrectly set `return_on_accept`. The focused orchestrator race
tests now pass, including the stale-status regression, and the focused form
and dialog tests pass (31 tests). The failure journey checks the prompt, error,
and recovery actions before and after reload. Both rebased managed projects
passed (7 desktop and 4 phone tests), and the focused acceptance journey passed
on both after the final post-reload assertions. All four captures were inspected.

The focused backend and UI checks passed after the final helper change. Fresh
managed acceptance E2E runs passed on desktop and phone with screenshot capture
enabled. Four compressed captures were visually checked. The phone failure
capture waits until its sessions sheet has closed. Go race tests, vet, typecheck,
lint, and 105 UI unit tests passed.

The implementation also guards terminal recovery and session status while the
accepted launch is pending. This prevents workspace restore or a second
execution from racing the initial launch. The phone reload continues to open
the primary session; the test explicitly reselects the new session. The held
E2E step is workspace validation, not MCP approval. An SSH passthrough test is
intermittently flaky on macOS and passed in the final run.

```json
[
  {
    "id": "accept-before-launch",
    "attempt": 1,
    "revision": "fd3967e2fe with working tree inputs",
    "digest": "eb1f8a4257d0c57c307e9a8e3f5e8904a665209b604e56534d58936dd3ce33fe",
    "observed": "One created session returned while launch was blocked. The worker finished on release and was joined on stop. A pending session needed no resume or restore.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/new-agent-async-launch/orchestrator.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/lifecycle.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/new-agent-async-launch/orchestrator.log": "2315397b954a8ac49aafb9f71a6e4af394051ef749836f25fd36c524d42e06e2",
      "~/.cache/kdev-control/runs/new-agent-async-launch/lifecycle.log": "a8253e1cf97f04f22d879465247595e93b5ded00564ce3e399638070faabbf53"
    }
  },
  {
    "id": "reject-keeps-draft",
    "attempt": 1,
    "revision": "fd3967e2fe with working tree inputs",
    "digest": "eb1f8a4257d0c57c307e9a8e3f5e8904a665209b604e56534d58936dd3ce33fe",
    "observed": "Early rejection returned the error. The form stayed open with an error toast.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/new-agent-async-launch/orchestrator.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/web-unit.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/new-agent-async-launch/orchestrator.log": "2315397b954a8ac49aafb9f71a6e4af394051ef749836f25fd36c524d42e06e2",
      "~/.cache/kdev-control/runs/new-agent-async-launch/web-unit.log": "c7cd3a2a9bb9b72b4de216e8cd1aa67252c17dbff575d5f885b442d981e1ec71"
    }
  },
  {
    "id": "new-agent-journey",
    "attempt": 1,
    "revision": "fd3967e2fe with working tree inputs",
    "digest": "Historical red run, input snapshot unavailable",
    "observed": "On phone the sessions sheet stayed open over the new session, and reload opened the primary session.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone-red-reload.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone-red-sheet.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone-red-reload.log": "c50c812d100a168c689db1094d26e468181f13bb417d39094f4be3007b2ccfd3",
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone-red-sheet.log": "925729528b5ffe6f7597babdda63da4d1084bde2cfa17befe69c355672f49ff2"
    }
  },
  {
    "id": "new-agent-journey",
    "attempt": 2,
    "revision": "fd3967e2fe with working tree inputs",
    "digest": "eb1f8a4257d0c57c307e9a8e3f5e8904a665209b604e56534d58936dd3ce33fe",
    "observed": "The dialog closed while launch was held. Prompt and progress were visible. After failure and reload the prompt and recovery actions remained.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/new-agent-async-launch/desktop.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/desktop-preparing.png",
      "~/.cache/kdev-control/runs/new-agent-async-launch/desktop-failed.png",
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone-preparing.png",
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone-failed.png"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/new-agent-async-launch/desktop.log": "36789d938338025e5a2846216890949694e38d808b60f1838345eb473d7d37c2",
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone.log": "a2c22b6fa2eec6e05645dbce3ddcd2dca33f5a906f27696a870c2ade51467e8c",
      "~/.cache/kdev-control/runs/new-agent-async-launch/desktop-preparing.png": "4572dc5a6fffbbde19ee46a1a30e8ce0a031fed6a20641199055daeeb86cdb7b",
      "~/.cache/kdev-control/runs/new-agent-async-launch/desktop-failed.png": "0b078281e7ffefedda932dad1009815509b8288fe1f25c9d76d35501106fe604",
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone-preparing.png": "6d8bf9266a4350357b509fdc1e4b31dfd4b913ebbb923508faf800f753267e3f",
      "~/.cache/kdev-control/runs/new-agent-async-launch/phone-failed.png": "52cf36f18255f7316d8c328983a5029f83a7c204705b8073e2a32e45109bd91e"
    },
    "resolution": "Close the phone sessions sheet on acceptance, and reselect the new session after a phone reload.",
    "review": {
      "desktop/preparing": {
        "revision": "fd3967e2fe with working tree inputs",
        "viewport": "desktop Chromium project",
        "state": "Accepted launch still preparing",
        "steps": "Submit New Agent while workspace validation is held.",
        "capture": "~/.cache/kdev-control/runs/new-agent-async-launch/desktop-preparing.png",
        "simplicity": "The dialog is gone and the new tab is active. The user sees the prompt and current step without another action.",
        "simplicity_verdict": "pass",
        "visual": "Prompt, progress, Files and Terminal are all visible without overlap.",
        "visual_verdict": "pass"
      },
      "desktop/failed": {
        "revision": "fd3967e2fe with working tree inputs",
        "viewport": "desktop Chromium project",
        "state": "Startup failed, after reload",
        "steps": "Release validation, wait for the startup failure, then reload.",
        "capture": "~/.cache/kdev-control/runs/new-agent-async-launch/desktop-failed.png",
        "simplicity": "The prompt remains and the recovery actions are next to the error.",
        "simplicity_verdict": "pass",
        "visual": "The recovery card replaces the composer and fits without clipping.",
        "visual_verdict": "pass"
      },
      "phone/preparing": {
        "revision": "fd3967e2fe with working tree inputs",
        "viewport": "Pixel 5 touch emulation",
        "state": "Accepted launch still preparing",
        "steps": "Submit New Agent while workspace validation is held.",
        "capture": "~/.cache/kdev-control/runs/new-agent-async-launch/phone-preparing.png",
        "simplicity": "The dialog and sessions sheet both close, so the new session is directly visible.",
        "simplicity_verdict": "pass",
        "visual": "Prompt and progress fit one column with no horizontal overflow visible.",
        "visual_verdict": "pass"
      },
      "phone/failed": {
        "revision": "fd3967e2fe with working tree inputs",
        "viewport": "Pixel 5 touch emulation",
        "state": "Startup failed, after reload",
        "steps": "Release validation, wait for the startup failure, then reload. Reselect the new session.",
        "capture": "~/.cache/kdev-control/runs/new-agent-async-launch/phone-failed.png",
        "simplicity": "The prompt and recovery actions are visible. Reselecting after reload takes two taps.",
        "simplicity_verdict": "pass",
        "visual": "Recovery buttons are full width. The gray tint is the sessions sheet closing during capture.",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "accept-before-launch",
    "attempt": 2,
    "revision": "fd3967e2fe with working tree inputs",
    "digest": "ec3e1d4da333d15024eb184576fcfd5c3e3d87ac6453ed6ae9bfcedbca38e8a8",
    "observed": "With the launch blocked, the response returned one created session. Service stop joined the worker. Pending-launch status and terminal recovery guards passed.",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/pr-orchestrator-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/pr-lifecycle-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/pr-orchestrator-final.log": "d5c8921c8c2b24b2dd251004cd3f667e8578d2370388aff2c552ce0cab235078",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/pr-lifecycle-final.log": "dd59498c00d10a172a7a7843490da2d6a6b287e8ace35b5482ac007bebff8817"
    },
    "resolution": "Repeat focused verification after final pending-launch guards and phone capture-settling changes."
  },
  {
    "id": "reject-keeps-draft",
    "attempt": 2,
    "revision": "fd3967e2fe with working tree inputs",
    "digest": "ec3e1d4da333d15024eb184576fcfd5c3e3d87ac6453ed6ae9bfcedbca38e8a8",
    "observed": "Early rejection returned an error; the form remained open and showed the error.",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/pr-orchestrator-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/pr-web-final.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/pr-orchestrator-final.log": "d5c8921c8c2b24b2dd251004cd3f667e8578d2370388aff2c552ce0cab235078",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/pr-web-final.log": "a1511bf2a2dcaadbfca304b1dbf2ef4e9d2444ca2ec6edc9bfc42137a0a5282e"
    },
    "resolution": "Repeat focused verification after final pending-launch guards and phone capture-settling changes."
  },
  {
    "id": "new-agent-journey",
    "attempt": 3,
    "revision": "fd3967e2fe with working tree inputs",
    "digest": "ec3e1d4da333d15024eb184576fcfd5c3e3d87ac6453ed6ae9bfcedbca38e8a8",
    "observed": "Fresh managed desktop and phone acceptance runs passed. The dialog closed while validation was held; prompt and progress were visible. After a later startup failure and reload, the prompt and recovery actions remained. The phone sessions sheet closed before capture.",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/e2e-desktop-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/e2e-phone-final.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/desktop-preparing-final.png",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/desktop-failed-final.png",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/phone-preparing-final.png",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/phone-failed-final.png"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/e2e-desktop-final.log": "601969e53d208ce6e6eeaca24e416dd753e88c02b19c493a6a863a859990d3ca",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/e2e-phone-final.log": "2c21b813ae00ff7e06668b1e534b255c5a8aecdb93465cd8eb09826859ad33a0",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/desktop-preparing-final.png": "fa0d622b083528b8afff784d83932556ad9b3758f563a9224d7847ca9a8695e2",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/desktop-failed-final.png": "6bc5f3b0881952972cd0d857bed6a68db1a8f434c176dab2a52548ddc37eac64",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/phone-preparing-final.png": "83d33e8d85ce340886f4b8740ca0fe532509d9cd1a055542f1eb75f08fddd4d0",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/phone-failed-final.png": "53843b7cd11bdc74c49ba3c0d4ed6f22d8f5abe68d9f7fc7911f553c7a14731c"
    },
    "review": {
      "desktop/preparing": {
        "revision": "fd3967e2fe with working tree inputs",
        "viewport": "desktop Chromium project",
        "state": "Accepted launch still preparing",
        "steps": "Submit New Agent while workspace validation is held.",
        "capture": "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/desktop-preparing-final.png",
        "simplicity": "The dialog is gone and the new tab is active. The prompt and progress are visible without another action.",
        "simplicity_verdict": "pass",
        "visual": "Prompt, progress, Files and Terminal remain visible without overlap.",
        "visual_verdict": "pass"
      },
      "desktop/failed": {
        "revision": "fd3967e2fe with working tree inputs",
        "viewport": "desktop Chromium project",
        "state": "Startup failed, after reload",
        "steps": "Release validation, wait for the startup failure, then reload.",
        "capture": "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/desktop-failed-final.png",
        "simplicity": "The prompt remains alongside recovery actions, without reopening the dialog.",
        "simplicity_verdict": "pass",
        "visual": "The recovery card replaces the composer and fits without clipping.",
        "visual_verdict": "pass"
      },
      "phone/preparing": {
        "revision": "fd3967e2fe with working tree inputs",
        "viewport": "Pixel 5 touch emulation",
        "state": "Accepted launch still preparing",
        "steps": "Submit New Agent while workspace validation is held.",
        "capture": "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/phone-preparing-final.png",
        "simplicity": "The dialog and sessions sheet close, so the new session is directly visible.",
        "simplicity_verdict": "pass",
        "visual": "Prompt and progress fit one column without horizontal overflow.",
        "visual_verdict": "pass"
      },
      "phone/failed": {
        "revision": "fd3967e2fe with working tree inputs",
        "viewport": "Pixel 5 touch emulation",
        "state": "Startup failed, after reload",
        "steps": "Release validation, wait for failure, reload, and reselect the new session.",
        "capture": "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/phone-failed-final.png",
        "simplicity": "The prompt and recovery actions are visible; reselecting after reload takes two taps.",
        "simplicity_verdict": "pass",
        "visual": "The full-width recovery actions fit the phone viewport and remain touch reachable.",
        "visual_verdict": "pass"
      }
    },
    "resolution": "Repeat focused verification after final pending-launch guards and phone capture-settling changes."
  },
  {
    "id": "accept-before-launch",
    "attempt": 3,
    "digest": "694082b9367e0aec06f9e251c9384c87240c321c855f649584dc373b587b9217",
    "revision": "639d5ecb8b with post-reload test assertions",
    "observed": "The created session returns while launch is blocked; service stop joins the worker.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/new-agent-async-launch/pushed-go.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/rebase-passthrough.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/new-agent-async-launch/pushed-go.log": "7d19a241b29d66879e87ab95681035bd2ba141555884327e08946508184c21cf",
      "~/.cache/kdev-control/runs/new-agent-async-launch/rebase-passthrough.log": "337d281b6d48db5a3d344c85a5d7cb2284e695208f0b17960c84a2422b42b95f"
    },
    "resolution": "Refreshed the affected evidence after rebasing and addressing review findings."
  },
  {
    "id": "restart-before-executor",
    "attempt": 1,
    "digest": "694082b9367e0aec06f9e251c9384c87240c321c855f649584dc373b587b9217",
    "revision": "639d5ecb8b with post-reload test assertions",
    "observed": "An interrupted start without an executor becomes FAILED and keeps the prompt. A recorded executor and a completed live launch are not failed by reconciliation.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/new-agent-async-launch/pushed-go.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/new-agent-async-launch/pushed-go.log": "7d19a241b29d66879e87ab95681035bd2ba141555884327e08946508184c21cf"
    }
  },
  {
    "id": "reject-keeps-draft",
    "attempt": 3,
    "digest": "694082b9367e0aec06f9e251c9384c87240c321c855f649584dc373b587b9217",
    "revision": "639d5ecb8b with post-reload test assertions",
    "observed": "A pre-acceptance failure retains the draft and reports the rejection; terminal passthrough waits for the synchronous launch.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/new-agent-async-launch/pushed-go.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/final-53e9-web.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/new-agent-async-launch/pushed-go.log": "7d19a241b29d66879e87ab95681035bd2ba141555884327e08946508184c21cf",
      "~/.cache/kdev-control/runs/new-agent-async-launch/final-53e9-web.log": "7d314aa753079fd4f2d178bab38947fa4061effc2f7c068f55382a033e4f9ae2"
    },
    "resolution": "Refreshed the affected evidence after rebasing and addressing review findings."
  },
  {
    "id": "new-agent-journey",
    "attempt": 4,
    "digest": "694082b9367e0aec06f9e251c9384c87240c321c855f649584dc373b587b9217",
    "revision": "639d5ecb8b with post-reload test assertions",
    "observed": "Both viewports showed the retained prompt, startup failure, and enabled recovery actions before and after reload.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/new-agent-async-launch/final-53e9-desktop.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/final-53e9-mobile.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/chromium-reload-recovery.log",
      "~/.cache/kdev-control/runs/new-agent-async-launch/mobile-chrome-reload-recovery.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/new-agent-async-launch/final-53e9-desktop.log": "5894ef55b524b5d165f01006a71e37d721dd4b4b0cdb896a14cfe0280ef7bbfb",
      "~/.cache/kdev-control/runs/new-agent-async-launch/final-53e9-mobile.log": "e0aaeb9339a9986da8290f42071eec0a7acaa8132ab649219fbe7e43be349f95",
      "~/.cache/kdev-control/runs/new-agent-async-launch/chromium-reload-recovery.log": "a62f2b5ed7c9b301df6d9abecf2574a1b1549cfa5047329fba6a33e03ebfa92b",
      "~/.cache/kdev-control/runs/new-agent-async-launch/mobile-chrome-reload-recovery.log": "7985466d5089d2bb6fa2655f490644dda7bea55af4a864a90df1e01a6640bac6",
      "~/.cache/kdev-control/runs/new-agent-async-launch/fixup-desktop-preparing.png": "dc6b658d90c3bcc2f3fe51dc35576837bd450589d77bae5ed350240b0f9cad00",
      "~/.cache/kdev-control/runs/new-agent-async-launch/fixup-desktop-failed.png": "11881ef00001ea7912dd34ff3791f6f5baf36732c6313333eb366accb3b431c8",
      "~/.cache/kdev-control/runs/new-agent-async-launch/fixup-phone-preparing.png": "ab099e8ba5eb82cb1ce621f772f8887b5d61c3aff2cd5d76c9c71c5dda68d09f",
      "~/.cache/kdev-control/runs/new-agent-async-launch/fixup-phone-failed.png": "f301b46f4a20dd2d73d7b9d7a0b4dcdb48bc77413b2b87b45fc0b04593d96b79"
    },
    "resolution": "Refreshed the affected evidence after rebasing and addressing review findings.",
    "review": {
      "desktop/preparing": {
        "revision": "639d5ecb8b with post-reload test assertions",
        "viewport": "desktop Chromium project",
        "state": "Preparing after acceptance",
        "steps": "Submit New Agent while workspace validation is held.",
        "capture": "~/.cache/kdev-control/runs/new-agent-async-launch/fixup-desktop-preparing.png",
        "simplicity": "The prompt and preparation progress are visible without reopening the dialog.",
        "visual": "Prompt and progress are visible without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/failed": {
        "revision": "639d5ecb8b with post-reload test assertions",
        "viewport": "desktop Chromium project",
        "state": "Startup failed after reload",
        "steps": "Release validation, verify the failure and recovery actions, then reload and verify again.",
        "capture": "~/.cache/kdev-control/runs/new-agent-async-launch/fixup-desktop-failed.png",
        "simplicity": "The retained prompt, startup error, and enabled recovery actions are visible together.",
        "visual": "The error and both recovery actions fit the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/preparing": {
        "revision": "639d5ecb8b with post-reload test assertions",
        "viewport": "Pixel 5 touch emulation",
        "state": "Preparing after acceptance",
        "steps": "Submit New Agent while workspace validation is held.",
        "capture": "~/.cache/kdev-control/runs/new-agent-async-launch/fixup-phone-preparing.png",
        "simplicity": "The prompt and preparation progress are visible without reopening the dialog.",
        "visual": "Prompt and progress are visible without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/failed": {
        "revision": "639d5ecb8b with post-reload test assertions",
        "viewport": "Pixel 5 touch emulation",
        "state": "Startup failed after reload",
        "steps": "Release validation, verify the failure and recovery actions, then reload and verify again.",
        "capture": "~/.cache/kdev-control/runs/new-agent-async-launch/fixup-phone-failed.png",
        "simplicity": "The retained prompt, startup error, and enabled recovery actions are visible together.",
        "visual": "The error and both recovery actions fit the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  },
  {
    "id": "accept-before-launch",
    "attempt": 4,
    "digest": "d00e91865e6885243332de6a0e7ad0aacd3c17139c33fbd2dc28bb2d983a7f2a",
    "revision": "ef245e117f with restart reconciliation extraction",
    "observed": "The created session returns while launch is blocked; service stop joins the worker.",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-go.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-static.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/rebase-passthrough.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-go.log": "aa9635229df4ca32346e26b66527e8aa8ee2c30bed14e55135de2bf6b43b001b",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-static.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/rebase-passthrough.log": "337d281b6d48db5a3d344c85a5d7cb2284e695208f0b17960c84a2422b42b95f"
    },
    "resolution": "Reran the affected checks after splitting restart reconciliation to satisfy the Go complexity limit."
  },
  {
    "id": "restart-before-executor",
    "attempt": 2,
    "digest": "d00e91865e6885243332de6a0e7ad0aacd3c17139c33fbd2dc28bb2d983a7f2a",
    "revision": "ef245e117f with restart reconciliation extraction",
    "observed": "An interrupted start without an executor becomes FAILED and keeps the prompt. A recorded executor and a completed live launch are not failed by reconciliation.",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-go.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-static.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-go.log": "aa9635229df4ca32346e26b66527e8aa8ee2c30bed14e55135de2bf6b43b001b",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-static.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    },
    "resolution": "Reran the affected checks after splitting restart reconciliation to satisfy the Go complexity limit."
  },
  {
    "id": "reject-keeps-draft",
    "attempt": 4,
    "digest": "d00e91865e6885243332de6a0e7ad0aacd3c17139c33fbd2dc28bb2d983a7f2a",
    "revision": "ef245e117f with restart reconciliation extraction",
    "observed": "A pre-acceptance failure retains the draft and reports the rejection; terminal passthrough waits for the synchronous launch.",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-go.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-static.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/final-53e9-web.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-go.log": "aa9635229df4ca32346e26b66527e8aa8ee2c30bed14e55135de2bf6b43b001b",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-static.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/final-53e9-web.log": "7d314aa753079fd4f2d178bab38947fa4061effc2f7c068f55382a033e4f9ae2"
    },
    "resolution": "Reran the affected checks after splitting restart reconciliation to satisfy the Go complexity limit."
  },
  {
    "id": "new-agent-journey",
    "attempt": 5,
    "digest": "d00e91865e6885243332de6a0e7ad0aacd3c17139c33fbd2dc28bb2d983a7f2a",
    "revision": "ef245e117f with restart reconciliation extraction",
    "observed": "Both viewports showed the retained prompt, startup failure, and enabled recovery actions before and after reload.",
    "verdict": "pass",
    "evidence": [
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-chromium.log",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-mobile-chrome.log"
    ],
    "sha256": {
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-chromium.log": "b70c97090136a1c245289f7c2e6f71fc252653f26c8ee4321f46583bb6269491",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-mobile-chrome.log": "675192b6962907adc712e53a154ad034401cbfc5b328eb52ed5b08b9e1cce0cd",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-desktop-preparing.png": "6ff775374ebd1d3d1040056edf88de3385d59abf6bb3190edcfc66badc6810d2",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-desktop-failed.png": "f4753b76da144a058da01f715ba4908fb875dd468eff80aea078d6c21ad360b5",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-phone-preparing.png": "f4d39b975df44acb9982d16dde5cb13bf80928a978e81456ea97280192152ba5",
      "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-phone-failed.png": "02e39aa56cbc4ddac3f53ebc81d615fbaacd11ffe87b70fd26e4ee1f648b4dfe"
    },
    "resolution": "Reran the affected checks after splitting restart reconciliation to satisfy the Go complexity limit.",
    "review": {
      "desktop/preparing": {
        "revision": "ef245e117f with restart reconciliation extraction",
        "viewport": "desktop Chromium project",
        "state": "Preparing after acceptance",
        "steps": "Submit New Agent while workspace validation is held.",
        "capture": "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-desktop-preparing.png",
        "simplicity": "The prompt and preparation progress are visible without reopening the dialog.",
        "visual": "Prompt and progress are visible without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "desktop/failed": {
        "revision": "ef245e117f with restart reconciliation extraction",
        "viewport": "desktop Chromium project",
        "state": "Startup failed after reload",
        "steps": "Release validation, verify the failure and recovery actions, then reload and verify again.",
        "capture": "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-desktop-failed.png",
        "simplicity": "The retained prompt, startup error, and enabled recovery actions are visible together.",
        "visual": "The error and both recovery actions fit the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/preparing": {
        "revision": "ef245e117f with restart reconciliation extraction",
        "viewport": "Pixel 5 touch emulation",
        "state": "Preparing after acceptance",
        "steps": "Submit New Agent while workspace validation is held.",
        "capture": "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-phone-preparing.png",
        "simplicity": "The prompt and preparation progress are visible without reopening the dialog.",
        "visual": "Prompt and progress are visible without overlap.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      },
      "phone/failed": {
        "revision": "ef245e117f with restart reconciliation extraction",
        "viewport": "Pixel 5 touch emulation",
        "state": "Startup failed after reload",
        "steps": "Release validation, verify the failure and recovery actions, then reload and verify again.",
        "capture": "/Users/cfl12/.cache/kdev-control/runs/new-agent-async-launch/lint-fix-phone-failed.png",
        "simplicity": "The retained prompt, startup error, and enabled recovery actions are visible together.",
        "visual": "The error and both recovery actions fit the viewport.",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass"
      }
    }
  }
]
```
