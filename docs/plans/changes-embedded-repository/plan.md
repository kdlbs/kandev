---
created: 2026-12-18
status: implemented
requirements:
  - REQ-UI-CHANGES-FILE-ROW-CONTAINMENT-003
system_design:
  - ../../specs/ui/system-design/changes-file-row-containment.md
legacy_specs: []
---

# Show embedded repositories in Changes

## Overview

[Issue 5992](https://github.com/kdlbs/kandev/issues/5992) reproduces without
a PR. In a disposable outer repository with a local clone at `nested`,
`git ls-files --others --exclude-standard --exclude=node_modules/ -z`
returned `nested/` followed by NUL. Running the current `buildChangesTree`
on that path produced a directory with an empty child. Independently,
`splitPath` takes everything after the last slash, leaving List with only
a prefix and Tree with no visible text.

## Scope

UI owns [file identity](../../specs/ui/requirements/changes-file-row-containment.md)
across both presentations. Keep the attached checkout authoritative.
Exclude Git collection, submodule discovery, PR association, mutation
policy and automatic attachment.

## Technical approach

In one pass share display splitting between `changes-file-tree-model.ts`
and `FileRow` in `changes-panel-file-row.tsx`. Keep the slash with the leaf
and pass the untouched record to handlers. Add localized repository context
to the desktop identity and `TouchFileRowContent` menu. No extra queries.

## ASCII UI preview

UI-01. Changes > Diff, expanded Tree, AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.1 and AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.2.

```text
Before (desktop)          Desktop after
v Unstaged (1)            v Unstaged (1)
  v nested                  [git] nested/      [+]
    [blank]    [+]

Phone after               Phone menu
v Unstaged (1)            nested/
  [git] nested/  [...]    Embedded Git repository
                          Changes shows the attached repository.
                          To review the inner branch, use a task
                          with the inner repository and branch.
                          [Copy path] [Stage file] ...
```

One scrolling row with a repository icon and a named leaf is required.
List shows any parent prefix once (below the name on touch). Desktop focus
or hover shows the same help as the phone menu. Keep the existing identity
action, fixed panel chrome and inline or menu actions. Copy, glyphs and
spacing are illustrative. Check both layouts and removal in Playwright.

## Tests

- AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.1 — `changes-file-tree-model.test.ts`, “keeps an embedded checkout as one named leaf”.
- AC-UI-CHANGES-FILE-ROW-CONTAINMENT-003.2 — `changes-panel-file-row.test.tsx`, “preserves the reporting checkout and raw path”.

## E2E tests

Both criteria use `tests/git/embedded-repository.spec.ts` (chromium) and
`tests/git/mobile-embedded-repository.spec.ts` (mobile-chrome). Check Tree,
List, help and removal against a local clone.

## Work orders

- [x] [Task 01: Render embedded repository rows](task-01-embedded-row.md)

## Verification results

Completed on the candidate based on `0de00412633f682714f61958c9a2930b00ab9be3`. The focused 40-test unit suite, i18n checks, typecheck, lint, web build, git diff check and both Playwright projects passed; the first desktop E2E failure was an over-strict test assertion and the corrected rerun passed. Scenario verdicts, capture reviews and hashes are recorded in the work order Results.

## Risks

A generic directory summary could look like a clone if collection changes.
Keep the inference limited to untracked working-tree records under the
current individual-file enumeration contract.
