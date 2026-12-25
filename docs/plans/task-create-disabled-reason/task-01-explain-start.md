---
id: "01-explain-start"
specification_version: 1
title: "Explain the current blocker in the New Task footer"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-CREATE-DISABLED-REASON-001
acceptance_criteria:
  - AC-TASKS-CREATE-DISABLED-REASON-001.1
  - AC-TASKS-CREATE-DISABLED-REASON-001.2
  - AC-TASKS-CREATE-DISABLED-REASON-001.3
  - AC-TASKS-CREATE-DISABLED-REASON-001.4
  - AC-TASKS-CREATE-DISABLED-REASON-001.5
system_design:
  - ../../specs/tasks/system-design/task-create-disabled-reason.md
---

# Task 01. Explain the current blocker in the New Task footer

## Summary

Show the next required action or the operation in progress. Keep the guidance
visible while users edit the form on desktop and phone.

## In scope

1. Extend the existing reason and browser tests. Demonstrate the hidden
   reason and the wrong branch prompt before changing production code.
2. Extract the pure footer state from the oversized component into
   `task-create-dialog-footer-state.ts`. Preserve current imports through
   re-exports. Carry the cause of the existing source check through the
   footer props. Correct the Improve Kandev failure summary.
3. Render the shared status and describe the actual submit button in both
   create variants. Preserve the existing enabled desktop shortcut.
4. Keep Cancel beside the primary action on phones. Let the user activate
   title and prompt instructions to focus the corresponding input.

## Out of scope

Submission eligibility, new recovery flows, persistence, changes to other
dialogs and changes to shared tooltip or button primitives.

## Acceptance

- Render the correct localized reason for the disabled primary action with
  no interaction. Keep keyboard, pointer and touch submission consistent.
- Update the accessible description and visible status together. Keep the
  draft, focus, recovery controls and progress state intact.
- Fit guidance in all three layouts, including long and translated text.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview). UI-01 through UI-03 cover
AC-TASKS-CREATE-DISABLED-REASON-001.1, .4 and .5. UI-04 covers .2 and .3.

```text
UI-01 Desktop, blocked
Add a task title            [Cancel] [Start task | v]

UI-02 Phone, blocked
[       Cancel       ]
Add a task title
[     Start task     ]
[      Plan mode     ]
[     Create only    ]

UI-03 Short phone, blocked
Add a task title
[Cancel] [Start task] [v]

UI-04 Primary action states
Add a task prompt        [Start Plan Mode]
                         [Start task | v]  ready
                         [Starting...| v]  busy
```

