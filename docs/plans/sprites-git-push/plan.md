---
created: 2026-12-23
status: implemented
requirements:
  - REQ-EXECUTORS-REPOSITORY-BRANCH-004
system_design:
  - ../../specs/executors/system-design/repository-branch-resolution.md
legacy_specs: []
---

# Implementation Plan: Git push in Sprites

## Overview

Two live Sprites failed plain dry runs with no upstream and explicit dry runs
with no HTTPS username. Their saved clone script tracks only main even after
unshallowing. Neither checkout had a credential helper. The retired profile
selection grants no access. Local Git reproduced the tracking failure after
a successful explicit push and verified an exact branch mapping plus automatic
upstream setup.

## Scope

Apply the [branch requirement](../../specs/executors/requirements/repository-branch-resolution.md)
to generated Sprite task branches. Keep host access opt-in. Exclude UI changes,
changes to saved profiles, live reattachments and provider permission grants.

## Technical approach

Use the [Sprite launch design](../../specs/executors/system-design/repository-branch-resolution.md#sprite-task-branch-push)
in one sequential change on top of the existing named login implementation.
Exercise fresh and retained workspaces through the same launch boundary.

## Tests

- AC-EXECUTORS-REPOSITORY-BRANCH-004.1 covers TestSpriteGitPushFresh with a temporary bare origin.
- AC-EXECUTORS-REPOSITORY-BRANCH-004.2 covers TestSpriteGitPushResume with a dirty checkout and explicit routing controls.
- AC-EXECUTORS-REPOSITORY-BRANCH-004.3 covers TestSpriteGitPushAuth with a simulated Sprite and isolated credential exchange.

## E2E tests

Run real Git in the agent fixture. Inspect origin refs independently after
plain pushes and use synthetic credentials only. No rendered surfaces change.

## Work orders

- [x] [Task 01: Prepare Sprite Git push](task-01-sprite-push.md)

## Verification results

The focused Git push and GitHub launch tests passed, as did the surrounding
Sprite lifecycle tests, public docs validation, documentation coverage and
`git diff --check`. The tests used real Git against temporary local remotes
with a simulated Sprite transport and synthetic credentials. No live push
or profile change was performed.

## Risks

A matching branch name alone cannot authorize a different push destination.
Never rewrite custom remotes or republish during resume.
