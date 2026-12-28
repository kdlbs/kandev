---
id: "01-ime-submit"
specification_version: 1
title: "Submit the chat composer once during IME composition"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-UI-COMPOSER-IME-SUBMIT-001
acceptance_criteria:
  - AC-UI-COMPOSER-IME-SUBMIT-001.1
  - AC-UI-COMPOSER-IME-SUBMIT-001.2
  - AC-UI-COMPOSER-IME-SUBMIT-001.3
  - AC-UI-COMPOSER-IME-SUBMIT-001.4
  - AC-UI-COMPOSER-IME-SUBMIT-001.5
  - AC-UI-COMPOSER-IME-SUBMIT-001.6
system_design:
  - ../../specs/ui/system-design/composer-ime-submit.md
---

# Task 01: Submit the chat composer once during IME composition

## Summary

Make one Cmd/Ctrl+Enter press submit the current draft while an IME composition
is active in the shared TipTap chat composer, without double-submitting on the
companion keydown Korean Chrome can emit for the same press.

## In scope

- Admit the Ctrl/Cmd+Enter chord before ProseMirror's composition guard so it
  reaches the existing submit decision during active composition.
- Cover Meta/Ctrl, `isComposing`, legacy `keyCode` 229, `key: "Process"`, and
  Safari post-`compositionend` keydowns.
- Suppress the companion non-composing Enter keydown until keyup or blur while
  keeping a later physical press actionable.
- Preserve disabled, suggestion-menu, prompt-suggestion, and `submitKey: enter`
  behavior; keep plain Enter on the existing keymap.
- Add mounted editor tests, pure matcher tests, and desktop Playwright coverage
  with fresh composer screenshots.

## Out of scope

- IME rendering or physical OS keyboard verification.
- Quick Chat setup, clarification answers, diff comments, task creation,
  command palette, backend, persistence, copy, layout, or public docs.
- New settings, dependencies, timers, or cross-field behavior.

## Acceptance

1. Mounted editor tests prove one Meta/Ctrl+Enter submits during active
   composition (`isComposing` and legacy `Process`/229), prevents the default
   editor action, and leaves editor content intact.
2. Companion-keydown tests prove one physical press calls the submit callback
   once, while keyup restores submission for the next press; `submitKey: enter`
   still produces a hard break rather than submitting.
3. Playwright proves an active synthetic composition in task chat submits the
   Korean draft with one configured chord, and that a companion keydown does
   not create a second persisted user message.