Keep these action groups above the safe area while the form scrolls.
Ready and busy are annotations. Remove empty spacing when the reason clears.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task-create-dialog-footer.tsx",
    "apps/web/components/task-create-dialog-footer-slot.tsx",
    "apps/web/components/task-create-dialog-supporting-notice.tsx",
    "apps/web/components/task-create-dialog-footer-state.ts",
    "apps/web/components/task-create-dialog-footer.test.ts",
    "apps/web/components/task-create-dialog-prop-builders.ts",
    "apps/web/components/task-create-dialog-prop-builders.test.ts",
    "apps/web/components/task-create-dialog-remote-provider-readiness.ts",
    "apps/web/components/task-create-dialog-remote-provider-error.tsx",
    "apps/web/components/task-create-dialog-mixed-repository-picker.ts",
    "apps/web/components/task-create-dialog-computed.ts",
    "apps/web/components/task-create-dialog-setup.ts",
    "apps/web/components/task-create-dialog-types.ts",
    "apps/web/components/task-create-dialog-selectors.tsx",
    "apps/web/components/task-create-dialog-selectors.test.tsx",
    "apps/web/components/task-create-dialog-selectors-attachment-lifecycle.test.tsx",
    "apps/web/components/task-create-dialog-launch-preview-control.tsx",
    "apps/web/components/task-prompt-reference-editor.tsx",
    "apps/web/components/task-create-dialog.tsx",
    "apps/web/components/task-create-dialog-viewport.ts",
    "apps/web/components/task-create-dialog-short-viewport-content.tsx",
    "apps/web/components/task-create-dialog-submit.tsx",
    "apps/web/components/task-create-dialog-submit.test.tsx",
    "apps/web/components/task-create-dialog-composition.test.tsx",
    "apps/web/components/keyboard-shortcut-tooltip.tsx",
    "apps/web/components/improve-kandev-dialog-create.tsx",
    "apps/web/hooks/use-responsive-breakpoint.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/en/common.json",
    "apps/web/src/locales/en/chat.json",
    "apps/web/e2e/fixtures/test-base.ts",
    "apps/web/e2e/helpers/regular-mode.ts",
    "apps/web/e2e/helpers/plugin-fixture.ts",
    "apps/web/e2e/helpers/task-repository-picker.ts",
    "apps/web/e2e/tests/improve-kandev.spec.ts",
    "apps/web/e2e/tests/task/create-task-disabled-tooltip.spec.ts",
    "apps/web/e2e/tests/task/agent-generated-task-titles.spec.ts",
    "apps/web/e2e/helpers/pr-asset-capture.ts",
    "apps/web/e2e/helpers/causal-waits.ts",
    "apps/web/e2e/tests/task/plugin-repository-task-create.spec.ts",
    "apps/web/e2e/tests/task/task-create-composition.spec.ts",
    "apps/web/e2e/tests/task/task-create-composition-helpers.ts",
    "apps/web/e2e/tests/task/mobile-task-create-composition.spec.ts",
    "apps/web/e2e/tests/task/mobile-create-task-agent-compatibility.spec.ts",
    "apps/web/e2e/tests/task/agent-compatibility-helpers.ts",
    "apps/web/e2e/tests/task/mobile-list-helpers.ts",
    "apps/web/e2e/pages/kanban-page.ts",
    "apps/web/e2e/pages/mobile-kanban-page.ts",
    "apps/web/e2e/playwright.config.ts",
    "apps/packages/ui/src/dialog.tsx",
    "apps/packages/ui/src/button.tsx"
  ],
  "scenarios": [
    {
      "id": "causes",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3"
      ],
      "owner": "01-explain-start",
      "setup": "Use the existing footer and mixed-source fixtures.",
      "action": "Vary one gate, combine two and repeat while starting.",
      "expected": "Reason and primary disabled state agree. A provider failure never becomes a branch prompt. Other modes keep their gates.",
      "check": "Run the Vitest block and inspect the reason and boolean assertions.",
      "surfaces": [],
      "cadence": "focused"
    },
    {
      "id": "desktop",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.1",
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3",
        "AC-TASKS-CREATE-DISABLED-REASON-001.4"
      ],
      "owner": "01-explain-start",
      "setup": "Open New Task with manual titles, then repeat with automatic titles.",
      "action": "Enter a prompt, fix and clear the title, use the shortcut while blocked and start once after correction.",
      "expected": "The actual button describes the visible first reason. Ready and busy states clear it. Only one task persists.",
      "check": "Run the chromium title cases and inspect the status, focus, request log, reload and captures.",
      "surfaces": [
        "desktop/empty",
        "desktop/blocked",
        "desktop/auto-title",
        "desktop/ready",
        "desktop/starting"
      ],
      "cadence": "focused"
    },
    {
      "id": "provider",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3"
      ],
      "owner": "01-explain-start",
      "setup": "Select the fixture provider, repository and branch in a complete draft.",
      "action": "Disable the fixture plugin.",
      "expected": "The selected branch remains. The footer explains the provider failure. No task persists.",
      "check": "Run the chromium inactive provider case. Inspect the row and footer separately and read back the task list.",
      "surfaces": [
        "desktop/provider-unavailable"
      ],
      "cadence": "focused"
    },
    {
      "id": "preparation",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3",
        "AC-TASKS-CREATE-DISABLED-REASON-001.4"
      ],
      "owner": "01-explain-start",
      "setup": "Use the existing delayed and failed Improve Kandev fixtures.",
      "action": "Try the shortcut while waiting. Release the response or retry the failed preparation.",
      "expected": "The status names the pending operation or failure and clears when ready. The draft survives.",
      "check": "Run both chromium bootstrap cases. Inspect the footer description, preserved text and retry outcome.",
      "surfaces": [
        "desktop/preparing",
        "desktop/setup-failed",
        "desktop/recovered"
      ],
      "cadence": "focused"
    },
    {
      "id": "phone",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.1",
        "AC-TASKS-CREATE-DISABLED-REASON-001.3",
        "AC-TASKS-CREATE-DISABLED-REASON-001.4",
        "AC-TASKS-CREATE-DISABLED-REASON-001.5"
      ],
      "owner": "01-explain-start",
      "setup": "Open New Task from the phone board with manual titles.",
      "action": "Enter a prompt, tap the title instruction, reduce the visual viewport with focus in the editor, correct the missing title and tap Start task.",
      "expected": "The hint focuses the title without submitting. Cancel stays beside the primary action. The hint clears when ready. Exactly one task survives reload.",
      "check": "Run the mobile-chrome touch and panned viewport cases. Inspect geometry, focus, description, captures and readback.",
      "surfaces": [
        "phone/empty",
        "phone/blocked",
        "phone/keyboard",
        "phone/landscape",
        "phone/ready",
        "phone/reloaded"
      ],
      "cadence": "focused"
    },
    {
      "id": "long-reason",
      "ac": [
        "AC-TASKS-CREATE-DISABLED-REASON-001.2",
        "AC-TASKS-CREATE-DISABLED-REASON-001.5"
      ],
      "owner": "01-explain-start",
      "setup": "Use the locked workflow with an incompatible executor and no conflicting source policy.",
      "action": "Choose the executor, scroll, inspect the wrapped reason and follow the credential link.",
      "expected": "The message names the agent and executor. The link and all actions remain reachable.",
      "check": "Run the mobile-chrome locked workflow case. Inspect bounding boxes, page width and destination.",
      "surfaces": [
        "phone/long-reason",
        "phone/compact-long-reason"
      ],
      "cadence": "focused"
    }
  ]
}
```

## Verification

Run the following checks from the repository root in order. Use the managed
build for both browser projects. Keep each heavy command inside a 4 GB scope.
Use Node 24 and Python 3 with PyYAML. Install Chromium if absent.

```bash
set -e
export GOMAXPROCS=2 GOFLAGS=-p=2 GOMEMLIMIT=1450MiB RAYON_NUM_THREADS=2
export CAPTURE_PR_ASSETS=1
run_limited_task_check() {
  systemd-run --user --scope --quiet -p MemoryMax=4G -p MemorySwapMax=0 -- "$@"
}
run_limited_task_check pnpm --dir apps install --frozen-lockfile
run_limited_task_check pnpm --dir apps/web exec playwright install chromium
run_limited_task_check pnpm --dir apps/web exec vitest run components/task-create-dialog-footer.test.ts components/task-create-dialog-prop-builders.test.ts components/task-create-dialog-submit.test.tsx components/task-create-dialog-composition.test.tsx components/task-create-dialog-selectors.test.tsx components/task-create-dialog-selectors-attachment-lifecycle.test.tsx
run_limited_task_check pnpm --dir apps/web exec oxlint -c oxlint.config.mjs --deny-warnings components/task-create-dialog-footer.tsx components/task-create-dialog-footer-state.ts components/task-create-dialog-footer-slot.tsx components/task-create-dialog-selectors.tsx components/task-create-dialog-types.ts components/task-create-dialog-prop-builders.ts components/improve-kandev-dialog-create.tsx components/task-create-dialog-footer.test.ts components/task-create-dialog-prop-builders.test.ts e2e/tests/improve-kandev.spec.ts e2e/tests/task/create-task-disabled-tooltip.spec.ts e2e/tests/task/agent-generated-task-titles.spec.ts e2e/tests/task/plugin-repository-task-create.spec.ts e2e/tests/task/mobile-task-create-composition.spec.ts e2e/tests/task/mobile-create-task-agent-compatibility.spec.ts
run_limited_task_check pnpm --dir apps/web run typecheck
run_limited_task_check pnpm --dir apps/web run i18n:check
run_limited_task_check scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project chromium tests/task/create-task-disabled-tooltip.spec.ts tests/task/agent-generated-task-titles.spec.ts tests/task/task-create-composition.spec.ts tests/task/plugin-repository-task-create.spec.ts tests/improve-kandev.spec.ts
capture_dir=$(mktemp -d "$HOME/.cache/kdev-control/runs/start-hints.XXXXXX")
cp -r apps/web/.pr-assets "$capture_dir/desktop"
run_limited_task_check scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --reuse-build --shards 1 --project mobile-chrome tests/task/mobile-task-create-composition.spec.ts tests/task/mobile-create-task-agent-compatibility.spec.ts
cp -r apps/web/.pr-assets "$capture_dir/phone"
run_limited_task_check python3 scripts/list-docs.py validate
run_limited_task_check python3 scripts/lint-spec-files.test.py
run_limited_task_check python3 scripts/lint-spec-files.py --all
git diff --check
```

### Evidence

- **causes**. Check title versus prompt, external priority, branch versus
  provider, missing agent, selected incompatibility, no repository, neutral
  pasted URL and busy suppression. Preserve existing edit and session cases.
  Keep the failing and passing test output.
- **desktop**. Replace disabled hover assertions with visible text and
  `toHaveAccessibleDescription` on the primary button. Check a single polite
  status through a prompt edit, title correction and clearing. Check the
  ready shortcut tooltip, no stale description and the busy state during a
  held create response. Count requests and read back the task after reload.
  Activate the prompt instruction with automatic titles and verify focus.
  Check 1280 px and the 767/768 px boundary with a fine pointer.
- **provider** and **preparation**. The highest risk is a false branch prompt.
  Disable the fixture plugin with a selected branch. Scope the existing
  duplicate-text locator to the row and assert the footer separately.
  In Improve Kandev, check the footer before and after releasing preparation
  and after a failed attempt. Check Retry keeps the typed draft. A banner
  elsewhere cannot prove the footer. Record zero blocked shortcut requests.
- **phone**. Replace the simulated hover in the touch test. Inspect before
  tapping, after cancellation and after reopening. Tap the hint and verify title focus and draft retention. Compare controls and status bounds with the unobscured viewport.
  Check the configured Pixel 5 size and 568 x 320 landscape.
  Simulate 520, 519 and 330 px visual heights. Check a
  panned keyboard, visible caret, body scrolling, alternate actions and
  44 px hit targets. Keep the single request and reloaded task assertions.
- **long-reason**. Use the existing locked workflow fixture. Remove any
  conflicting source as in its replacement test. Check wrapping at 390 px
  and with a short viewport. Check the credential link by touch. Inspect
  light and dark captures, enlarged text and a longer translation.

For every visual scenario follow the [UI review](../../../.agents/skills/qa/references/ui-review.md).
Save private captures, geometry, accessibility observations and logs for
each surface. Inspect changes with a screen reader for repeated announcements
and focus loss. Label keyboard simulation accurately. Record simplicity and
visual quality separately. Record the revision and hashes with each attempt.

## Files likely touched

Under `apps/web/components/`, change `task-create-dialog-footer.tsx`,
`task-create-dialog-footer-slot.tsx`, `task-create-dialog-prop-builders.ts`,
`improve-kandev-dialog-create.tsx` and the footer and prop builder tests.
Update the input handle in `task-create-dialog-types.ts` and `task-create-dialog-selectors.tsx`. Add `task-create-dialog-footer-state.ts`. Extend the six browser suites
in the [plan](plan.md#e2e-tests). The scenario inputs include their shared
dependencies. Update inputs if file boundaries change.

## Dependencies

None.

## Risks

The compact footer can clip the editor. Duplicate status and tooltip text
can also hide an accessibility regression in a page-wide text assertion.

## Parallelism

Sequential.

## Inputs

Use the [requirements](../../specs/tasks/requirements/task-create-disabled-reason.md),
[design](../../specs/tasks/system-design/task-create-disabled-reason.md) and
existing recovery panel as the reference for inline status.

## Results

The first design passed the original checks. A user could not identify the
plain line between Cancel and Start in portrait mode. The new touch test
failed on that version because there was no control to focus the title.
The second attempt checks the revised footer and preserves the earlier proof.
The combined Chromium runner received SIGTERM. Its log shows all 18 Improve
Kandev cases passed before interruption. The nine task cases and the four
changed preparation and fork cases ran separately for confirmation.

All attempts use the working tree at the listed revision. The digest includes
the uncommitted inputs. The logs and captures are local to the test host.

The standard Vite transform exceeded the 4 GB limit. The browser runs used
the managed host runner with `--no-build`, the built Go fixtures, esbuild for
the application JavaScript and Vite for the HTML and styles. The test build
script is in the desktop evidence. It did not change production build settings.
The initial server inherited the host configuration. Starting it in an isolated
environment and loading the Nix Chromium libraries resolved the startup failures.

The phone checks used Chromium touch emulation and a simulated visual viewport.
A separate Guidepup virtual screen reader check used French and dark mode.
It observed one polite title instruction when the title was cleared and no
repeat during prompt edits. Physical devices and native speech were not tested.

After the base branch extracted the worktree notice, the first browser
run stopped before testing because the runner needed a new SSO fixture.
Rebuilding the backend and fixtures fixed setup. Attempt 3 covers the
shared notice and the revised footer together on desktop and emulated phones.

```json
[
  {
    "id": "causes",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "Before the change the provider cases returned the branch prompt. The four Vitest suites now pass 108 checks including readiness, priorities, busy state, native submit and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/causes-red.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/vitest.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/lint.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/typecheck.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/i18n.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/causes-red.txt": "8a94136ded7bf1690f56096a197bad61f6add5ca6a445757f4055bbbcf1c0edb",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/vitest.txt": "bb490bf634017a3af15bebc1fb44f488d48cf465bb165eff7f6092250b0cef3b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/lint.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/typecheck.txt": "7847c32ab07698b912bcff016da3c2672b93f2b23b2ca4849469ef3e858fd955",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/i18n.txt": "d29194e40aef72e8f3d03ac964684471961d988c26d15f29eba4377f01740fff"
    }
  },
  {
    "id": "desktop",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "The initial render probe failed without hover. Chromium now exposes the current reason on the primary button at 767, 768 and 1280 px. Editing preserves focus. A blocked shortcut sent zero requests. One corrected start persisted after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.2EtUZXJi.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/title-red.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/title-green.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/small-build.mjs",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/small-verified.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.2EtUZXJi.log": "accc6336e2b65c49ca46ed3423f8b2d197628429350d2569ba45e13c0ce0d5ae",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/title-red.txt": "24a6d55c2b5fc1db1a7461ec55dc34f3526a6a39f2d43cadc6276302c636b0e0",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/title-green.txt": "9eae212eb8f1bf9d9ac4f21f5bdcee21818215cfb775f875903f9761a5884acd",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/small-build.mjs": "6f9b17f4b6e50e0d40202d58dd431b356d78df4a04e9a3509270057678a46a90",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/small-verified.txt": "395b9697cc6277b9a1384c821d0017609cd3a599fc0abedd666cc185d7cb302b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/create-task-disabled-tooltip--empty.png": "58eb6c825b8a83186bd381a0fded5a7560150b64922b50d020a34b0db8a30ed0",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/create-task-disabled-tooltip--blocked.png": "d44711f0a1f5d48fd0326c88265fb51322060a8a9eaefa0869864134ae6633a1",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/agent-generated-task-titles--auto-title.png": "f4522fed47ec51f15cc5dda25521b1fed78892e4155a4942af8196a3792b878f",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/create-task-disabled-tooltip--ready.png": "5cc57192ef8c721dc7213b88bbfd43071a8180c1b0954c5fdcfe94ac6ab713dc",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/create-task-disabled-tooltip--starting.png": "f7c85254914859d934af1bc1b0f844659557af1054d5744e01eeb91caff8e6d7"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/create-task-disabled-tooltip--empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "A new manual draft immediately asks for its title.",
        "visual_verdict": "pass",
        "visual": "The instruction stands out above the muted workspace hint."
      },
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/create-task-disabled-tooltip--blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Adding a prompt keeps the same next step.",
        "visual_verdict": "pass",
        "visual": "The focused prompt and disabled Start task are both in view."
      },
      "desktop/auto-title": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/agent-generated-task-titles--auto-title.png",
        "simplicity_verdict": "pass",
        "simplicity": "The hint asks for the prompt when the title field is hidden.",
        "visual_verdict": "pass",
        "visual": "The hint and Start Plan Mode fit the footer."
      },
      "desktop/ready": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/create-task-disabled-tooltip--ready.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completing the draft clears the description and restores the shortcut.",
        "visual_verdict": "pass",
        "visual": "The enabled action stays right aligned."
      },
      "desktop/starting": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/create-task-disabled-tooltip--starting.png",
        "simplicity_verdict": "pass",
        "simplicity": "The in-flight button shows progress without old advice.",
        "visual_verdict": "pass",
        "visual": "The spinner and progress label fit the group."
      }
    }
  },
  {
    "id": "provider",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.2EtUZXJi.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.2EtUZXJi.log": "accc6336e2b65c49ca46ed3423f8b2d197628429350d2569ba45e13c0ce0d5ae",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/plugin-repository-task-create--provider-unavailable.png": "6f82eb084eb14760d12c4c20862a51a248d1824412b05e175fa6008b2ff13146"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/provider-unavailable": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/plugin-repository-task-create--provider-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reason directs users to the connection. Retry and Settings stay with the source.",
        "visual_verdict": "pass",
        "visual": "The footer fits the whole message and separates it from the workspace hint."
      }
    }
  },
  {
    "id": "preparation",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "The shortcut stayed blocked during preparation. Retry preserved both fields and cleared the description. Two initial fork checks matched the body and footer. Scoping them to each region verified both.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.2EtUZXJi.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop1.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.2EtUZXJi.log": "accc6336e2b65c49ca46ed3423f8b2d197628429350d2569ba45e13c0ce0d5ae",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop1.txt": "a85e4808edffb4f95ac1b8a3324aa8338ce41463c889e7284230e2d4a133cd1d",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/improve-kandev--preparing.png": "e1984092a3f9a075630472df92306a3b5c255364cfacf7ef8ca9bdb0bf5d651a",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/improve-kandev--desktop-bootstrap-retry.png": "eae5cf4af9d049fb5d73143c91a95ee6dd5773a8c4e7ab4ef066e057b4cc9cb0",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/improve-kandev--recovered.png": "0362e9170620c74c37513f34dcfadb7e1c1fe238666c2eb2a67f0e9bbcbfc355"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/preparing": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/improve-kandev--preparing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The footer names the operation while the user can type.",
        "visual_verdict": "pass",
        "visual": "The waiting message fits beside the actions."
      },
      "desktop/setup-failed": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/improve-kandev--desktop-bootstrap-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "The summary explains the failure and the form offers one Retry action.",
        "visual_verdict": "pass",
        "visual": "The failure panel and footer remain legible with the draft visible."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop2/improve-kandev--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry keeps the draft and restores submission.",
        "visual_verdict": "pass",
        "visual": "The enabled button has no stale failure text."
      }
    }
  },
  {
    "id": "phone",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "Touch cancellation made no request. After reopening, the hint and focused prompt remained accessible at simulated visual heights of 520, 519 and 330 px. A single tap after correction persisted one task. The panned and short viewport checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.hU56cxeL.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.DoUcTO0M.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.hU56cxeL.log": "30cde62706a1d9293bb66c52364e0fa6ceb9761822290a8198da3d32031e6a34",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.DoUcTO0M.log": "c7015d12ed2ff5dd1a66b1d3c3431e704c5069727df738c786378c067d47ed5c",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--mobile-create-empty.png": "793057c2109d9c5a3520f3972ccc91e18cad460ff1c2c296c9c78c1b62426f52",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--mobile-create-disabled-reason.png": "130f30196b2c85b3da15cf4089681c4d25d033d6842e8e39d3c88bd3585a6888",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--keyboard-blocked.png": "21e9f11e91f989ac39de3047db6868226d8fe390982281abea3257122451042a",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--blocked-landscape.png": "8e6f9b0620e9627e94809395e24888396baded64066011b0f89272ce34027b4e",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--mobile-create-expanded.png": "61f02c18bf8266a69575bacf3af1f3d9730a6575dc683d89e9e055c3aa75ae07",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--mobile-create-reloaded.png": "7d5e73d7387f6dd65a9f476da7a9f7cf10dae36150a2fcd423ba1c84b989efb4"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--mobile-create-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can see the missing title before tapping.",
        "visual_verdict": "pass",
        "visual": "The instruction sits between Cancel and the primary action."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--mobile-create-disabled-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The instruction remains after entering the prompt.",
        "visual_verdict": "pass",
        "visual": "The primary and secondary actions have separate full-width rows."
      },
      "phone/keyboard": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--keyboard-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can keep typing while reading the hint.",
        "visual_verdict": "pass",
        "visual": "The compact row stays above the simulated keyboard boundary."
      },
      "phone/landscape": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--blocked-landscape.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can cancel or open the compact options when enabled.",
        "visual_verdict": "pass",
        "visual": "At 568 by 320 the instruction fits above the controls."
      },
      "phone/ready": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--mobile-create-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Filling the title clears the hint and enables submission.",
        "visual_verdict": "pass",
        "visual": "Opening advanced settings keeps the actions in view."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-task-create-composition--mobile-create-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The created task is visible after reload.",
        "visual_verdict": "pass",
        "visual": "The list shows the new task without a dialog covering it."
      }
    }
  },
  {
    "id": "long-reason",
    "attempt": 1,
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "688588e5c32c1f0f14872b21844e2c1774736f77f6c2b3ac385c2c49619afdd5",
    "observed": "The phone showed the agent and executor. The credentials link opened the correct settings page. The first enlarged French check needed scrolling. Four full lines now fit at 390 by 360 px and 125% root font size. Guidepup recorded one polite title reminder through subsequent typing.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.hU56cxeL.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.DepP9Ges.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.DoUcTO0M.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/reader2-probe.ts",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/dark-fr-125.png",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/final-dark-fr-125.png",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/final-dark-fr-large.png"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.hU56cxeL.log": "30cde62706a1d9293bb66c52364e0fa6ceb9761822290a8198da3d32031e6a34",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.DepP9Ges.log": "6766f64391c79144bdb3b2848276fe8707236071d6e3dadc2832f7f1c1525099",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.DoUcTO0M.log": "c7015d12ed2ff5dd1a66b1d3c3431e704c5069727df738c786378c067d47ed5c",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/reader2-probe.ts": "f61337f2a624f160b49a3c04b43b2018713369eb94683f1a7664b2feb78af56f",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/dark-fr-125.png": "63620e7d854dfe381f3a3cc3cb1a33414e78342f5e1c3f83af5226b3c19079fe",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/final-dark-fr-125.png": "3ee4edc0b2b8e54243a2bcf303e1d1a6ca4d698b8d14be469c15fda3f5b86448",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/final-dark-fr-large.png": "6da15effd028c0f0b7204c2f89718b28a3255197c0881187092c0b6a81be08ac",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-create-task-agent-compatibility--long-reason.png": "51f7150160e728ae38d1433b32a8ec1607bf1b78ded2f4f92db9ef67effe3764",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-create-task-agent-compatibility--compact-long-reason.png": "db9c656939d442f4aac4eed9b743e94e84836cb6d0d13ebcef4ad4041f6fe17d"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "phone/long-reason": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-create-task-agent-compatibility--long-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The instruction names the affected profile and where to configure credentials.",
        "visual_verdict": "pass",
        "visual": "The message wraps above Start task without widening the page."
      },
      "phone/compact-long-reason": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone2/mobile-create-task-agent-compatibility--compact-long-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The credential link remains reachable in the scrollable form.",
        "visual_verdict": "pass",
        "visual": "The compact actions and wrapped explanation fit within 360 px of height."
      }
    }
  },
  {
    "id": "causes",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "Before the change the provider cases returned the branch prompt. The six Vitest suites now pass 137 checks including readiness, priorities, busy state, native submit and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/causes-red.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/vitest-v3.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/lint-v2.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/typecheck-v3.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/i18n-v3.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/causes-red.txt": "8a94136ded7bf1690f56096a197bad61f6add5ca6a445757f4055bbbcf1c0edb",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/vitest-v3.txt": "99a0bcd5accfea057a4e024479991006a87f7588122326095357890efda31e00",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/lint-v2.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/typecheck-v3.txt": "7847c32ab07698b912bcff016da3c2672b93f2b23b2ca4849469ef3e858fd955",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/i18n-v3.txt": "d29194e40aef72e8f3d03ac964684471961d988c26d15f29eba4377f01740fff"
    }
  },
  {
    "id": "desktop",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "The initial render probe failed without hover. Chromium now exposes the current reason on the primary button at 767, 768 and 1280 px. The desktop dropdown was taller than the adjacent button. Both now measure 28 px. Editing preserves focus. A blocked shortcut sent zero requests. One corrected start persisted after reload.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.AwitkXgK.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/title-red.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/title-green.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/measure-v3.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v3/create-task-disabled-tooltip--blocked.png",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/aligned.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/small-build.mjs",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/build-v4.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.AwitkXgK.log": "06af61e9245613592edd1657dd811a7e7b7b6e7816a9fd08a11a70b7ced085c0",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/title-red.txt": "24a6d55c2b5fc1db1a7461ec55dc34f3526a6a39f2d43cadc6276302c636b0e0",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/title-green.txt": "9eae212eb8f1bf9d9ac4f21f5bdcee21818215cfb775f875903f9761a5884acd",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/measure-v3.txt": "fa37fc430bede85333025185df100e4da1cf4e2bb946f8b474278c861041ca83",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v3/create-task-disabled-tooltip--blocked.png": "cd627667907d92e7d6cc5d8354719a5c01f5dc73d4682dee8cafe87ec8e75cbb",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/aligned.txt": "9bb1dd7250ccec10af6052dfc6e9d7bd2cc68c271bee51e7a031e58c42f0a7a3",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/small-build.mjs": "6f9b17f4b6e50e0d40202d58dd431b356d78df4a04e9a3509270057678a46a90",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/build-v4.txt": "d301057d70f04cda4d62755ab5f8ddcaf556fcc61143c799788c4cfcb37cddbc",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/create-task-disabled-tooltip--empty.png": "f117bec5b6c9683cb41bb6f0b0295d300fdd562e7563df1675d3e147c4333062",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/create-task-disabled-tooltip--blocked.png": "2a26c3dbd9d49ae9e749aa851506e80bd635b5f5b71ac4aacd37f2e58db52ea8",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/agent-generated-task-titles--auto-title.png": "7038b0ac683abe15b58a46319798492f7d64ceabcb545a14304363d0ac4e845b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/create-task-disabled-tooltip--ready.png": "05a941aef52b52a2ca35f1b5c89d6d4b31a9313cd6f971a7b0b821ecd33d0034",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/create-task-disabled-tooltip--starting.png": "ea39e54b6bfdb2ebc86cbc42dfaedd0c68934cd01c2cf6c49cc2803671c61fce"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/create-task-disabled-tooltip--empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "A new manual draft immediately asks for its title.",
        "visual_verdict": "pass",
        "visual": "The instruction stands out above the muted workspace hint."
      },
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/create-task-disabled-tooltip--blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Adding a prompt keeps the same next step.",
        "visual_verdict": "pass",
        "visual": "The focused prompt and disabled Start task are both in view."
      },
      "desktop/auto-title": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/agent-generated-task-titles--auto-title.png",
        "simplicity_verdict": "pass",
        "simplicity": "Activating the hint moved focus into the prompt with automatic titles enabled.",
        "visual_verdict": "pass",
        "visual": "The hint and Start Plan Mode fit the footer."
      },
      "desktop/ready": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/create-task-disabled-tooltip--ready.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completing the draft clears the description and restores the shortcut.",
        "visual_verdict": "pass",
        "visual": "The enabled action stays right aligned."
      },
      "desktop/starting": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/create-task-disabled-tooltip--starting.png",
        "simplicity_verdict": "pass",
        "simplicity": "The in-flight button shows progress without old advice.",
        "visual_verdict": "pass",
        "visual": "The spinner and progress label fit the group."
      }
    }
  },
  {
    "id": "provider",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.AwitkXgK.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.AwitkXgK.log": "06af61e9245613592edd1657dd811a7e7b7b6e7816a9fd08a11a70b7ced085c0",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/plugin-repository-task-create--provider-unavailable.png": "f5e814d58e4041c2d1cefac7ff1cd84f8155a397a5a2f644f9736bff39c096b5"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/provider-unavailable": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop-v4/plugin-repository-task-create--provider-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reason directs users to the connection. Retry and Settings stay with the source.",
        "visual_verdict": "pass",
        "visual": "The footer fits the whole message and separates it from the workspace hint."
      }
    }
  },
  {
    "id": "preparation",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "The shortcut stayed blocked during preparation. Retry preserved both fields and cleared the description. Two initial fork checks matched the body and footer. Scoping them to each region verified both.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.93Hrvufx.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.RhH0NIl7.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop1.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.93Hrvufx.log": "0fe215a4b9da4a640d0c10cf9044f1190371893fb69738d70d57356f21ef018a",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.RhH0NIl7.log": "9ec70c979655e71ac82614f3b68f41cc8cea11f6b4e05ccaf4a90d0576661aac",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/desktop1.txt": "a85e4808edffb4f95ac1b8a3324aa8338ce41463c889e7284230e2d4a133cd1d",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/prep-v4/improve-kandev--preparing.png": "82bd12b8d29f4a173ec0c063f670cc481c81f3c8f9ffa6b4faa5c911c99d94a4",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/prep-v4/improve-kandev--desktop-bootstrap-retry.png": "610bff372bcfd67e6fe1f6d0f2441919f3d23a8f881e4679921fdfedbd6dc1c9",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/prep-v4/improve-kandev--recovered.png": "0362e9170620c74c37513f34dcfadb7e1c1fe238666c2eb2a67f0e9bbcbfc355"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/preparing": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/prep-v4/improve-kandev--preparing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The footer names the operation while the user can type.",
        "visual_verdict": "pass",
        "visual": "The waiting message fits beside the actions."
      },
      "desktop/setup-failed": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/prep-v4/improve-kandev--desktop-bootstrap-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "The summary explains the failure and the form offers one Retry action.",
        "visual_verdict": "pass",
        "visual": "The failure panel and footer remain legible with the draft visible."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/prep-v4/improve-kandev--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry keeps the draft and restores submission.",
        "visual_verdict": "pass",
        "visual": "The enabled button has no stale failure text."
      }
    }
  },
  {
    "id": "phone",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "Tapping the title instruction focused the title without submitting or clearing the prompt. A separate portrait check scrolled the hidden title back into view. Cancellation made no request. After reopening, the hint and focused prompt remained accessible at simulated visual heights of 520, 519 and 330 px. A single tap after correction persisted one task. The panned and short viewport checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.PXMK5qLq.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.oRi1Gm8D.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/revised-red.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/offscreen-v3.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/scroll-v3.cjs",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/v3-390-blank.png",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/v3-390-prompt.png",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/v3-320-keyboard.png"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.PXMK5qLq.log": "65e32af503b2c75d5b1ccb4cc2cf2a7381c2eefb6d3652ab2b536d7cc91bc7f6",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.oRi1Gm8D.log": "9479b8798fa56a3713bf8b9e60f192edfcfdcd147d9e0cb573b07b6d0100abe3",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/revised-red.txt": "ba65a7a41f1b9feaf9f92cb6202534a6e475a470bc5cce5868a84b0b45855e6b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/offscreen-v3.txt": "110e4fd3047c2c911b6e770574a1a4fd18532d284dea712244cebad50c711492",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/scroll-v3.cjs": "fd3a1993f8f7a79d6d428a1129b85acf52c526b06a4d2d50b81906b661831d7d",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/v3-390-blank.png": "192824145dd680a7751d53c04d6fed5e14d77ec4d8ca93c75f8ce4d67a2c4e60",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/v3-390-prompt.png": "ac0c5a619d28b085f86020571e306c379d2ec78fa0fccae9afac239a5eca2196",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/v3-320-keyboard.png": "de0ca391fe22a53418fd2b7d4591188ca765643962504e8d0bee9fd4c2c086b7",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--mobile-create-empty.png": "639adebbb4d2b519509d2b1c39436002521c8c2984c579bafb35d1781287c311",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--mobile-create-disabled-reason.png": "bc746f330d6ca55c38c982a72503d23b5cde8816e0055cfee49e503fedeae133",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--keyboard-blocked.png": "4bde7228f69732a41855a2074334a452f4b7b4e6d86ea2b3adccf8974648cedf",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--blocked-landscape.png": "934889a83f01bb589428fe41dc824aa330b59f1060a089bae2e5a920f84192bd",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--mobile-create-expanded.png": "c77789b094b5cf06d02e1b49de8a9203921e34e93d9974ce82f6bc75c7b6eb5b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--mobile-create-reloaded.png": "74310e57c823928199c9462df84372bbc4e3f641410dfa832e38f84f831681ae"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--mobile-create-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can see the missing title before tapping.",
        "visual_verdict": "pass",
        "visual": "The tinted instruction sits above the shared Cancel and start row."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--mobile-create-disabled-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The instruction remains after entering the prompt.",
        "visual_verdict": "pass",
        "visual": "The two short rows keep the primary and secondary actions together."
      },
      "phone/keyboard": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--keyboard-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can keep typing while reading the hint.",
        "visual_verdict": "pass",
        "visual": "The compact row stays above the simulated keyboard boundary."
      },
      "phone/landscape": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--blocked-landscape.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can cancel or open the compact options when enabled.",
        "visual_verdict": "pass",
        "visual": "At 568 by 320 the instruction fits above the controls."
      },
      "phone/ready": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--mobile-create-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Filling the title clears the hint and enables submission.",
        "visual_verdict": "pass",
        "visual": "Opening advanced settings keeps the actions in view."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-task-create-composition--mobile-create-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The created task is visible after reload.",
        "visual_verdict": "pass",
        "visual": "The list shows the new task without a dialog covering it."
      }
    }
  },
  {
    "id": "long-reason",
    "attempt": 2,
    "resolution": "Rechecked after the portrait redesign. The title and prompt instructions now focus the field. The primary action shares a row with Cancel.",
    "revision": "443305d47a3163850688179355581d279712b78d",
    "digest": "56392dd60e74df7b686fbd8f76fed4b594f510eef08c3678192d5ababdd9cc75",
    "observed": "The phone showed the agent and executor. The credentials link opened the correct settings page. The first enlarged French check needed scrolling. Five full lines now fit at 390 by 360 px and 125% root font size. Guidepup recorded one polite title reminder through subsequent typing.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.PXMK5qLq.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.DepP9Ges.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.oRi1Gm8D.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/reader-v4-probe.ts",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/dark-fr-125.png",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/revised-dark-fr-125.png",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/revised-dark-fr-large.png"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.PXMK5qLq.log": "65e32af503b2c75d5b1ccb4cc2cf2a7381c2eefb6d3652ab2b536d7cc91bc7f6",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.DepP9Ges.log": "6766f64391c79144bdb3b2848276fe8707236071d6e3dadc2832f7f1c1525099",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.oRi1Gm8D.log": "9479b8798fa56a3713bf8b9e60f192edfcfdcd147d9e0cb573b07b6d0100abe3",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/reader-v4-probe.ts": "c3e67908509d7687d8d470dd75c11179ce7dd46d2322872c481920c92cfd550b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/dark-fr-125.png": "63620e7d854dfe381f3a3cc3cb1a33414e78342f5e1c3f83af5226b3c19079fe",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/revised-dark-fr-125.png": "fff219992a9c0658144726a2c1fc088bd5dea5d65bdd5c24993cbc511f5ee91a",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/revised-dark-fr-large.png": "7626f599520ca58d59f525850977d7f06fd1c9ca1eb425e6e651eaee0b6d860f",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-create-task-agent-compatibility--long-reason.png": "cb8d1d95a9c1cb7d609bacfd7e6199272a10cfe4c9402f1c3d6c3e821b82b643",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-create-task-agent-compatibility--compact-long-reason.png": "da9fb15328f0cc9a4ab17815c6ea213c6af3ab93b661e2fe86019c1d6db15a92"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "phone/long-reason": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-create-task-agent-compatibility--long-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The instruction names the affected profile and where to configure credentials.",
        "visual_verdict": "pass",
        "visual": "The message wraps above Start task without widening the page."
      },
      "phone/compact-long-reason": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/phone-v4/mobile-create-task-agent-compatibility--compact-long-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The credential link remains reachable in the scrollable form.",
        "visual_verdict": "pass",
        "visual": "The compact actions and wrapped explanation fit within 360 px of height."
      }
    }
  },
  {
    "id": "causes",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "Before the change the provider cases returned the branch prompt. The six Vitest suites now pass 137 checks including readiness, priorities, busy state, native submit and composition.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-units.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-lint.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-types.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-i18n.txt"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-units.txt": "cc79f736a2be05815536ca6c04f961b33144f8ce8e1c3fbe72a7b624c5371298",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-lint.txt": "382f3e6cee770e8dd99f2681ec7a89dacc2933d5ae61b6d84ccba915cfa457a2",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-types.txt": "f917407d3a134f14eec70ecf3aaab80edcf7af6216502deedc11a76ed2336638",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-i18n.txt": "277ae6f69cc80bc1b43327a82471082dc03dd57dd2cc7bf11900308e95e44707"
    }
  },
  {
    "id": "desktop",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "The missing title and prompt actions focus the correct fields. The submit button, menu and worktree notice align when ready. Blocked starts send no request. One corrected start persists.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.r814ygcp.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-new-build.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-backend.txt",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/small-build.mjs"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.r814ygcp.log": "ca304055eeced29371de8e83fa71fb888a8951b89e6c76504aadceccafc081d5",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-new-build.txt": "57390bcc367725c1089f6972106f2ee4ba1a61ec8a451c923d82f13195438a52",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/pr-backend.txt": "35a366794383666849b5e0c4c593a4d2efdb09d44609076503df56b63dd20f45",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/small-build.mjs": "6f9b17f4b6e50e0d40202d58dd431b356d78df4a04e9a3509270057678a46a90",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/create-task-disabled-tooltip--empty.png": "0d39e8b35f6c7e1ce3bd14ddf3a76605e49f9cc5892d77bb62929d06b968cc4e",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/create-task-disabled-tooltip--blocked.png": "3309483c72f91b2aa3df0e6d663a3bd9766f6b9e32b8d5a9b83016acb3b9151a",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/agent-generated-task-titles--auto-title.png": "356ac05521c78db93e20e97ac20b10ad858db82bafae23901e38bb84ff848200",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/create-task-disabled-tooltip--ready.png": "043e65c72dc50d97e6af6dba65774df405a6c14b4ff4683badd917ff498cba12",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/create-task-disabled-tooltip--starting.png": "3836a60339ee1810d9aa72864b591136586704c42674bd056efd70d3a87f2e81"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/empty": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/create-task-disabled-tooltip--empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "A new manual draft immediately asks for its title.",
        "visual_verdict": "pass",
        "visual": "The instruction stands out above the muted workspace hint."
      },
      "desktop/blocked": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/create-task-disabled-tooltip--blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Adding a prompt keeps the same next step.",
        "visual_verdict": "pass",
        "visual": "The focused prompt and disabled Start task are both in view."
      },
      "desktop/auto-title": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/agent-generated-task-titles--auto-title.png",
        "simplicity_verdict": "pass",
        "simplicity": "Activating the hint moved focus into the prompt with automatic titles enabled.",
        "visual_verdict": "pass",
        "visual": "The hint and Start Plan Mode fit the footer."
      },
      "desktop/ready": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/create-task-disabled-tooltip--ready.png",
        "simplicity_verdict": "pass",
        "simplicity": "Completing the draft clears the description and restores the shortcut.",
        "visual_verdict": "pass",
        "visual": "The enabled action stays right aligned."
      },
      "desktop/starting": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/create-task-disabled-tooltip--starting.png",
        "simplicity_verdict": "pass",
        "simplicity": "The in-flight button shows progress without old advice.",
        "visual_verdict": "pass",
        "visual": "The spinner and progress label fit the group."
      }
    }
  },
  {
    "id": "provider",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "Disabling the fixture plugin retained the repository and branch. The action described the provider failure and the server rejected creation. No task persisted.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.r814ygcp.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.r814ygcp.log": "ca304055eeced29371de8e83fa71fb888a8951b89e6c76504aadceccafc081d5",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/plugin-repository-task-create--provider-unavailable.png": "9e59a1f72fdd3dfc45a6f6d6dde66ef3278cbdbdd02cff4415d05c15774226d7"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/provider-unavailable": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/plugin-repository-task-create--provider-unavailable.png",
        "simplicity_verdict": "pass",
        "simplicity": "The reason directs users to the connection. Retry and Settings stay with the source.",
        "visual_verdict": "pass",
        "visual": "The footer fits the whole message and separates it from the workspace hint."
      }
    }
  },
  {
    "id": "preparation",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "Setup and failure reasons stayed visible. Retry preserved both fields and cleared the description. The blocked shortcut sent no request.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.r814ygcp.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.r814ygcp.log": "ca304055eeced29371de8e83fa71fb888a8951b89e6c76504aadceccafc081d5",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/improve-kandev--preparing.png": "9f8d325d234b5a85bd3354b19db687a7c13aadedb96767f2e38d1ac58c1cc7b6",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/improve-kandev--desktop-bootstrap-retry.png": "0da717d04011623c1cc2f20681a53384bf7ddb5bcb238c82d813f002c05924ba",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/improve-kandev--recovered.png": "22804e2c630814b7728692e8b03f6c6a655170294a222e2b98791ce0608a092d"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "desktop/preparing": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/improve-kandev--preparing.png",
        "simplicity_verdict": "pass",
        "simplicity": "The footer names the operation while the user can type.",
        "visual_verdict": "pass",
        "visual": "The waiting message fits beside the actions."
      },
      "desktop/setup-failed": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/improve-kandev--desktop-bootstrap-retry.png",
        "simplicity_verdict": "pass",
        "simplicity": "The summary explains the failure and the form offers one Retry action.",
        "visual_verdict": "pass",
        "visual": "The failure panel and footer remain legible with the draft visible."
      },
      "desktop/recovered": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-desktop/improve-kandev--recovered.png",
        "simplicity_verdict": "pass",
        "simplicity": "Retry keeps the draft and restores submission.",
        "visual_verdict": "pass",
        "visual": "The enabled button has no stale failure text."
      }
    }
  },
  {
    "id": "phone",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "The title action preserved the typed prompt and focused the title. The message cleared when ready, and the worktree notice remained accessible. Keyboard, landscape, persistence and cancellation checks passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.nfhgvYw1.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.vgvnysRX.log"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.nfhgvYw1.log": "2b01766bc26b1143553b6ec57a52d3527b627021dac1e14a3bfbc8064dda9c72",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.vgvnysRX.log": "e6bdd14dbfe972df17cc6a6132b1960259ce87431f80ec5c27ae95ef07f14fb9",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--mobile-create-empty.png": "4e380595657bfaf5926fd27a0f8f92fd9fe2f8bebeab86a7b780fd45d486f058",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--mobile-create-disabled-reason.png": "7cf27ec6010247c713dac48ca71914b919b7ca804729237a22061884692c9dde",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--keyboard-blocked.png": "4bde7228f69732a41855a2074334a452f4b7b4e6d86ea2b3adccf8974648cedf",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--blocked-landscape.png": "7444fbf17401c873df75445186eb3b5e425995acf51fd10eb5e9ef46851185fa",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--mobile-create-expanded.png": "be0fc8b92ef2d8395978a0636668ebcbd429aefff297d9e064c835f9ac6c6904",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--mobile-create-reloaded.png": "2ec69f6d41be513b467cae2f985bb4f4f60158c0cae3081d53cc019ed94878c9"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "phone/empty": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--mobile-create-empty.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can see the missing title before tapping.",
        "visual_verdict": "pass",
        "visual": "The tinted instruction sits above the shared Cancel and start row."
      },
      "phone/blocked": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--mobile-create-disabled-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The instruction remains after entering the prompt.",
        "visual_verdict": "pass",
        "visual": "The two short rows keep the primary and secondary actions together."
      },
      "phone/keyboard": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--keyboard-blocked.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can keep typing while reading the hint.",
        "visual_verdict": "pass",
        "visual": "The compact row stays above the simulated keyboard boundary."
      },
      "phone/landscape": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--blocked-landscape.png",
        "simplicity_verdict": "pass",
        "simplicity": "Users can cancel or open the compact options when enabled.",
        "visual_verdict": "pass",
        "visual": "At 568 by 320 the instruction fits above the controls."
      },
      "phone/ready": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--mobile-create-expanded.png",
        "simplicity_verdict": "pass",
        "simplicity": "Filling the title clears the hint and enables submission.",
        "visual_verdict": "pass",
        "visual": "Opening advanced settings keeps the actions in view."
      },
      "phone/reloaded": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-task-create-composition--mobile-create-reloaded.png",
        "simplicity_verdict": "pass",
        "simplicity": "The created task is visible after reload.",
        "visual_verdict": "pass",
        "visual": "The list shows the new task without a dialog covering it."
      }
    }
  },
  {
    "id": "long-reason",
    "attempt": 3,
    "resolution": "Rechecked on the current main branch with the shared worktree notice.",
    "revision": "53e9dccbfb7f8e77467ba3f4b23700da1d642b49",
    "digest": "b230a57302fa6d2fa8cd45ac219bbddcb0a2acab4246179ad97899f5585bacaa",
    "observed": "The credentials message fit in five lines at 125% with French copy. A virtual screen reader announced the title instruction once. The credentials link opened settings.",
    "evidence": [
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.nfhgvYw1.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.vgvnysRX.log",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-reader-probe.ts",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-reader-dark-fr-125.png",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-reader-dark-fr-large.png"
    ],
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.nfhgvYw1.log": "2b01766bc26b1143553b6ec57a52d3527b627021dac1e14a3bfbc8064dda9c72",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/kandev-run.e2e.vgvnysRX.log": "e6bdd14dbfe972df17cc6a6132b1960259ce87431f80ec5c27ae95ef07f14fb9",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-reader-probe.ts": "fea0d285ae51b6aeee5a90d3918ef953f5add40326328d73ce1fa25db0283f27",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-reader-dark-fr-125.png": "019a7b48b464648f0343380a9db08b0d5e27edb0c8f4df2561147c4527e39f0b",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-reader-dark-fr-large.png": "a106539356e39a09c0988ba74ced6d4e96e21e8898b597b9631e57b539ae3b66",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-create-task-agent-compatibility--long-reason.png": "2acf561994990626df2b852abc0ba8e808be28eb3a1cdb4cd245fac30e48c054",
      "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-create-task-agent-compatibility--compact-long-reason.png": "c102f4afad0c7fb42058ade8ee6ae9353b7748c36986fba9386c88de6f161dd2"
    },
    "proof_environment": "Local Chromium with the host E2E backend and a memory-limited test bundle",
    "simulated_provider": true,
    "review": {
      "phone/long-reason": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-create-task-agent-compatibility--long-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The instruction names the affected profile and where to configure credentials.",
        "visual_verdict": "pass",
        "visual": "The message wraps above Start task without widening the page."
      },
      "phone/compact-long-reason": {
        "capture": "~/.cache/kdev-control/runs/task-create-disabled-dfb179f1/green-phone/mobile-create-task-agent-compatibility--compact-long-reason.png",
        "simplicity_verdict": "pass",
        "simplicity": "The credential link remains reachable in the scrollable form.",
        "visual_verdict": "pass",
        "visual": "The compact actions and wrapped explanation fit within 360 px of height."
      }
    }
  }
]
```
