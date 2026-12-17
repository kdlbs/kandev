---
id: "02-bindings"
specification_version: 1
title: "Protect binding changes and scoped creation"
status: done
wave: 2
depends_on: ["01-inventory"]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-WORKSPACES-TASK-ENV-MANAGER-009
acceptance_criteria:
  - AC-WORKSPACES-TASK-ENV-MANAGER-009.1
  - AC-WORKSPACES-TASK-ENV-MANAGER-009.2
  - AC-WORKSPACES-TASK-ENV-MANAGER-009.3
  - AC-WORKSPACES-TASK-ENV-MANAGER-009.4
system_design:
  - ../../specs/workspaces/system-design/task-environment-focus.md
---

# Task 02: Protect binding changes and scoped creation

## Summary

Keep repository binding edits safe across Settings and the task panel. Offer an existing secret or a new Workspace secret in the same editor.

## In scope

Reuse repository settings validation, create APIs and the HTTP version precondition. Update saveRepositoryBindings to compare original and latest identities before merging. Share the launch provider selection with the preview, return source dispositions and show them on rows. Bind only the confirmed draft. Keep a created secret after failure and resume at selection. Disable concurrent submits, scrub value state on close, and localize all outcomes.

## Out of scope

Global or profile edits, task-only storage and automatic secret deletion.

## Acceptance

- No cancelled writes, correct scope and owner disclosed, unauthorized mutations denied by server and controls.
- Reject each conflicting save, preserve unrelated updates and allow reviewed retry.
- Both additional journeys (partial and selection) pass on the listed surfaces.

## ASCII UI preview

