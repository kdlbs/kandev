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
- Flush pending ProseMirror DOM-observer mutations before submit so
  composition text that exists only in the DOM is included in the draft.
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
   composition (`isComposing` and legacy `Process`/229), flushes DOM-only
   composition text before submit, prevents the default editor action, and
   leaves editor content intact.
2. Companion-keydown tests prove one physical press calls the submit callback
   once, while keyup restores submission for the next press; `submitKey: enter`
   still produces a hard break rather than submitting.
3. Playwright proves an active synthetic composition in task chat submits the
   Korean draft with one configured chord, flushes pending composition DOM text,
   and that a companion keydown does not create a second persisted user
   message.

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
      "setup": "Task chat composer has a Korean draft with an active IME composition, including text written only to the DOM before ProseMirror's observer applies it.",
      "action": "Press the configured Cmd/Ctrl+Enter chord once, including IME Process/229, Safari post-compositionend, and a same-task DOM mutation before the chord.",
      "expected": "The draft with the latest composed text submits once, no newline is inserted, and the default event action is prevented.",
      "check": "Mounted editor tests including pending DOM-only composition text and desktop Chromium composer-ime-submit spec.",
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

Implemented and verified locally. Greptile review identified that pending DOM-only composition text needed to be flushed into editor state before submit; the mounted and Playwright regressions reproduced the stale draft before the flush and pass after it. The two desktop Chromium captures were refreshed, inspected, and compressed.

```json
{
  "version": 1,
  "scenarios": [
    {
      "id": "composing-submit",
      "attempt": 2,
      "revision": "04b2302dc + docs working tree (rebased on a37e69ed4)",
      "digest": "db875d38a37cd48b629ee09497bf3aad7b5551cf711c00b455963fa4c84ca8e2",
      "proof_kind": "local",
      "observed": "Before the fix the desktop spec failed because the composer stayed non-empty after one Cmd/Ctrl+Enter during composition. With the DOM-observer flush, mounted tests and the desktop Chromium spec observed one submission with the full Korean draft, including DOM-only composition text, and no inserted content.",
      "commands": [
        "See Verification."
      ],
      "evidence": [
        "~/.cache/kdev-control/runs/composer-ime-submit/red-e2e.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-vitest.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-e2e-all.log"
      ],
      "sha256": {
        "~/.cache/kdev-control/runs/composer-ime-submit/red-e2e.log": "0f3770d9a45bfd3f0ecfebd447ae5235f278a4c1826245f5637dd1ff20d922c2",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-vitest.log": "d96a7f82687c014ad86c550e024c96bdae48894d2f49d8680e2941e438d9178e",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-e2e-all.log": "521916fc417895c80ccb2e3c9a43c54b4ad9eb0a0c421a30c6f831b3efdd55f3"
      },
      "verdict": "pass"
    },
    {
      "id": "companion-single-submit",
      "attempt": 2,
      "revision": "04b2302dc + docs working tree (rebased on a37e69ed4)",
      "digest": "92a9bf57a12d557ce1a0d44564e3fea27d32a94580fe971da77969bbfc9780ee",
      "proof_kind": "local",
      "observed": "The mounted editor test and the desktop Chromium spec observed one persisted user message for the composing keydown plus its companion keydown; after keyup the mounted editor test observed a later chord submit again.",
      "commands": [
        "See Verification."
      ],
      "evidence": [
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-vitest.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-e2e-all.log"
      ],
      "sha256": {
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-vitest.log": "d96a7f82687c014ad86c550e024c96bdae48894d2f49d8680e2941e438d9178e",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-e2e-all.log": "521916fc417895c80ccb2e3c9a43c54b4ad9eb0a0c421a30c6f831b3efdd55f3"
      },
      "verdict": "pass"
    },
    {
      "id": "submit-policy-compatibility",
      "attempt": 2,
      "revision": "04b2302dc + docs working tree (rebased on a37e69ed4)",
      "digest": "6f7dd974bf33b101c23c7d509a70a90bcf114ce44fb1baeffda4f684d0a106d7",
      "proof_kind": "local",
      "observed": "The updated tree passed targeted editor tests (77), ten Playwright tests, full web lint, typecheck, e2e build, docs catalog, spec lint, documentation coverage preflight, and whitespace checks.",
      "commands": [
        "See Verification."
      ],
      "evidence": [
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-vitest.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-e2e-all.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-oxlint.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-typecheck.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-build.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-docs-catalog.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-spec-lint.log",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-docs-coverage-preflight.log"
      ],
      "sha256": {
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-vitest.log": "d96a7f82687c014ad86c550e024c96bdae48894d2f49d8680e2941e438d9178e",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-e2e-all.log": "521916fc417895c80ccb2e3c9a43c54b4ad9eb0a0c421a30c6f831b3efdd55f3",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-oxlint.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-typecheck.log": "19eaf43821a7660ec323a87c8457bf74823beb296c39f5e01aa8a683aa50f061",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-build.log": "afccc1a8e96c3be84e3878e15bf7abf6c609210ab61c9c5f75c025b288d665d0",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-docs-catalog.log": "3fb4613a00f7c1c72fe72819861baf01059ef294f4e85f15389204213ee4a90d",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-spec-lint.log": "fec7d2cb45e968d6722f6de2719173ab15c0435a1f8dc3d4e35087b1e4eb11a4",
        "~/.cache/kdev-control/runs/composer-ime-submit/review-fix-docs-coverage-preflight.log": "103d90190cc2b0e500174279d7dfbd9d0fd95f40b5520c00efb9bfb3940a96cc"
      },
      "verdict": "pass"
    }
  ]
}
```
