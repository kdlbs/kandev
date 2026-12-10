---
created: 2026-12-03
status: completed
requirements:
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002
  - REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-003
system_design:
  - ../../specs/integrations/system-design/github-fork-ci-auto-approval.md
legacy_specs: []
---

# Implementation plan for opt-in fork CI approval

## Overview

Collapse the existing PR automation controls first. Then deliver workflow
opt-in, the GitHub approval action, and visible results through that surface.
The disclosure can ship independently and gives the new policy a place to live.
The [requirements](../../specs/integrations/requirements/github-fork-ci-auto-approval.md)
and [design](../../specs/integrations/system-design/github-fork-ci-auto-approval.md)
own the proposed behavior.

## Scope

- One setting under **Advanced settings** in the existing Kandev workflow
  editor, off by default.
- Automatic approval of eligible Actions runs for linked public fork PRs on
  GitHub.com within the workspace connection's repository scope.
- Compact desktop and phone PR disclosures, with approval status visible when
  Automation is collapsed.

## Out of scope

- PR review submission, deployment approval, GitHub policy changes, and
  per-PR approval overrides.
- New task automation triggers, provider integrations, or settings screens.

## Technical approach

Use the existing PR popover, phone drawer, and per-PR CI options. Save one
workflow field through the current workflow editor. Reuse normal PR sync and
its CI automation worker to evaluate waiting runs. Record each attempt once.
Document the setting and manual approval link in `docs/public/integrations.md`.

| Connection | Behavior | Evidence |
| --- | --- | --- |
| CLI or PAT | Verify repository write access and let GitHub enforce Actions permission. | Client tests assert route, run identity, and typed denial. |
| GitHub App installation | Require `Actions: write` for the base repository. | Capability and token transport tests check missing and present permission. |
| Unsupported connection or provider | Show current status and any available provider link. | Admission tests assert zero approval writes. |

## ASCII UI preview

### UI-01 Desktop PR popover

The current popover displays the Automation header, two switches, and the
Review follow-up disclosure on first hover. The proposed first view renders
one button for that section.

```text
+-----------------------------------------------+
| #5663 PR title                      [Open PR] |
| Awaiting maintainer approval  [View on GitHub] |
| Checks / review / comments / conflicts        |
| [ Automation                 2 enabled   > ] |
|                                   Updated now |
+-----------------------------------------------+

After expanding Automation
| [ Automation                 2 enabled   v ] |
| Applies to PR #5663             [Help] [Edit] |
| Auto-approve CI      On via PR Review          |
| Auto-fix CI and address comments         [On] |
| Auto-merge or requeue when ready        [Off] |
| Review follow-up                              |
| Your review is requested                [Off] |
| PR merged                               [Off] |
| PR closed                               [Off] |
```

Keep the current fixed header and footer and a single scroll body. The
enabled count excludes unknown values while options load. A collapsed error
summary reads **Needs attention**. An approval block remains in the CI notice
with the relevant GitHub link. Covers `AC-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-002.4`
and both acceptance criteria for requirement 003.

### UI-02 Phone PR drawer

```text
           Task composer [PR status]
                      tap
           /-----------------------\
           | #5663        [Open PR]|
           |-----------------------|
           | CI needs approval     |
           | [View on GitHub]      |
           | Checks / review       |
           | Conflicts             |
           | [Automation     2  >] |
           \_______________________/

Tap Automation to reveal the PR controls in the same drawer body.
```

The drawer header stays fixed. Its body scrolls when expanded, with safe-area
clearance. The Automation button and row actions have touch-sized targets.
The count uses the same localized label as desktop when shown. Covers the same
acceptance criteria as UI-01.

### UI-03 Workflow settings

```text
Workspace settings / Workflows / PR Review

[ Advanced settings                        > ]

After expanding Advanced settings
[ Advanced settings                        v ]
  Auto-approve CI                        [Off]
  Starts GitHub Actions runs for linked fork PRs
  when GitHub requires maintainer approval.
                                  [Discard] [Save]
```

The disclosure stays in the existing workflow card. The phone view wraps the
help text and uses touch-sized controls. Labels and spacing in these sketches
are illustrative. Placement, action reachability, and approval visibility are
required. Covers all acceptance criteria for
`REQ-INTEGRATIONS-GITHUB-FORK-CI-APPROVAL-001`.

## Tests

- Workflow update and legacy schema coverage prove explicit opt-in,
  authorization, and false defaults. See Task 02.
- GitHub monitor and client tests prove scope, exact run selection, duplicate
  suppression, and visible rejection. See Task 02.
- PR components and desktop and phone Playwright cases prove the disclosure,
  scope, and access to prior actions. See Tasks 01 and 02.

## E2E tests

- Extend `ci-automation-options.spec.ts` in `chromium` and
  `mobile-ci-automation-options.spec.ts` in `mobile-chrome`. Cover disclosure
  and approval feedback under requirements 002 and 003.
- Extend `workflow-settings.spec.ts` and `mobile-workflow-settings.spec.ts`
  in the same projects. Cover workflow opt-in and Save under requirement 001.

## Work orders

- [x] [Task 01. Collapse PR automation controls](task-01-collapse-pr-automation.md)
- [x] [Task 02. Approve fork CI from opted-in workflows](task-02-approve-fork-ci.md)

## Risks

- The fork approval API names a run ID and has no precondition for an exact
  head or attempt. Revalidate at dispatch and keep the request bound to that run.
- Fork runs can lack a PR association. Require a complete, unique provider
  match before automation uses the fallback.
- Enabling the setting can leave CI waiting if it relies on a change in
  GitHub status. Exercise a workflow Save against an unchanged hold.

## Verification results

Both work orders are implemented. Backend package tests, SQL guard, store
conformance, web typecheck and lint, focused web tests, and public-doc
validation passed. Playwright PR and workflow specs were updated for the
collapsed disclosure and the new opt-in but were not run in this worktree.
PostgreSQL store-conformance coverage still requires
`KANDEV_TEST_POSTGRES_DSN`.
