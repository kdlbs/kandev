---
status: implemented
requirements:
  - REQ-WORKSPACES-REPOSITORY-SAVE-001
system_design:
  - ../../specs/workspaces/system-design/local-repositories.md
---

# Repair the New Task picker after a local repository save

## Reproduction and root cause

In an empty workspace, open New Task and the repository picker. Close the task dialog. Open Settings → Workspaces → your workspace → Repositories → Add repository → Local repository. Validate an accessible local Git path. Click Use Repository and Save changes. Use the in-app Home link and reopen New Task. The expected saved record is absent and Start task remains disabled after entering a prompt. Desktop Chromium reproduced the failure twice, including in a clean browser context and second empty workspace. The picker refresh action and page reload recovered it. The accessibility snapshots recorded the empty picker after the save and the canonical repository after refresh.

The Settings save callback updates the page's draft and accepted baseline but omits the canonical workspace repository inventory. The task dialog skips initial fetch when that workspace's inventory is already loaded. The dashboard can therefore still retain its earlier empty list. This trace holds on GitHub main `f145d350fb849a85e4cbc2f38b145e191b6af141`. PR #3656 is related to mixed repository selection. Its repository hook patch exposes `isLoaded` and does not change Settings publication.

## Scope and approach

[Workspace settings requirements](../../specs/workspaces/requirements/workspace-settings-updates.md#req-workspaces-repository-save-001-repository-settings-acknowledgements) define the saved entry guarantee.

Publish accepted local repository metadata from Settings to the existing shared inventory. Preserve failure, partial script save, workspace identity, and cold-list semantics. Protect the publication from an older full-list response using the existing read ownership conventions. Preserve desktop and phone picker composition. Cross-client synchronization, remote registration, repository deletion, native discovery, and alternate task draft composition are outside this repair.

The Settings publisher uses the existing upsert and the authorization and
workspace context captured at Save. A per-workspace revision separates reads
that start before and after a publication. The shared inventory reader rejects
older results and requests the current complete list. Task enrichment carries
its read revision through hydration and omits a stale inventory snapshot.
Retain existing script retry semantics.

## ASCII UI preview

UI-01 uses the current desktop popover and phone picker. The content shown is the saved repository. Existing navigation, scroll owner, controls, and touch targets apply.

```text
Desktop popover                     Phone task form picker
+-----------------------------+     +-----------------------------+
| Search repositories  [..]   |     | Search repositories         |
| desktop  /.../repos/desktop  |     | desktop                     |
+-----------------------------+     | /.../repos/desktop          |
                                    +-----------------------------+
```

The previous desktop picker showed “No repositories” in the same spot. An empty phone picker before persistence is expected. Both should offer the saved entry in the same client after persistence.

## Verification and order

Complete [Task 01](task-01-publish-settings-save.md) as a single vertical slice. Start with the focused desktop and phone regression and save-publication checks. Record the expected failure before production changes, then run the targeted work-order validation. The existing public workflow remains accurate. Review the first-task and workspace documentation during implementation for any stale workaround instruction.

## Verification results

The targeted Vitest run passed 137 tests across eight suites. Typecheck,
targeted Oxlint, specification catalog validation, specification lint, and
`git diff --check` passed. The focused Chromium desktop and Pixel 5
`mobile-chrome` tests passed. Each captured the saved repository in the
picker before selection and verified that Start task became enabled. The Pixel 5
result used browser emulation. Physical phone validation was unavailable.

## Risks

A partial list may appear complete if the upsert changes the loaded flag. A late list response may erase the acknowledged metadata. A saved row must never enter the wrong workspace. Keep scripts and editor state out of the serialized inventory object.
