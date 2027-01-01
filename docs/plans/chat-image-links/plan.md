---
created: 2026-12-14
status: implemented
requirements:
  - REQ-AGENTS-CHAT-ARTIFACT-LINKS-001
system_design:
  - ../../specs/agents/system-design/chat-artifact-links.md
legacy_specs: []
---

# Implementation Plan: Chat image links

## Overview

The reported link should open pr-status-preview.png. The export command suggests
a sandbox URL, though the screenshot does not expose its href. With
`[View image](sandbox:/mnt/data/pr-status-preview.png)`, react-markdown's
defaultUrlTransform returns an empty string. resolveMarkdownFileTarget returns
null and MarkdownFileAnchor emits an empty href with target="_blank". The
browser resolves that to the current document. An explicit empty link has
the same failure.

## Scope

Cover generated task file references and unusable Markdown destinations,
including historical messages. Preserve native image cards, local file
authorization and viewers. Exclude new zoom controls, publishing, sandbox
mounts, file guessing and stored message edits.

## Technical approach

Start with a failing rendered link regression. In
`apps/web/components/shared/markdown-components.tsx`, guard MarkdownLink
after its context hook, before either anchor branch. Return children for
blank destinations. Keep URL sanitization and valid file resolution unchanged.
This protects both cached and live rendering without a custom URL parser.

Then tighten richOutputSection in `apps/backend/internal/sysprompt/sysprompt.go`.
Replace redundant guidance with a relative Markdown example and discourage
sandbox exports. Preserve FilePreview, selected tool gating and prompt budgets.
The guidance reduces new failures. The renderer remains safe even when agents
ignore it. See the [requirements](../../specs/agents/requirements/chat-artifact-links.md).

## ASCII UI preview

UI-01: Agent reply in scrolling Chat, criteria 001.2 through 001.4.
Brackets indicate actions. Labels and spacing are illustrative.

```text
Before   [View icons] -> duplicate task tab (empty href)
After    View icons      (rejected destination, plain text)
         [View icons]    (valid workspace link)

Desktop  Chat                 | preview.png   [Close]
         [View icons]         | Original image

Phone    Chat                 -> [Back] preview.png
         [View icons]            Original image
```

Preserve the desktop file panel and full-height MobileFileViewerPanel with
its existing header, safe areas and internal scrolling. Back restores Chat.
The existing preview card's Open file action stays available independently.

## Tests

- 001.1: Extend TestBuiltinGuidanceFollowsBoundManifest in
  builtin_packages_test.go. Check selected and omitted instructions and run
  TestKandevContext_RenderedSizesDeliverRecordedCompaction.
- 001.2 to 001.4: In markdown-link-safety.test.tsx add
  "keeps rejected links inert beside a working PNG". Exercise real Markdown,
  provider and fallback, sandbox, empty, whitespace, unsafe scheme, formatted
  label, valid relative PNG, HTTPS, fragment and task link. Assert semantics,
  focus and the exact file callback. In memoized-markdown.test.tsx cover
  stripped links and valid PNG callback rebinding on replay across mounts.
  Cover chat-opened and Files-opened mobile viewer close behavior in
  session-mobile-layout.test.tsx.

## E2E tests

Extend verifyLocalMarkdownLinks for tests/chat/local-markdown-links.spec.ts
(chromium) and tests/chat/mobile-local-markdown-links.spec.ts (mobile-chrome).
For 001.2 to 001.4 seed a real workspace PNG beside an unsupported sandbox
reference with the same basename. Check live and reloaded chat. Assert plain
text without a focusable anchor or read for the rejected label, a decoded
image with expected dimensions and path for the valid link, no popup or URL
change, and return to chat. Use pointer and touch activation, plus focused Enter
activation for the restored desktop link. Retain linked thumbnail and
missing-file cases.

## Work orders

- [x] [Task 01: Prevent duplicate tabs and guide generated links](task-01-chat-links.md) (done)

## Verification results

Implemented 2026-12-14. Targeted web unit tests passed (5 files, 119 tests),
targeted backend guidance tests passed, desktop and mobile local Markdown link
E2E specs each passed through the managed host runner, and web typecheck, lint,
Go changed-file lint, documentation validation, specification lint, Prettier,
and whitespace checks passed. See [Task 01 results](task-01-chat-links.md#results).

## Risks

The shared guard also affects other consumers of MarkdownLink. Preserve
formatted children and valid navigation. Old sandbox-only references have
no verified workspace association and remain text.