[Full preview](plan.md#ascii-ui-preview)

### UI-02: Protect binding changes and scoped creation

```text
Desktop dialog                        Phone / bottom sheet
Add binding                           Add binding
Workspace: Team / Repository: billing Team / billing
Key [STRIPE_KEY]                      Key [STRIPE_KEY]
[Choose secret] [Create Workspace]    [Choose] [Create]
Applies to other repository tasks     Other tasks affected
Binding changed. [Reload]             Changed. [Reload]
                [Cancel] [Save]       [Cancel] [Save]
```

AC-WORKSPACES-TASK-ENV-MANAGER-009.1 through AC-WORKSPACES-TASK-ENV-MANAGER-009.4. From Add binding. Show the reload row only on conflict. On partial failure replace Save with Retry binding.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/handlers/task_environment_handlers.go",
    "apps/backend/internal/agent/handlers/task_environment_handlers_test.go",
    "apps/backend/internal/agent/runtime/environment/environment.go",
    "apps/backend/internal/agent/runtime/environment/fingerprint.go",
    "apps/backend/internal/agent/runtime/environment/provider_policy.go",
    "apps/backend/internal/agent/runtime/environment/provider_precedence.go",
    "apps/backend/internal/agent/runtime/environment/selection.go",
    "apps/backend/internal/agent/runtime/environment/selection_test.go",
    "apps/backend/internal/agent/runtime/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_conflicts.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_conflicts_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/environment_resolution.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_provider_policy_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/launch_environment_record.go",
    "apps/backend/internal/task/handlers/repository_handlers.go",
    "apps/backend/internal/task/handlers/repository_remote_url_handlers.go",
    "apps/backend/internal/task/handlers/repository_version_precondition_test.go",
    "apps/web/app/actions/workspaces.ts",
    "apps/web/components/settings/repository-secret-bindings.tsx",
    "apps/web/components/task/environment/environment-binding-group.tsx",
    "apps/web/components/task/environment/environment-editors.tsx",
    "apps/web/components/task/environment/environment-panel.tsx",
    "apps/web/components/task/environment/environment-sources-model.test.ts",
    "apps/web/components/task/environment/environment-sources-model.ts",
    "apps/web/components/task/environment/repository-binding-editor.tsx",
    "apps/web/components/task/environment/save-repository-bindings.test.ts",
    "apps/web/components/task/environment/save-repository-bindings.ts",
    "apps/web/components/task/environment/repository-binding-editor.test.tsx",
    "apps/web/components/task/environment/use-binding-editor.test.ts",
    "apps/web/components/task/environment/use-binding-editor.ts",
    "apps/web/components/task/environment/use-task-environment-sources.ts",
    "apps/web/components/task/environment/use-workspace-secret-editor.test.ts",
    "apps/web/components/task/environment/use-workspace-secret-editor.ts",
    "apps/web/components/task/environment/workspace-secret-editor.tsx",
    "apps/web/e2e/tests/task/mobile-task-environment-panel.spec.ts",
    "apps/web/e2e/tests/task/task-environment-binding-journeys.ts",
    "apps/web/e2e/tests/task/task-environment-binding-preview-helpers.ts",
    "apps/web/e2e/tests/task/task-environment-bindings-helpers.ts",
    "apps/web/e2e/tests/task/task-environment-panel-helpers.ts",
    "apps/web/e2e/tests/task/task-environment-panel.spec.ts",
    "apps/web/lib/auth/workspace-resource-management.ts",
    "apps/web/lib/types/task-environment.ts",
    "apps/web/lib/ws/task-environment.ts",
    "apps/web/src/locales/en/task.json",
    "apps/web/src/locales/fr/_verbatim.json",
    "apps/web/src/locales/fr/task.json",
    "apps/web/src/locales/ja/task.json",
    "apps/web/src/locales/ko/task.json",
    "apps/web/src/locales/pseudo/task.json",
    "apps/web/src/locales/pt-pt/task.json",
    "apps/web/src/locales/zh-cn/task.json",
    "apps/web/src/locales/zh-hk/task.json",
    "apps/web/src/locales/zh-tw/task.json"
  ],
  "scenarios": [
    {
      "id": "scope",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-009.1"
      ],
      "owner": "02-bindings",
      "setup": "Authorized editor, maintainer without binding permission and read-only viewer",
      "action": "Cancel once, bind an existing secret, then create and bind a Workspace secret",
      "expected": "No cancelled writes, correct scope and owner disclosed, unauthorized mutations denied by server and controls",
      "check": "save-repository-bindings.test.ts / respects scoped creation plus permission integration test and both Playwright projects / scope",
      "surfaces": [
        "desktop/create",
        "phone/create",
        "phone/denied"
      ]
    },
    {
      "id": "stale",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-009.2"
      ],
      "owner": "02-bindings",
      "setup": "Two clients edit one binding",
      "action": "Change, delete or occupy the target in Settings, then submit the stale editor. Repeat with an unrelated edit and a late HTTP 409",
      "expected": "Reject each conflicting save, preserve unrelated updates and allow reviewed retry",
      "check": "save-repository-bindings.test.ts / protects the original pair and both Playwright projects / stale",
      "surfaces": [
        "desktop/stale",
        "phone/stale"
      ]
    },
    {
      "id": "partial",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-009.3"
      ],
      "owner": "02-bindings",
      "setup": "Creator receives success, then binding returns failure or a lost response",
      "action": "Submit twice, reload the repository and retry only if absent",
      "expected": "One secret, at most one binding, visible partial outcome and no automatic delete",
      "check": "save-repository-bindings.test.ts / reconciles an uncertain binding and both Playwright projects / partial",
      "surfaces": [
        "desktop/partial",
        "phone/partial"
      ]
    },
    {
      "id": "selection",
      "ac": [
        "AC-WORKSPACES-TASK-ENV-MANAGER-009.4"
      ],
      "owner": "02-bindings",
      "setup": "Managed remote, proxy and executor-owned credentials, conflicting repository bindings, then failed preview",
      "action": "Compare launch selection and draft preview, retry after outage",
      "expected": "Identical source decisions, excluded keys cannot warn, unavailable preview blocks unreviewed save",
      "check": "environment_conflicts_test.go / TestTaskEnvironmentConflictPolicyParity and both Playwright projects / selection",
      "surfaces": [
        "desktop/conflict",
        "phone/conflict"
      ]
    }
  ]
}
```

## Verification

Run from the repository root. Add or adapt the named tests using the existing panel fixtures. For each scenario above, run its action after the stated setup and capture the expected effect on each listed surface. Save masked screenshots, assertion output and sanitized request or event counts. Include the UI review, keyboard behavior and failure recovery. Record revision, paths, hashes and verdict per scenario. Never retain credential payloads. Update inputs if file ownership changes.

- AC-WORKSPACES-TASK-ENV-MANAGER-009.1 (scope). Authorized editor, maintainer without binding permission and read-only viewer. Cancel once, bind an existing secret, then create and bind a Workspace secret. No cancelled writes, correct scope and owner disclosed, unauthorized mutations denied by server and controls. Check with save-repository-bindings.test.ts / respects scoped creation plus permission integration test and both Playwright projects / scope.
- AC-WORKSPACES-TASK-ENV-MANAGER-009.2 (stale). Two clients edit one binding. Change, delete or occupy the target in Settings, then submit the stale editor. Repeat with an unrelated edit and a late HTTP 409. Reject each conflicting save, preserve unrelated updates and allow reviewed retry. Check with save-repository-bindings.test.ts / protects the original pair and both Playwright projects / stale.
- AC-WORKSPACES-TASK-ENV-MANAGER-009.3 (partial). Creator receives success, then binding returns failure or a lost response. Submit twice, reload the repository and retry only if absent. One secret, at most one binding, visible partial outcome and no automatic delete. Check with save-repository-bindings.test.ts / reconciles an uncertain binding and both Playwright projects / partial.
- AC-WORKSPACES-TASK-ENV-MANAGER-009.4 (selection). Managed remote, proxy and executor-owned credentials, conflicting repository bindings, then failed preview. Compare launch selection and draft preview, retry after outage. Identical source decisions, excluded keys cannot warn, unavailable preview blocks unreviewed save. Check with environment_conflicts_test.go / TestTaskEnvironmentConflictPolicyParity and both Playwright projects / selection.

```bash
set -e
make -C apps/backend test
(cd apps && pnpm install --frozen-lockfile)
(cd apps/web && pnpm exec vitest run components/task/environment lib/ws/task-environment.test.ts)
(cd apps/web && pnpm run typecheck && pnpm run i18n:check)
(cd apps/web && pnpm e2e:run --project chromium tests/task/task-environment-panel.spec.ts)
(cd apps/web && pnpm e2e:run --project mobile-chrome tests/task/mobile-task-environment-panel.spec.ts)
git diff --check
```

## Files likely touched

See the scenario input inventory. Start with `apps/backend/internal/agent/handlers/task_environment_handlers.go` and `apps/web/components/task/environment/save-repository-bindings.ts`.

## Dependencies

01-inventory

## Risks

A late save could silently replace a rotated binding, or a retry could create a second credential.

## Parallelism

sequential

Within this order the following slices are parallel-safe after confirming disjoint ownership: backend implementation and Go tests, web implementation with unit tests and locales, and Playwright fixtures with documentation. No shared generated contracts, package configuration or lockfile changes. Keep orders sequential.

## Inputs

[Requirements](../../specs/workspaces/requirements/task-environment-focus.md) and [design](../../specs/workspaces/system-design/task-environment-focus.md), section Binding writes. Extend task-environment-panel-helpers.ts and the existing desktop and mobile specs.

## Results

Working tree based on 9dc0bb220854. The new cases first failed for stale pairs, uncertain saves and source selection. The fixes compare the original key and secret ID, retain confirmed creation across a binding retry and share provider selection with the launch path. Focused Go checks passed for environment, lifecycle, handlers and repository authority. The full suite passed with `GOMAXPROCS=4 make -C apps/backend test GOFLAGS='-p=3 -timeout=30m'`. Frozen install, focused Vitest (67 tests), typecheck, i18n and diff checks passed.

The browser fixture uses actual roles because the current role grants provide no bind-only actor. Fixes to setup included profile-eligible Global credentials, prepared sessions for preview and distinguishing a denied resource from a missing write. The initial Docker build was stopped during multi-platform compilation. Managed Playwright rebuilt on the host. Fixture-only reruns reuse those binaries with --host --no-build. Captures contain synthetic fixture data.

Final review reproduced a failed removal preview that could retry a save. Retry now uses the original action and editing clears that choice. Before opening the Workspace creation form, the editor checks the key and the latest target, then requests a preview with a temporary reference. The editor uses the returned secret ID for the actual binding check. Regression tests cover invalid input, changed targets, removal, conflicts, failed preview and duplicate submission.

The final build passed 85 focused web tests, type checking, translations, lint and formatting. The full Go suite and changed Go package lint passed. Desktop run 45 and emulated phone run 46 passed all twelve scenarios each. See the manifest for the final commands.

```json
[
  {
    "id": "scope",
    "observed": "An authorized owner binds an existing Workspace secret, cancels a creation without writing, then creates and binds a Workspace secret. The editor and creation form disclose workspace, repository, key, owner, scope, use policy, and effect. Maintainer and viewer controls are absent; server mutations are denied.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-create-binding-disclosure.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-create-secret-create-context.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-create-scope-owner.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-create-binding-disclosure.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-create-secret-create-context.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-create-scope-owner.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-denied-scope-viewer.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json"
    ],
    "review": {
      "desktop/create": {
        "capture": "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-create-secret-create-context.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Selecting an existing secret and creating one stay in the same binding flow; the creation step repeats its scope and effect, and cancel exits without writing.",
        "visual": "The centered form orders context before inputs and ownership controls; labels and footer actions are readable without clipping."
      },
      "phone/create": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-create-secret-create-context.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone drawer keeps scope disclosure, owner/use policy, fields, and cancel/save together; the journey returns to the binding without losing scope.",
        "visual": "Text wraps cleanly and the full form and footer fit the captured phone viewport. Playwright mobile emulation does not render an OS soft keyboard, so a physical keyboard overlay is not covered."
      },
      "phone/denied": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-denied-scope-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The viewer can inspect the attached binding but has no add control; the server also denies writes for viewer and maintainer.",
        "visual": "The read-only marker and binding rows are legible, with no misleading edit affordance."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree d3ec1ee22da9",
    "digest": "d3ec1ee22da981e05035fe8abe2aed59248cac07718d31ec2744cf3310c28653",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-create-binding-disclosure.png": "1838227c0c58ed7bf1adfc394a71ae2cd478df384a13b0f9b371360146c6cc80",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-create-secret-create-context.png": "54b280c99ea7ce4276fb5593d96c051d3e06ea3455bd74f12a086a07d9415839",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-create-scope-owner.png": "ee63a30ccd2f98b528e61298d10e21f7e1cf7408688b8eb6278c57766c6e36d8",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson": "583a9e0070a362755db88afc3bf1f6cfcc2f357859b8da15e774c6b591cc6021",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json": "a687f2e1cc2ee4e546c3865bd91658197de239972d3e60af2bc12a098877f25a",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-create-binding-disclosure.png": "d7b7602e39cb7efcec2e6bbee8b32280d1be0ad2510a06ba5221ac608af5d217",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-create-secret-create-context.png": "43049c3d66ab72dd081e9af50e738535e5553828e5a9355997e685f22bf5872b",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-create-scope-owner.png": "ee65184765fcbd834fc9428b3b9149589d06efa45fce823581278663ec36bec8",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-denied-scope-viewer.png": "cfbcc93ca6d0c7571da6e0660cd4971c0a058652bf7e97eda9be2cf41be2b1b0",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson": "15572744726f4e96dce5af01e4989f17103fec8c640b63d660fa5f394222bc1d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json": "e049920b0e93ff35aa27cbb7039939eb4e0d66db83ea4486f042509541898af2"
    }
  },
  {
    "id": "stale",
    "observed": "Changed, deleted, and occupied targets are rejected until the user reloads and reviews. A late HTTP 409 also requires review. Retrying preserves unrelated concurrent updates and applies the intended binding. The first captures showed the review instruction duplicated in the status heading and alert; the heading now reads \u201cLatest bindings\u201d in fresh captures.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-changed-target.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-occupied-target.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-deleted-target.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-late-version-conflict.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-resolved.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-changed-target.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-occupied-target.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-deleted-target.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-late-version-conflict.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-resolved.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/33-chromium-task02-host-cached/desktop-stale-occupied-target.png",
      "~/.cache/kdev-control/runs/k5943/34-mobile-task02-host-cached/phone-stale-occupied-target.png"
    ],
    "review": {
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-occupied-target.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The latest binding list is shown before a retry; the draft and unrelated edits remain available without silent overwrite.",
        "visual": "The latest bindings heading is distinct from the actionable alert, and the current list and recovery controls remain readable in the dialog."
      },
      "phone/stale": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-occupied-target.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The drawer retains the draft and presents the latest state before retry; cancel remains available.",
        "visual": "The \u201cLatest bindings\u201d heading is distinct from the alert; the review list scrolls within the drawer and its footer stays visible."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree d3ec1ee22da9",
    "digest": "d3ec1ee22da981e05035fe8abe2aed59248cac07718d31ec2744cf3310c28653",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-changed-target.png": "c82e955d482cf2d620ab38bb8f63f000be53e810f11968a0baa0974a2c23497c",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-occupied-target.png": "dc799f33eda9ccf94bdb3dcb9b012cac99c4a97c2167925507062608bb8177c2",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-deleted-target.png": "6fa71aa678e0c73b2e4c50cc77d933c61c8561a311a5caf4ecf9b56e8631a5ad",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-late-version-conflict.png": "6589c9bd820855d6d5f26b339240189dfa20e640bfb393567999f44b2677b5c9",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-stale-resolved.png": "ded7f37754511759799fcf15d47313310a5739b5fe88ce6f1e4663caae10104e",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson": "583a9e0070a362755db88afc3bf1f6cfcc2f357859b8da15e774c6b591cc6021",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json": "a687f2e1cc2ee4e546c3865bd91658197de239972d3e60af2bc12a098877f25a",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-changed-target.png": "4cd3e69f985df51418e3ae1a6717a05475adf157cf8c19852f492d4214568533",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-occupied-target.png": "a86c6d8388dc21cae5dae8cf3136b14ae44971938dd43f0761b46eed9e79cb44",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-deleted-target.png": "6006abf3160e175a03143138d53c49df0d643ad734edfb2813f21b098a4423f0",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-late-version-conflict.png": "0d56be574b0976ad113490123ad8bb8000157c186c843a2b54df2f9943825d69",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-stale-resolved.png": "5de2e6f8895dc4bf32d971e01bbf690e3cc69a50b5979b7a7879d35da093105c",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson": "15572744726f4e96dce5af01e4989f17103fec8c640b63d660fa5f394222bc1d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json": "e049920b0e93ff35aa27cbb7039939eb4e0d66db83ea4486f042509541898af2",
      "~/.cache/kdev-control/runs/k5943/33-chromium-task02-host-cached/desktop-stale-occupied-target.png": "6dd53187cf86f519edcdcbe66defcc26a1da195af6d67082517623f7d563c99e",
      "~/.cache/kdev-control/runs/k5943/34-mobile-task02-host-cached/phone-stale-occupied-target.png": "39e228a889e500ef5c0021cc8d1f16fb315a0456a5538e6ac0082023b9e68062"
    }
  },
  {
    "id": "partial",
    "observed": "Secret creation succeeds once, the repository binding write fails, and the editor keeps the new secret selected. Retry binds that secret without creating a duplicate.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-partial-binding-failed.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-partial-binding-retried.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-partial-binding-failed.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-partial-binding-retried.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json"
    ],
    "review": {
      "desktop/partial": {
        "capture": "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-partial-binding-failed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The failure says the secret remains and changes the primary action to Retry binding; the user can cancel or retry without repeating creation.",
        "visual": "The error is next to the retained selection and the retry action is clear in the dialog."
      },
      "phone/partial": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-partial-binding-failed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The same binding-only retry is available in the phone drawer without offering a second secret creation.",
        "visual": "The error wraps into the drawer content and Cancel/Retry binding remain visible and distinct."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree d3ec1ee22da9",
    "digest": "d3ec1ee22da981e05035fe8abe2aed59248cac07718d31ec2744cf3310c28653",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-partial-binding-failed.png": "5b9b978cf85ae6933ac182c7ba7320a590e9ed5864769cf3679bde08455bdcef",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-partial-binding-retried.png": "640d6c7b85d22fe88f05cfbf125908152c1c3a5879b60e95d56cf13a9703b452",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson": "583a9e0070a362755db88afc3bf1f6cfcc2f357859b8da15e774c6b591cc6021",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json": "a687f2e1cc2ee4e546c3865bd91658197de239972d3e60af2bc12a098877f25a",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-partial-binding-failed.png": "8a4cb6232b90cf4889791bae470ed2a71ac9902d091cc444b173919be42ed0c2",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-partial-binding-retried.png": "e38fba9f64aa2e80c5077b5c1d0405395f609b2ef69a150b18e5100817805a33",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson": "15572744726f4e96dce5af01e4989f17103fec8c640b63d660fa5f394222bc1d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json": "e049920b0e93ff35aa27cbb7039939eb4e0d66db83ea4486f042509541898af2"
    }
  },
  {
    "id": "selection",
    "observed": "Synthetic preview data labels selected, excluded, overridden, and conflicting origins. A failed preview blocks repository mutation; retry reports all three conflicting origins, and a reviewed save completes.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-conflict-launch-dispositions.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-conflict-preview-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-conflict-conflict-review.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-conflict-reviewed-save.png",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-launch-dispositions.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-preview-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-conflict-review.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-conflict-review-details.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-reviewed-save.png",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json"
    ],
    "review": {
      "desktop/conflict": {
        "capture": "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-conflict-conflict-review.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The editor names all conflicting origins and preserves an explicit Save anyway choice only after a successful review; preview failure blocks Save.",
        "visual": "The source rows and conflict warning are readable in the centered dialog, with the recovery and save controls visible."
      },
      "phone/conflict": {
        "capture": "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-conflict-review-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The source list can be scrolled to inspect the third origin while Save remains available after review.",
        "visual": "The phone drawer shows all three conflict origins after scrolling, and the footer remains visible with no clipped row or action."
      }
    },
    "attempt": 1,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree d3ec1ee22da9",
    "digest": "d3ec1ee22da981e05035fe8abe2aed59248cac07718d31ec2744cf3310c28653",
    "verdict": "pass",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-conflict-launch-dispositions.png": "78472d3fed95c9e120df049269e55d5f538a82b4be1be2a2ddb9e98f5da478c9",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-conflict-preview-unavailable.png": "62920e26fc59bd63ba18aad57e64953366dbd56aa88c7ed3277b7b63ccaa5a9a",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-conflict-conflict-review.png": "5a0116051a8be44645aafe59033e4c23d15ef7640e19419f79eb4700a4e1abaf",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/desktop-conflict-reviewed-save.png": "ea074e1b643a37a139d3c76525a9adccf6617d67624a1f3bbd9e79bef817e32c",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/environment-journeys.ndjson": "583a9e0070a362755db88afc3bf1f6cfcc2f357859b8da15e774c6b591cc6021",
      "~/.cache/kdev-control/runs/k5943/35-chromium-task02-heading-fix-fresh/runner-summary.json": "a687f2e1cc2ee4e546c3865bd91658197de239972d3e60af2bc12a098877f25a",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-launch-dispositions.png": "5f745043cee687c2c54768b6e6f1b8f52804083117ce3a02619ee2f27c4e0fa6",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-preview-unavailable.png": "4eb7b4fbc521bd80f07ed92ed8dcb4bf84823d24f584a2f9b11c14e0d31241c9",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-conflict-review.png": "ac6ae1f36019b1703b22b0ba83afcb90763c3c5568fea8a2aa724978b3841665",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-conflict-review-details.png": "44f1903e152feeba7ebb03ea2b32b3c12b566993842c5bfe9465d7b9e3899c6e",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/phone-conflict-reviewed-save.png": "e8ef0b1dbd0ef2bb02279c61f534e64f6204445233483c1741444802f8b11924",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/environment-journeys.ndjson": "15572744726f4e96dce5af01e4989f17103fec8c640b63d660fa5f394222bc1d",
      "~/.cache/kdev-control/runs/k5943/36-mobile-task02-heading-fix-cached/runner-summary.json": "e049920b0e93ff35aa27cbb7039939eb4e0d66db83ea4486f042509541898af2"
    }
  },
  {
    "id": "scope",
    "observed": "An authorized owner binds an existing Workspace secret, cancels a creation without writing, then creates and binds a Workspace secret. The editor and creation form disclose workspace, repository, key, owner, scope, use policy, and effect. Maintainer and viewer controls are absent; server mutations are denied.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-create-binding-disclosure.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-create-secret-create-context.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-create-scope-owner.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-create-binding-disclosure.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-create-secret-create-context.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-create-scope-owner.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-denied-scope-viewer.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/create": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-create-secret-create-context.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "Selecting an existing secret and creating one stay in the same binding flow; the creation step repeats its scope and effect, and cancel exits without writing.",
        "visual": "The centered form orders context before inputs and ownership controls; labels and footer actions are readable without clipping."
      },
      "phone/create": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-create-secret-create-context.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The phone drawer keeps scope disclosure, owner/use policy, fields, and cancel/save together; the journey returns to the binding without losing scope.",
        "visual": "Text wraps cleanly and the full form and footer fit the captured phone viewport. Playwright mobile emulation does not render an OS soft keyboard, so a physical keyboard overlay is not covered."
      },
      "phone/denied": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-denied-scope-viewer.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The viewer can inspect the attached binding but has no add control; the server also denies writes for viewer and maintainer.",
        "visual": "The read-only marker and binding rows are legible, with no misleading edit affordance."
      }
    },
    "attempt": 2,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 2669c38ff9cf",
    "digest": "2669c38ff9cf574613f2ef18dce62e5e9605baacbccc9fd62db66a015e09aeb9",
    "verdict": "pass",
    "resolution": "Repeated all scenarios after the session freshness and binding review fixes on the final host build.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-create-binding-disclosure.png": "6d361b18a9cefab15d3853e7a63038eb62990e67eb6e2f9e2900aa52c093f74d",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-create-secret-create-context.png": "be253b1d1c6045224f4a28014c992f3d671db12dd2732c70f3a40e0eaee81a75",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-create-scope-owner.png": "8a6a793b712979188dd4844b6fbca0920192a324e72affef8c0535a276565658",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-create-binding-disclosure.png": "0898d2c8c0313da399197e3c3ed881e55089e184a607f42498a59bbd26e9f1ec",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-create-secret-create-context.png": "6bb7d2eaaf811461e07643a5e8b14283fab749efb62d144dae605e9d2004f365",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-create-scope-owner.png": "a9ba44bc850f70dc8ae439184662e78675baaa617f4e5a3516d2f7b83f3049f8",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-denied-scope-viewer.png": "5b75f86efffa0d99055f638d95dc76f0b2b2d70d8e804a98629832c505728272",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  },
  {
    "id": "stale",
    "observed": "Changed, deleted, and occupied targets are rejected until the user reloads and reviews. A late HTTP 409 also requires review. Retrying preserves unrelated concurrent updates and applies the intended binding. The first captures showed the review instruction duplicated in the status heading and alert; the heading now reads \u201cLatest bindings\u201d in fresh captures.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-changed-target.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-occupied-target.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-deleted-target.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-late-version-conflict.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-resolved.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-changed-target.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-occupied-target.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-deleted-target.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-late-version-conflict.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-resolved.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/stale": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-occupied-target.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The latest binding list is shown before a retry; the draft and unrelated edits remain available without silent overwrite.",
        "visual": "The latest bindings heading is distinct from the actionable alert, and the current list and recovery controls remain readable in the dialog."
      },
      "phone/stale": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-occupied-target.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The drawer retains the draft and presents the latest state before retry; cancel remains available.",
        "visual": "The \u201cLatest bindings\u201d heading is distinct from the alert; the review list scrolls within the drawer and its footer stays visible."
      }
    },
    "attempt": 2,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 2669c38ff9cf",
    "digest": "2669c38ff9cf574613f2ef18dce62e5e9605baacbccc9fd62db66a015e09aeb9",
    "verdict": "pass",
    "resolution": "Repeated all scenarios after the session freshness and binding review fixes on the final host build.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-changed-target.png": "e43caef955b70583a140dc44ee506913d846a74c349ba783bdfa1b97aa28bdb7",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-occupied-target.png": "14b8833d5ecbc9ed9da1129fd37a84d4f449ef06f3d80c7f0397ab733870bb98",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-deleted-target.png": "f1d0e2f53fdd455406fb197d7621b8f0d8d308a717b7beca3fc10d5d62498d3f",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-late-version-conflict.png": "99435ff82a49384b2a95be7187427aafbce9b3a68853f19e7e46ee34c39200c9",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-stale-resolved.png": "35fd0cbd5bfbbeaa020a4ada4daf7e925977bce36208540f6a2c500e4de866b3",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-changed-target.png": "57267e5f25d24bac574a7922d162056cd7a64b43e9c82bd1450f71abaf161a6f",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-occupied-target.png": "b1c9110472ebb44cca03653568e1f1d85e57720b7cca8102d3e6da247ab0cd9c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-deleted-target.png": "544c5ffe092233b4b16dce1a27880afdcef98f099f5997366fac3b6d30624e53",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-late-version-conflict.png": "fc2f8750d0903b59f40d4b6bbdc40ebf22b99b1d23204243408f7a5fb0b8657b",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-stale-resolved.png": "919153f71135b40763ac69472a53ad8d8f14192309eaee9e5338d262987ac363",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  },
  {
    "id": "partial",
    "observed": "Secret creation succeeds once, the repository binding write fails, and the editor keeps the new secret selected. Retry binds that secret without creating a duplicate.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-partial-binding-failed.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-partial-binding-retried.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-partial-binding-failed.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-partial-binding-retried.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/partial": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-partial-binding-failed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The failure says the secret remains and changes the primary action to Retry binding; the user can cancel or retry without repeating creation.",
        "visual": "The error is next to the retained selection and the retry action is clear in the dialog."
      },
      "phone/partial": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-partial-binding-failed.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The same binding-only retry is available in the phone drawer without offering a second secret creation.",
        "visual": "The error wraps into the drawer content and Cancel/Retry binding remain visible and distinct."
      }
    },
    "attempt": 2,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 2669c38ff9cf",
    "digest": "2669c38ff9cf574613f2ef18dce62e5e9605baacbccc9fd62db66a015e09aeb9",
    "verdict": "pass",
    "resolution": "Repeated all scenarios after the session freshness and binding review fixes on the final host build.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-partial-binding-failed.png": "a717f545830768615263036fd47c48a94cde39a3fe0841b894e7985a19fc5cf2",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-partial-binding-retried.png": "c198583138cc12d0de2d0fef3e8ab088707be5b8842e05287d348140181cc3a4",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-partial-binding-failed.png": "6e579b425bbce6d22827337c5fca71fa7744efdf984879e10732e5e17207445b",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-partial-binding-retried.png": "85032833d9f3fdeb13fad5950b6c87b8212e69d21a3a70a05db7adf704614caa",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  },
  {
    "id": "selection",
    "observed": "Synthetic preview data labels selected, excluded, overridden, and conflicting origins. A failed preview blocks repository mutation; retry reports all three conflicting origins, and a reviewed save completes.",
    "evidence": [
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-conflict-launch-dispositions.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-conflict-preview-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-conflict-conflict-review.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-conflict-reviewed-save.png",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-launch-dispositions.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-preview-unavailable.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-conflict-review.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-conflict-review-details.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-reviewed-save.png",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json"
    ],
    "review": {
      "desktop/conflict": {
        "capture": "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-conflict-conflict-review.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The editor names all conflicting origins and preserves an explicit Save anyway choice only after a successful review; preview failure blocks Save.",
        "visual": "The source rows and conflict warning are readable in the centered dialog, with the recovery and save controls visible."
      },
      "phone/conflict": {
        "capture": "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-conflict-review-details.png",
        "simplicity_verdict": "pass",
        "visual_verdict": "pass",
        "simplicity": "The source list can be scrolled to inspect the third origin while Save remains available after review.",
        "visual": "The phone drawer shows all three conflict origins after scrolling, and the footer remains visible with no clipped row or action."
      }
    },
    "attempt": 2,
    "revision": "9dc0bb220854dec6497b223d649949a49c7b226f + working tree 2669c38ff9cf",
    "digest": "2669c38ff9cf574613f2ef18dce62e5e9605baacbccc9fd62db66a015e09aeb9",
    "verdict": "pass",
    "resolution": "Repeated all scenarios after the session freshness and binding review fixes on the final host build.",
    "sha256": {
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-conflict-launch-dispositions.png": "6ec2b36118ea9ef411a33113a60683a7188d10a42fc603f4715ae9c520ea3c6b",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-conflict-preview-unavailable.png": "a57972cf8da883054a4d64e97483be4831f090ff92363c1a07e12cf35630a52a",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-conflict-conflict-review.png": "8e6310f8dba7409bf5f66ed22a7854bfc36588864d05826e546d7bdc0d0e7445",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/desktop-conflict-reviewed-save.png": "36abac8d6a1b940751b27967d60d186d67924d5589cc15b43922e72fb106c19c",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/environment-journeys.ndjson": "70238332351357592e6c539404a95f5f1391115dffa158e93c8baf352ef61aed",
      "~/.cache/kdev-control/runs/k5943/45-chromium-final-host-task03/runner-summary.json": "aab64b8c42afdfd347f3d583825a71feea3a9a6d696daf24c2740f7179566b28",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-launch-dispositions.png": "73ce276df08e6a3547bec2e3564650311d76255971e66d04cf42acd8b14525e9",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-preview-unavailable.png": "8f8eb762936d846768fd013bc1a40c2c777dfa2ed4dab0892348503844ff1f22",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-conflict-review.png": "fe48b68901c5ad867948d8c5e4d7a1d3a4870da52f50b4e4b3d584d169a1b76b",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-conflict-review-details.png": "14d5647de8a98c8846651725fa732838c0d97d98255a04ba0d9cb5ce002bd588",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/phone-conflict-reviewed-save.png": "e4ed4a66bd57402ae568b8b479d624c8dc6335b334ff05efb45d95e83d890a8c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/environment-journeys.ndjson": "c3d8e88fb9e158a38e820eeb24b5461e6a69000e9c3cd5282175d2e2aade780c",
      "~/.cache/kdev-control/runs/k5943/46-mobile-final-host-cached-task03/runner-summary.json": "cebf1019ed023aa71918f67779b125f11d201d7537b56a45a92c2e9ed608c76b"
    }
  }
]
```