The criterion prefix is `AC-UI-COMPOSER-IME-SUBMIT-001`.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/web/components/task/chat/tiptap-submit-keymap.ts",
    "apps/web/components/task/chat/use-tiptap-editor.ts",
    "apps/web/components/task/chat/use-tiptap-editor.test.ts",
    "apps/web/e2e/tests/chat/composer-ime-submit.spec.ts",
    "docs/specs/ui/requirements/composer-ime-submit.md",
    "docs/specs/ui/system-design/composer-ime-submit.md",
    "docs/plans/composer-ime-submit/plan.md",
    "docs/plans/composer-ime-submit/task-01-ime-submit.md"
  ],
  "scenarios": [
    {
      "id": "composing-submit",
      "owner": "01-ime-submit",
      "ac": [
        "AC-UI-COMPOSER-IME-SUBMIT-001.1",
        "AC-UI-COMPOSER-IME-SUBMIT-001.2",
        "AC-UI-COMPOSER-IME-SUBMIT-001.3"
      ],
      "setup": "Task chat composer has a Korean draft with an active IME composition.",
      "action": "Press the configured Cmd/Ctrl+Enter chord once, including IME Process/229 and Safari post-compositionend signals.",
      "expected": "The draft with composed text submits once, no newline is inserted, and the default event action is prevented.",
      "check": "Mounted editor tests and desktop Chromium composer-ime-submit spec.",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "companion-single-submit",
      "owner": "01-ime-submit",
      "ac": [
        "AC-UI-COMPOSER-IME-SUBMIT-001.4"
      ],
      "setup": "A composing Cmd/Ctrl+Enter keydown is followed by a non-composing companion Enter keydown from the same physical press.",
      "action": "Dispatch the companion keydown before keyup, then release and press again after keyup.",
      "expected": "The companion keydown is prevented and does not submit twice; the later press submits once.",
      "check": "Mounted editor companion-keydown test and desktop Chromium composer-ime-submit spec with persisted message count.",
      "surfaces": [
        "desktop"
      ]
    },
    {
      "id": "submit-policy-compatibility",
      "owner": "01-ime-submit",
      "ac": [
        "AC-UI-COMPOSER-IME-SUBMIT-001.5",
        "AC-UI-COMPOSER-IME-SUBMIT-001.6"
      ],
      "setup": "Default Cmd/Ctrl+Enter, submitKey enter, disabled and suggestion-menu composer states; task chat and Quick Chat share the component.",
      "action": "Exercise ordinary chords, modifier+Enter newline path, and existing suggestion/prompt-suggestion flows.",
      "expected": "Existing decisions, hard break, plain Enter behavior, and shared component behavior remain unchanged; no layout or copy changes.",
      "check": "Existing use-tiptap-editor and prompt-suggestion tests plus related Playwright prompt-suggestion and focus-after-send specs.",
      "surfaces": [
        "desktop"
      ]
    }
  ]
}
```

## Verification

Run from the repository root unless a command changes directory.

```bash
(cd apps/web && pnpm exec vitest run components/task/chat/use-tiptap-editor.test.ts components/task/chat/tiptap-prompt-suggestion.test.ts components/task/chat/tiptap-editor-history.test.ts components/task/chat/use-composer-props.test.tsx)
(cd apps/web && pnpm exec oxlint -c oxlint.config.mjs --deny-warnings .)
(cd apps/web && pnpm exec tsrs --noEmit --fast)
(cd apps && pnpm --filter @kandev/web build:e2e)
(cd apps/web && CAPTURE_PR_ASSETS=1 pnpm e2e:run --host --no-build -- tests/chat/composer-ime-submit.spec.ts tests/chat/prompt-suggestions.spec.ts tests/chat/composer-focus-after-send.spec.ts)
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
python3 scripts/lint-plan-artifacts.py --staged
git diff --check
```

The RED proof replaces only the production `use-tiptap-editor.ts` with its
parent revision, rebuilds `build:e2e`, and runs the first composer IME spec;
the composer must remain non-empty after the chord. The fixed source is then
restored and the suite above is rerun for GREEN.

## Files likely touched

- `apps/web/components/task/chat/tiptap-submit-keymap.ts` (new)
- `apps/web/components/task/chat/use-tiptap-editor.ts`
- `apps/web/components/task/chat/use-tiptap-editor.test.ts`
- `apps/web/e2e/tests/chat/composer-ime-submit.spec.ts` (new)
- The paired requirement, design, plan, and this work order for lifecycle and
  results.

## Results

Implemented and verified locally. The two desktop Chromium captures were inspected and compressed; they show the existing composer before and after one chord during a synthetic active composition.

```json
{
  "version": 1,
  "scenarios": [
    {
      "id": "composing-submit",
      "attempt": 1,
      "revision": "4dc21c174 + E2E/docs working tree (rebased on a37e69ed4)",
      "digest": "610ed385e9d8eb3c27efb1c0ac1d441d45f1e3d7c17ffb93c5b44eefe097013d",
      "proof_kind": "local",
      "observed": "Before the fix the desktop spec failed because the composer stayed non-empty after one Cmd/Ctrl+Enter during composition. On the final rebased tree, mounted editor tests and the desktop Chromium spec observed one submission with the Korean draft and no inserted content.",
      "commands": [
        "See Verification."
      ],
      "evidence": [
        "~/.cache/kdev-control/runs/composer-ime-submit/red-e2e.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-vitest-targeted.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-e2e.log"
      ],
      "sha256": {
        "~/.cache/kdev-control/runs/composer-ime-submit/red-e2e.log": "0f3770d9a45bfd3f0ecfebd447ae5235f278a4c1826245f5637dd1ff20d922c2",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-vitest-targeted.log": "8d36788062cb301022b876d55f7f500b3bce5d6768b1068dcb1677204153debc",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-e2e.log": "f4178ed6ff3651f50031fbb8cea0bd41a2e401e25eaf3e85cc753543fb05af8d"
      },
      "verdict": "pass"
    },
    {
      "id": "companion-single-submit",
      "attempt": 1,
      "revision": "4dc21c174 + E2E/docs working tree (rebased on a37e69ed4)",
      "digest": "aaa6eb75a524373a94cd82d6c4b51c85ea0099441a2df416e927da56a59d4a9e",
      "proof_kind": "local",
      "observed": "The mounted editor test and the desktop Chromium spec observed one persisted user message for the composing keydown plus its companion keydown; after keyup the mounted editor test observed a later chord submit again.",
      "commands": [
        "See Verification."
      ],
      "evidence": [
        "~/.cache/kdev-control/runs/composer-ime-submit/final-vitest-targeted.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-e2e.log"
      ],
      "sha256": {
        "~/.cache/kdev-control/runs/composer-ime-submit/final-vitest-targeted.log": "8d36788062cb301022b876d55f7f500b3bce5d6768b1068dcb1677204153debc",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-e2e.log": "f4178ed6ff3651f50031fbb8cea0bd41a2e401e25eaf3e85cc753543fb05af8d"
      },
      "verdict": "pass"
    },
    {
      "id": "submit-policy-compatibility",
      "attempt": 1,
      "revision": "4dc21c174 + E2E/docs working tree (rebased on a37e69ed4)",
      "digest": "63443a9124f6beeee7648db3062b78bc667e4ddd8481acc98144cd1e39aee116",
      "proof_kind": "local",
      "observed": "Targeted editor tests, nine related and new Playwright tests, full web lint, typecheck, docs catalog, spec lint, documentation coverage preflight, and whitespace checks passed on the final tree. The broad chat/quick-chat run passed 3293 tests with five unrelated locale/time failures reproducing standalone.",
      "commands": [
        "See Verification."
      ],
      "evidence": [
        "~/.cache/kdev-control/runs/composer-ime-submit/final-vitest-targeted.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-e2e.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-oxlint.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-typecheck.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-docs-catalog.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-spec-lint.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-docs-coverage-preflight.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-diff-check.log"
      ],
      "sha256": {
        "~/.cache/kdev-control/runs/composer-ime-submit/final-vitest-targeted.log": "8d36788062cb301022b876d55f7f500b3bce5d6768b1068dcb1677204153debc",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-e2e.log": "f4178ed6ff3651f50031fbb8cea0bd41a2e401e25eaf3e85cc753543fb05af8d",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-oxlint.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-typecheck.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-docs-catalog.log": "3fb4613a00f7c1c72fe72819861baf01059ef294f4e85f15389204213ee4a90d",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-spec-lint.log": "fec7d2cb45e968d6722f6de2719173ab15c0435a1f8dc3d4e35087b1e4eb11a4",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-docs-coverage-preflight.log": "103d90190cc2b0e500174279d7dfbd9d0fd95f40b5520c00efb9bfb3940a96cc",
        "~/.cache/kdev-control/runs/composer-ime-submit/final-diff-check.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061"
      },
      "verdict": "pass"
    }
  ]
}
```
