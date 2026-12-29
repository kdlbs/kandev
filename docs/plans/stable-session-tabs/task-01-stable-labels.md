---
id: "01-stable-labels"
specification_version: 1
title: "Show the running model before a session is opened"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-SESSION-MODEL-LABELS-001
acceptance_criteria:
  - AC-UI-SESSION-MODEL-LABELS-001.1
  - AC-UI-SESSION-MODEL-LABELS-001.4
system_design:
  - ../../specs/ui/system-design/session-model-labels.md
---

# Task 01: Show the running model before a session is opened

## Summary

Use the persisted model for unnamed sessions wherever sessions are listed. Opening
a session then no longer changes its label.

## In scope

- Title selection, panel title and the shared switcher titles hook.
- Desktop tabs, preview tabs, reopen menu and phone session list.

## Out of scope

- Named label composition, stored names and reasoning effort.
- Tab order and focus.

## Acceptance

- An unopened unnamed session shows its persisted model on every listed surface.
- Hydrating the same model does not change the label. A real model switch does.
- Without a known model, each surface keeps its profile fallback.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview) for AC-UI-SESSION-MODEL-LABELS-001.1, AC-UI-SESSION-MODEL-LABELS-001.4.

```text
UI-01: Task tabs just after page load, no Agent tab opened yet
Before        [* 2 Sonnet 5.6] [3 6.3 Astra Medium] [1 6.2 Sol Max]
After focus   [* 2 Sonnet 5.6] [3 6.3 Astra Medium] [1 6 Luna]      <- name changed
Fixed, both   [* 2 Sonnet 5.6] [3 6.2 Sol]          [1 6 Luna]

UI-02: Phone Sessions drawer, same task
+----------------------------------+
| Sessions                         |
| 1 6 Luna                   Idle  |
| 2 Sonnet 5.6               Idle  |
| 3 6.2 Sol                  Idle  |
+----------------------------------+
```

## Scenarios

```json
{
  "version": 1,
  "deleted": ["apps/web/components/task/use-named-session-titles.ts"],
  "inputs": [
    "apps/web/components/task/session-tab-title.ts",
    "apps/web/components/task/use-session-titles.ts",
    "apps/web/components/task/session-reopen-menu.tsx",
    "apps/web/components/task/preview-session-tabs.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.tsx",
    "apps/web/components/task/session-tab.tsx",
    "apps/web/components/task/dockview-shared.tsx",
    "apps/web/components/task/dockview-panel-content.tsx",
    "apps/web/lib/state/slices/session-runtime/model-hydration.ts",
    "apps/web/components/task/session-tab-title.test.ts",
    "apps/web/components/task/preview-session-tabs.test.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section.test.tsx",
    "apps/web/components/task/session-reopen-menu.test.tsx",
    "apps/web/components/task/dockview-shared.test.tsx",
    "apps/web/components/task/visible-session-demand.test.tsx",
    "apps/web/components/task/mobile/mobile-sessions-section-shutdown.test.tsx",
    "apps/web/components/task/chat/messages/sender-task-badge.test.tsx",
    "apps/web/e2e/helpers/multi-session-task.ts",
    "apps/web/e2e/tests/session/session-tab-rename.spec.ts",
    "apps/web/e2e/tests/kanban/preview-session-tabs.spec.ts",
    "apps/web/e2e/tests/session/mobile-session-unicode-name.spec.ts"
  ],
  "scenarios": [
    {
      "id": "label-selection",
      "ac": [
        "AC-UI-SESSION-MODEL-LABELS-001.1",
        "AC-UI-SESSION-MODEL-LABELS-001.4"
      ],
      "owner": "01-stable-labels",
      "setup": "An unnamed session with profile label 6.2 Sol Max and persisted model 6 Luna, with no live entry",
      "action": "Select the title, hydrate the same model, switch the model, then repeat with no model metadata",
      "expected": "6 Luna before and after hydration, the new model after a switch, and the profile label when no model is known",
      "check": "Vitest selector and component assertions",
      "surfaces": []
    },
    {
      "id": "label-first-focus",
      "ac": [
        "AC-UI-SESSION-MODEL-LABELS-001.1",
        "AC-UI-SESSION-MODEL-LABELS-001.4"
      ],
      "owner": "01-stable-labels",
      "setup": "Two unnamed mock sessions, the second switched to a model other than its profile model",
      "action": "Reload with the first active, read the second label, focus it and read it again. Repeat in the preview and phone list",
      "expected": "The second label is the switched model at both reads",
      "check": "Chromium and mobile-chrome assertions with screenshots",
      "surfaces": [
        "desktop/unopened",
        "desktop/focused",
        "desktop/preview",
        "phone/sessions"
      ]
    }
  ]
}
```

## Verification

The likeliest failure is a test that reads the label only after hydration. Assert it
before the first focus.

