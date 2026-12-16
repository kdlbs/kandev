---
id: "03-form"
specification_version: 1
title: "Keep worker drafts and actions available"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PROJECTS-WORKERS-001
system_design:
  - ../../specs/projects/system-design/worker-lifecycle.md
acceptance_criteria:
  - AC-PROJECTS-WORKERS-001.4
---

# Task 03: Keep worker drafts and actions available

## Summary

Visit settings, return, reject creation once with HTTP 409 and retry. Keep all values and the error until successful creation, then clear the draft.

## In scope

- AC-PROJECTS-WORKERS-001.4 `draft-retry` — Open a project and fill a unique worker draft. Visit settings, return, reject creation once with HTTP 409 and retry. Keep all values and the error until successful creation, then clear the draft.
- AC-PROJECTS-WORKERS-001.4 `dialog-focus` — Open project management by keyboard and on a short phone viewport. Scroll the form, dismiss and reopen. Reach the primary action and visible close control, return focus and prevent stale draft leakage.

## Out of scope

General task archive policy, provider qualification and workflow changes.

## Acceptance

AC-PROJECTS-WORKERS-001.4 requires both cases below to pass.

## ASCII UI preview

```text
UI-04  Desktop  [Settings | Workers | History]                  [Close]
                [Worker title and instructions] [Create worker]
       Phone    [Project                         Close] fixed
                [Settings | Workers | History]
                [Title, instructions, archive choice] scroll
                [Error and retained values after rejection]
                [Create worker] fixed above safe area
```

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/agent-projects/agent-project-lifecycle-dialog.tsx",
    "apps/web/components/agent-projects/agent-project-lifecycle-tabs.tsx",
    "apps/web/components/agent-projects/agent-project-lifecycle-workers.tsx",
    "apps/web/e2e/tests/projects/agent-project-lifecycle.spec.ts",
    "apps/web/e2e/tests/projects/mobile-agent-project-lifecycle.spec.ts",
    "apps/web/components/agent-projects/agent-project-lifecycle-dialog.test.tsx",
    "apps/web/e2e/tests/projects/agent-project-lifecycle-helpers.ts"
  ],
  "scenarios": [
    {
      "id": "draft-retry",
      "ac": [
        "AC-PROJECTS-WORKERS-001.4"
      ],
      "owner": "03-form",
      "setup": "Open a project and fill a unique worker draft",
      "action": "Visit settings, return, reject creation once with HTTP 409 and retry",
      "expected": "Keep all values and the error until successful creation, then clear the draft",
      "check": "Run both managed Projects suites and inspect desktop and phone captures.",
      "surfaces": [
        "desktop/draft-retry",
        "phone/draft-retry"
      ]
    },
    {
      "id": "dialog-focus",
      "ac": [
        "AC-PROJECTS-WORKERS-001.4"
      ],
      "owner": "03-form",
      "setup": "Open project management by keyboard and on a short phone viewport",
      "action": "Scroll the form, dismiss and reopen",
      "expected": "Reach the primary action and visible close control, return focus and prevent stale draft leakage",
      "check": "Run both managed Projects suites and inspect desktop and phone captures.",
      "surfaces": [
        "desktop/dialog-focus",
        "phone/dialog-focus"
      ]
    }
  ]
}
```

## Verification

Inspect desktop and simulated phone captures for focus, legibility, actions and recovery.

```bash
make build-web-e2e
make -C apps/backend build-kandev build-mock-agent build-agentctl-dev build-e2e-delivery-fixture build-e2e-send-now-fixture e2e-plugin-package
(cd apps/web && pnpm test components/agent-projects && pnpm run typecheck)
(cd apps/web && pnpm e2e:run --host --no-build --project chromium e2e/tests/projects/)
(cd apps/web && pnpm e2e:run --host --no-build --project mobile-chrome e2e/tests/projects/)
```

## Files likely touched

- `apps/web/components/agent-projects/agent-project-lifecycle-dialog.tsx`
- `apps/web/components/agent-projects/agent-project-lifecycle-tabs.tsx`
- `apps/web/components/agent-projects/agent-project-lifecycle-workers.tsx`
- `apps/web/e2e/tests/projects/agent-project-lifecycle.spec.ts`
- `apps/web/e2e/tests/projects/mobile-agent-project-lifecycle.spec.ts`
- `apps/web/components/agent-projects/agent-project-lifecycle-dialog.test.tsx`
- `apps/web/e2e/tests/projects/agent-project-lifecycle-helpers.ts`

## Dependencies

None.

## Risks

Tab unmounts and handled request failures can both reset a form.

## Parallelism

`parallel-safe`

## Inputs

[Requirements](../../specs/projects/requirements/worker-lifecycle.md) and [design](../../specs/projects/system-design/worker-lifecycle.md). Reproduce against fec35c1 before checking the correction.

## Results

The production web and backend fixture builds, component tests, type checking and changed-file lint passed. Managed Chromium and mobile Chrome exercised the mock-agent journeys. Additional tests simulated a conflict on both layouts and checked retry, dismissal and focus. The short viewport models available height without emulating a physical keyboard.

```json
[
  {
    "id": "draft-retry",
    "attempt": 1,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "b3b2e2c62ef70cb19437546c9d0f89bdd969aa840f3193061e1d3e682490681b",
    "observed": "The original phone review lost the worker draft on a tab switch and a simulated HTTP conflict.",
    "evidence": [
      "~/.cache/kdev-control/runs/projects-repair-5953/mobile-chrome-5.log",
      "~/.cache/kdev-control/runs/projects-repair-5953/mobile-chrome-6.log"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/projects-repair-5953/mobile-chrome-5.log": "e52773265d2d9b0f568d426b63a37010da566597862e3c6dff8a643f49f0a895",
      "~/.cache/kdev-control/runs/projects-repair-5953/mobile-chrome-6.log": "027394a9b3051321f4a2c1f1a3de78250c469ef5a37eff0966857853dba49959"
    }
  },
  {
    "id": "draft-retry",
    "attempt": 2,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "aba996416c3d3f5c298df888ce784d1b8304cb173a2e1b87a3f6a66ba4191283",
    "observed": "Both layouts kept title and prompt after the conflict. Retrying created exactly one worker and the next draft was blank.",
    "evidence": [
      "~/.cache/kdev-control/runs/projects-repair-5953/probe-chromium.log",
      "~/.cache/kdev-control/runs/projects-repair-5953/probe-mobile-chrome.log",
      "~/.cache/kdev-control/runs/projects-repair-5953/suite-chromium.log",
      "~/.cache/kdev-control/runs/projects-repair-5953/suite-mobile-chrome.log",
      "~/.cache/kdev-control/runs/projects-repair-5953/webtest3"
    ],
    "verdict": "pass",
    "review": {
      "desktop/draft-retry": {
        "capture": "~/.cache/kdev-control/runs/projects-repair-5953/desktop-draft-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "The form stays open for retry without retyping the prompt.",
        "visual_verdict": "pass",
        "visual": "The alert and retained fields are legible, with a distinct submit action."
      },
      "phone/draft-retry": {
        "capture": "~/.cache/kdev-control/runs/projects-repair-5953/phone-draft-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "The form stays open for retry without retyping the prompt.",
        "visual_verdict": "pass",
        "visual": "The alert and retained fields are legible, with a distinct submit action."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/projects-repair-5953/probe-chromium.log": "49be4e150b38cdf6fc3e48cc0b4ef7fdb0523e444a7d04a5a9f4d35d13181be9",
      "~/.cache/kdev-control/runs/projects-repair-5953/probe-mobile-chrome.log": "b0397434f0a5b59606985f1271c61ce193adc8f0dbc4a138b8f97df73161b91e",
      "~/.cache/kdev-control/runs/projects-repair-5953/suite-chromium.log": "fcd5820b0e92e91592075eea3ab3f07810dbda948d38943b293413c9904319d7",
      "~/.cache/kdev-control/runs/projects-repair-5953/suite-mobile-chrome.log": "b0f781d446ca85a6e0970daa4a31f8523a40ba7648985464476c6820a9e25734",
      "~/.cache/kdev-control/runs/projects-repair-5953/webtest3": "651ccc2c87fbb062eb8fe103380a0828f083fe31badcd81e77457e16a08d4b4f",
      "~/.cache/kdev-control/runs/projects-repair-5953/desktop-draft-retry.png": "0de3149bb82b05551db84bd40412f35d2bcf1824fbcc9ac8581cf91a81e03ae6",
      "~/.cache/kdev-control/runs/projects-repair-5953/phone-draft-retry.png": "4bd3e1e0ca8fe3c41c3e39169ac71f89a4fdb641fc614f2834ec3d6dbf07f75b"
    },
    "resolution": "Keep a project-scoped draft while switching tabs and close the form only after creation succeeds."
  },
  {
    "id": "dialog-focus",
    "attempt": 1,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "b3b2e2c62ef70cb19437546c9d0f89bdd969aa840f3193061e1d3e682490681b",
    "observed": "The original drawer had no visible Back action, submit fell below the short viewport and Escape left focus on the document.",
    "evidence": [
      "~/.cache/kdev-control/runs/projects-repair-5953/mobile-chrome-5.log"
    ],
    "verdict": "fail",
    "sha256": {
      "~/.cache/kdev-control/runs/projects-repair-5953/mobile-chrome-5.log": "e52773265d2d9b0f568d426b63a37010da566597862e3c6dff8a643f49f0a895"
    }
  },
  {
    "id": "dialog-focus",
    "attempt": 2,
    "revision": "fec35c1fa716e815ad70479c2eac17f3396fde21",
    "digest": "aba996416c3d3f5c298df888ce784d1b8304cb173a2e1b87a3f6a66ba4191283",
    "observed": "Escape returned focus to a control. Reopening cleared the discarded draft. The phone submit button remained within 465 CSS pixels.",
    "evidence": [
      "~/.cache/kdev-control/runs/projects-repair-5953/probe-chromium.log",
      "~/.cache/kdev-control/runs/projects-repair-5953/probe-mobile-chrome.log",
      "~/.cache/kdev-control/runs/projects-repair-5953/suite-chromium.log",
      "~/.cache/kdev-control/runs/projects-repair-5953/suite-mobile-chrome.log",
      "~/.cache/kdev-control/runs/projects-repair-5953/webtest3"
    ],
    "verdict": "pass",
    "review": {
      "desktop/dialog-focus": {
        "capture": "~/.cache/kdev-control/runs/projects-repair-5953/desktop-dialog-focus.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can exit the form and reach the submit action while editing.",
        "visual_verdict": "pass",
        "visual": "The desktop dialog and compact phone sheet have clear primary and secondary controls."
      },
      "phone/dialog-focus": {
        "capture": "~/.cache/kdev-control/runs/projects-repair-5953/phone-dialog-focus.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can exit the form and reach the submit action while editing.",
        "visual_verdict": "pass",
        "visual": "The desktop dialog and compact phone sheet have clear primary and secondary controls."
      }
    },
    "sha256": {
      "~/.cache/kdev-control/runs/projects-repair-5953/probe-chromium.log": "49be4e150b38cdf6fc3e48cc0b4ef7fdb0523e444a7d04a5a9f4d35d13181be9",
      "~/.cache/kdev-control/runs/projects-repair-5953/probe-mobile-chrome.log": "b0397434f0a5b59606985f1271c61ce193adc8f0dbc4a138b8f97df73161b91e",
      "~/.cache/kdev-control/runs/projects-repair-5953/suite-chromium.log": "fcd5820b0e92e91592075eea3ab3f07810dbda948d38943b293413c9904319d7",
      "~/.cache/kdev-control/runs/projects-repair-5953/suite-mobile-chrome.log": "b0f781d446ca85a6e0970daa4a31f8523a40ba7648985464476c6820a9e25734",
      "~/.cache/kdev-control/runs/projects-repair-5953/webtest3": "651ccc2c87fbb062eb8fe103380a0828f083fe31badcd81e77457e16a08d4b4f",
      "~/.cache/kdev-control/runs/projects-repair-5953/desktop-dialog-focus.png": "575a35926d4efd6753757419b48e1a6afb3dffda4dcd629110d93d0a628ee607",
      "~/.cache/kdev-control/runs/projects-repair-5953/phone-dialog-focus.png": "21f7f76c6e8593857ddfeb65bb332915b4ea690a416d9afc404a7d51f4b8d6fa"
    },
    "resolution": "Keep the header and phone submit action outside the scroll region and restore the project control on dismissal."
  }
]
```
