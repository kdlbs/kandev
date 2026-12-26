---
status: current
system: tasks
requirements:
  - REQ-TASKS-CREATE-DISABLED-REASON-001
---

# New task start guidance

## Purpose and boundaries

The New Task footer consumes the same creation state as the composer shortcut.
Keep the explanation local to the dialog. No new request, stored flag, timer
or submission path is necessary. The [last-used settings contract](../../../decisions/0028-task-create-last-used-source-of-truth.md)
and [agent recovery rules](task-create-agent-executor-compatibility.md) remain unchanged.

## Requirement mapping

| Requirement | Criteria | Sections |
| --- | --- | --- |
| REQ-TASKS-CREATE-DISABLED-REASON-001 | .1, .4, .5 | [Footer](#footer), [Responsive layout](#responsive-layout) |
| REQ-TASKS-CREATE-DISABLED-REASON-001 | .2, .3 | [Reason selection](#reason-selection), [Recovery](#recovery) |

## Reason selection

Use the existing path in `apps/web/components/`. In `TaskCreateDialogFooter`,
use `computeFooterState` for the actual primary variant and disabled flag.
Show the resolved description only in create mode when that primary is
disabled and submission is idle. Match `isNativeSubmitDisabled` and leave
`guardedHandleSubmit`, the composer shortcut and alternate gates intact.

1. Keep the priority in `buildDialogFooterProps`. The caller, attachment
   upload, saved base, workflow override, executor ownership and source policy
   can each supply a reason. Keep caller localization. In the Improve Kandev
   wrapper, use `common:couldNotPrepareImproveKandev` for preparation failure.
   The existing error panel supplies detail and the Retry button. Its current
   one-word footer value, “Retry”, looks like another control.
2. Keep `computeDisabledReason` and `baseReason` for ordered field checks.
   Check the prompt for automatic titles or the title for manual titles.
   Then check repository selection, source readiness, workspace, workflow,
   compatibility and the agent required by Start task. A blank prompt with a manual title
   can allow Start Plan Mode. Never infer a missing prompt from the button label.
3. Preserve the cause inside `computeHasAllBranches` in
   `task-create-dialog-prop-builders.ts`. Factor the existing calculation into
   one result for ready, missing selection, missing branch, provider loading
   or provider unavailable. Keep its boolean projection for current consumers.
   Use the same populated rows and `isPickerRemoteProviderUnavailable` predicate.
   For a gated provider row prefer the provider reason over a branch prompt.
   Explicit loading uses `task:loadingRepositories`. Failed, unavailable or
   missing readiness uses `task:repositorySelectionUnavailable`, consistent
   with the row's connection error. Only a genuine branch gap gets
   `task:reasonSelectBranch`. Keep the existing exemptions for no repository,
   folders, empty drafts that allow no source and URLs without a provider.
   For the first remote row without a branch, read the branch and pull
   request caches. Distinguish loading, a failed request and an empty list.
   Use the repository name in the message. Keep the existing per-row branch
   selection effect mounted with the draft, outside the mobile sheet.
   Preserve explicit picks and the priority of a pull request head over
   the default branch. Skip this check when the row already has a branch.
4. Pass the cause at the existing branch check in create mode. Do not promote
   it above caller or title reasons. Use `resolveDisabledReason` for translated
   keys and profile names. Localize branch recovery messages in each supported locale.

## Footer

Render one plain, sentence-case status in the footer, outside the disabled
button and its opacity treatment. Use the existing small text and readable
foreground tokens. Keep guidance visually stronger than executor hints and
quieter than the primary action. Pair the explanation with a decorative
attention icon. Use a tinted background on phones. For a missing title
or prompt, make the message a button with an upward arrow on phones.
The button must have type `button`. Focus the named title in the same form
or use the prompt handle to return from preview and focus the editor.
For an empty remote, focus its repository control. For a failed lookup,
focus its Retry button. On touch layouts open the repository sheet for
either action. Use the same form and the stable row key.
Only explicit activation moves focus. Other reasons stay informational.

Avoid announcing the same provider error twice. When the row already
announces that error, keep its visible recovery controls and give one region
ownership of the announcement.

Keep one stable `role="status"` node with a dialog-local `useId` and
`aria-atomic="true"`. Keep the same content while the reason is unchanged. Pass its ID through `SubmitAction`
to the actual submit button in `StartTaskSplitButton` or `DefaultSubmitButton`
via `aria-describedby` only while the reason applies. Leave Cancel, the chevron
and alternative actions independent. Keep the empty region accessible without
occupying space. Avoid remounting it when the label changes. Retain the enabled
desktop `KeyboardShortcutTooltip`. Suppress the creation tooltip while blocked
and on phones. Preserve existing behavior for edit and session modes.

## Responsive layout

- Desktop uses the flexible space before the right-aligned Cancel and primary
  group. Stack any supporting notice separately under the reason in that space.
  Allow text to wrap, keeping the buttons at their existing size.
- On phones, enter through the existing board add button. Follow the
  full-height dialog and the fixed status/action pattern in
  `TaskCreateDialogRecoveryPanel`. This is a short instruction within a draft.
  Place one full-width instruction directly above a row with Cancel and
  the primary action. Give the primary action the remaining width.
  While blocked, suppress the routine executor hint in the phone footer.
  Keep the empty scratch workspace notice when the last source is removed.
  Keep source notices and field recovery links. Put Plan mode and Create
  only together below the main row when available. On phones below 520 CSS
  pixels in height, retain the compact menu for those options.
- Reuse `useResponsiveBreakpoint`, `shouldUseCompactPhoneViewport` and
  `TaskCreateDialogFooterSlot`. Keep the footer within the visual viewport,
  with bottom safe-area padding. The form body owns ordinary scrolling.
  Keep secondary notices in the compact body. Wrap unbroken names within
  the available width. If extreme text would displace the body or controls,
  bound only that overflowing status and allow keyboard and touch scrolling
  through its full text. Preserve 44 px touch targets and 28 px desktop buttons.

## Recovery

Recompute from current props on each render. Keep inline field recovery,
credential links and submission errors. The in-flight label and spinner take
over during submission. If creation returns to idle, reevaluate the current
draft. When `recoveryActive` replaces the footer, the recovery panel owns
status. Never reuse an earlier reason across dialog openings.