```bash
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/session-tab-title.test.ts components/task/preview-session-tabs.test.tsx components/task/mobile/mobile-sessions-section.test.tsx components/task/session-reopen-menu.test.tsx components/task/dockview-shared.test.tsx components/task/chat/messages/sender-task-badge.test.tsx)
(cd apps/web && pnpm exec oxlint --deny-warnings components/task/session-tab-title.ts components/task/use-session-titles.ts components/task/session-reopen-menu.tsx components/task/preview-session-tabs.tsx components/task/mobile/mobile-sessions-section.tsx)
(cd apps/web && pnpm run typecheck)
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project chromium tests/session/session-tab-rename.spec.ts tests/kanban/preview-session-tabs.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/session/mobile-session-unicode-name.spec.ts
git diff --check
```

## Files likely touched

- `apps/web/components/task/session-tab-title.ts`
- `apps/web/components/task/use-session-titles.ts`
- `apps/web/components/task/session-reopen-menu.tsx`
- `apps/web/components/task/preview-session-tabs.tsx`
- `apps/web/components/task/mobile/mobile-sessions-section.tsx`
- `apps/web/components/task/session-tab-title.test.ts`
- `apps/web/components/task/preview-session-tabs.test.tsx`
- `apps/web/components/task/mobile/mobile-sessions-section.test.tsx`
- `apps/web/components/task/session-reopen-menu.test.tsx`
- `apps/web/components/task/dockview-shared.test.tsx`
- `apps/web/components/task/chat/messages/sender-task-badge.test.tsx`
- `apps/web/e2e/tests/session/session-tab-rename.spec.ts`
- `apps/web/e2e/tests/kanban/preview-session-tabs.spec.ts`
- `apps/web/e2e/tests/session/mobile-session-unicode-name.spec.ts`

## Dependencies

None

## Risks

- Existing tests may assert profile labels for unnamed sessions with model metadata.
- Unnamed message sender chips share the selector and gain the same fallback.

## Parallelism

`sequential`

## Inputs

- The linked requirement and system-design sections.
- Root cause and approach in [plan.md](plan.md).

## Results

```json
[
  {
    "id": "label-selection",
    "attempt": 1,
    "revision": "1373a115a3 plus uncommitted inputs",
    "digest": "8e51ea78b56ef9231dfff6139eef4e50c3a99284d5dc1a640ee1aef115db2cd6",
    "observed": "517 tests passed across 37 affected suites, including the persisted-model label cases in session-tab-title, preview-session-tabs, session-reopen-menu and the phone list.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/unit-recheck.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/unit-recheck.log": "8a690e96d777b762e0865ed68b84fdfa3e28d4fe281db4c85d02c2cd09d5f020"
    },
    "verdict": "pass"
  },
  {
    "id": "label-first-focus",
    "attempt": 1,
    "revision": "1373a115a3 plus uncommitted inputs",
    "digest": "8e51ea78b56ef9231dfff6139eef4e50c3a99284d5dc1a640ee1aef115db2cd6",
    "observed": "Desktop tab-rename and preview specs passed 25 of 25 in the recheck run; the phone unicode and unopened-row spec passed 3 of 3. The unopened tab read Mock Smart before and after first focus.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/desktop-recheck.log",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/phone-recheck.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/desktop-recheck.log": "24812dadaa89151faad574e98cdde48ae4536d8c39b9d7f22756ee932602b317",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/phone-recheck.log": "6f1ea3a9f258ba2a3f6c670a7b8b257365b431bd85f726709de271b059b0cfda",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/unopened.png": "406bfab75d94d797cca38b0fe649cef2beb3084423fa52b32a3fd5eb6c80d260",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/focused.png": "a48d4292a81ac931a05def170f281e9e0637d65829342785f4b202132e3e65a8",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/preview.png": "c9b11116f30d2ebb8e58b7e846d172790bc7e948a421529f6890fac19ee461a0",
      "/home/worker/.cache/kdev-control/runs/stable-session-tabs/phone-sessions.png": "e15720bedf25357964b771c1343c852b9b18fec2a87dab850bb6a13eea3ffe31"
    },
    "verdict": "pass",
    "review": {
      "desktop/unopened": {
        "capture": "/home/worker/.cache/kdev-control/runs/stable-session-tabs/unopened.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls or copy; the existing tab strip is unchanged.",
        "visual_verdict": "pass",
        "visual": "The inactive tab 2 reads Mock Smart while tab 1 Mock Fast is active; nothing is clipped."
      },
      "desktop/focused": {
        "capture": "/home/worker/.cache/kdev-control/runs/stable-session-tabs/focused.png",
        "simplicity_verdict": "pass",
        "simplicity": "No new controls or copy; the existing tab strip is unchanged.",
        "visual_verdict": "pass",
        "visual": "Tab 2 is active and still reads Mock Smart in the same position."
      },
      "desktop/preview": {
        "capture": "/home/worker/.cache/kdev-control/runs/stable-session-tabs/preview.png",
        "simplicity_verdict": "pass",
        "simplicity": "The preview keeps its existing tabs.",
        "visual_verdict": "pass",
        "visual": "The preview tabs read Mock Smart and Mock Fast, matching the task page."
      },
      "phone/sessions": {
        "capture": "/home/worker/.cache/kdev-control/runs/stable-session-tabs/phone-sessions.png",
        "simplicity_verdict": "pass",
        "simplicity": "The Sessions drawer keeps its composition.",
        "visual_verdict": "pass",
        "visual": "Rows read Mock Smart and Mock Fast with status and menu fully visible."
      }
    }
  }
]
```
