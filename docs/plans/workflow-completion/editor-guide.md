# Natural-language step editor

This is the selected design for [05-editor](task-05-editor.md) and [11-journey](task-11-journey.md). Read alongside the [requirements](../../specs/tasks/requirements/workflow-completion.md), [policy contract](../../specs/tasks/system-design/workflow-completion.md#policy-and-projection) and [plan](plan.md). The reference PNGs show a browser prototype inside Kandev. They are design inputs only. Capture fresh evidence from the implemented editor.

## Reference gallery

The gallery links to the original approved captures at an immutable revision of this branch. Open both overview images before editing. Compare each subsequent image with its corresponding state. Desktop is Chromium at 1250 × 910 CSS pixels. Phone is 390 × 844. Both use English, light theme, default text size, device scale factor 1 and the compact workflow list expanded to Development. Keep the existing settings shell. Match the panel relative to its container regardless of scroll position or workspace name.

| ID | Open this state | Desktop | Phone |
| --- | --- | --- | --- |
| UI-01a | Select In Progress with settings collapsed | [Overview](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/overview-desktop.png) | [Overview](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/overview-phone.png) |
| UI-01b | Select the agent phrase | [Agent](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/agent-desktop.png) | [Agent](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/agent-phone.png) |
| UI-01c | Select the completion phrase | [Presets](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/completion-desktop.png) | [Presets](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/completion-phone.png) |
| UI-01d | Choose Custom conditions and check thread resolution | [Custom](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/custom-desktop.png) | [Custom](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/custom-phone.png) |
| UI-01e | Open Add rule on a step with three moves | [Rules](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/rules-desktop.png) | [Rules](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/rules-phone.png) |
| UI-01f | Expand Agent & conversation | [Conversation](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/session-desktop.png) | [Conversation](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/session-phone.png) |
| UI-01g | Expand Step behavior (reference shows former label) | [Cancellation](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/exit-desktop.png) | [Cancellation](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/exit-phone.png) |
| UI-01h | Expand Capacity & queue | [Capacity](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/advanced-desktop.png) | [Capacity](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/advanced-phone.png) |
| UI-01i | Expand Board & access | [Board](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/board-desktop.png) | [Board](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/board-phone.png) |
| UI-01j | Expand Hold & archive | [Archive](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/archive-desktop.png) | [Archive](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/archive-phone.png) |
| UI-01k | Attempt an incompatible PR closed move | [Conflict](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/conflict-desktop.png) | [Conflict](https://github.com/kdlbs/kandev/blob/c36d238eebc3529376c69b25e9b1c3235098e701/docs/plans/workflow-completion/references/conflict-phone.png) |

### Reproducible states

- Seed a throwaway workflow with Backlog, In Progress (blue, starting step), Review (amber) and Done (green). Use existing step colors. In Progress starts automatically using task defaults, ordinary mode, original settings, manual moves and command-panel visibility on, hold and archive off, WIP 3, feeder Backlog. Prompt text is “Implement the requested changes and run the relevant tests.” The move is explicitly to Review on turn completion, signal off, cancellation actions off. Set ready and required CI only. These values reproduce the mock, never new defaults.
- UI-01d shows the custom editor mid-edit. After the change, summarize both requirements in the closed rule. UI-01e uses a separate valid step configuration with no PR policy, signal on, children complete → Review and PR merged → Done. UI-01k adds PR closed → Backlog to the original ready configuration as an invalid local draft. Never persist that combination.
- UI-01f through j each open exactly one group. Exercise the final-step-only completion field in UI-01g on a final step. The prototype displays this line on In Progress for illustration. Preserve existing eligibility in production. Show session controls only where supported by the real target. Keep the preview's grouping and spacing when lines are absent.
- Also capture an untouched default workflow with no policy and a manual step. Opening the panel must perform zero writes. A screenshot's example data must never be hardcoded in application logic.

## Layout contract

One selected step expands inline immediately below the existing workflow strip. Retain the strip, horizontal phone navigation, ordering handles, selection colors, workflow-level disclosure, export and duplicate actions. Replace the selected step's grid and always-visible checkbox rows. Do not mount a second editor, add tabs or move the entire step into a drawer.

1. Header from left to right — step color dot, editable name, pencil, conditional Start step badge, flexible spacer and ellipsis menu. Pencil edits name inline. Dot opens the existing color choices. Ellipsis exposes rename, color and existing delete behavior including safeguards. Never confuse deletion of a step with Delete Workflow. Keep the badge synchronized with the starting step.
2. First sentence — Start [automatically] with [the default agent]. These are two controls. The rest is translated connective text.
3. Instructions — heading left, Templates right, full-width prompt editor beneath. Collapse the template choices into the Templates menu at phone widths. Keep editing, template application, saved prompt references, placeholder insertion, expansion and current undo behavior. Show the placeholder and mention hint on the editor's lower border and keep the expand affordance at the lower right. Preserve help for {{ placeholders. Do not write placeholder text into an empty prompt.
4. Rules — primary move, any configured additional moves, then + Add rule on the left. Show Unsaved on the right during a conflict. Preserve workflow save feedback. Keep recovery and field errors by the affected rule.
5. Footer — one border and a full-width Step settings button. Chevron then title on the left, muted summary on the right. Show a meaningful non-default such as “Limit 3 tasks” or a localized count of changed groups. Leave blank for defaults. Expanding it reveals five groups. Report invalid hidden sections and expand the first failing control on attempted save.

### Measurements

Use Kandev theme tokens and shared controls. The following CSS pixel values and sRGB colors describe the light references. Match computed appearance with theme primitives and preserve contrast in dark mode. No screenshot colors should override user theme settings.

| Element | Desktop | Phone |
| --- | --- | --- |
| Panel | Available width, 16 top gap, 1 border near #dedfe4, 10 radius, no shadow | Same, about 324 wide in the reference shell |
| Header | 14 vertical × 20 horizontal padding, 12 gap, 11 dot, 16/600 title, 12 badge | 13 × 14, 8 gap, 15/600 title, wrap long names |
| Body | 18 × 20 padding, 18 between blocks, 14 type, 1.45 line height | 14 padding, 16 gaps, 14 type |
| Phrase | 14/500, 20 line height, 5 × 9 padding, 6 radius, 7 gap, 14 down chevron | 13/500, 6 × 8 padding, 6 gap, about 37 visible height |
| Phrase color | #4338ca text on #f1f0ff, #6158e9 icon, 2 focus outline near #a29bfd | Same appearance with touch hit area at least 44 × 44 |
| Instructions | 7 label gap, 100 minimum height, 11 × 12 padding, 7 radius, 1 border, 12 helper | 92 minimum, grow with content |
| Rule list | 12 row gap, 8 inline gap, secondary remove icon at far right, 13 Add rule | Wrap logical pairs, 7 inline gap and non-overlapping targets |
| Footer and groups | 14 × 20 padding, 48 minimum height, 13 label, 14 group title, 13 gray summary, 16 icons | 13 × 14, summary under label indented 26, allow wrap |
| Expanded group | Hairline separators, 13 vertical row padding, child sentences indented 29, 13 gap | Child sentences flush with group edge |
| Menu | 326 wide, 6 padding, 11 radius, 1 border, subtle elevation, rows at least 35 high, 13 text, 12 helper | Full-width bottom sheet, 16 top radii, 10 × 12 padding plus 18 and safe inset below, 14 rows, 16 title |
| Conflict | 10 × 12 padding, 6 radius, 13 type, 8 gap, amber icon and bold lead on light amber | Wrap body, retain actions and Unsaved |

Desktop placement follows the active phrase. Prefer below the agent control and to the right of the rule when space permits. Keep the focused phrase visible. Shift or flip within the viewport, allow one scrolling menu body and keep the footer reachable. Selected item has a check and tinted background. Keep icons, descriptions and dividers as shown. Use existing Tabler icons and @kandev/ui primitives. Use the application's responsive breakpoint hook at 768 and existing safe-area drawer/menu patterns. Test the existing 640 menu boundary too. Avoid double backdrops.

At phone width render “Start [automatically]” and “with [the default agent]” on successive lines. Keep “When [condition]” and “move to [Review]” together as pairs whenever they fit. Translate whole sentences with reorderable named controls. Long values may wrap inside a button, with a persistent accessible name. Never hide a condition, destination or error behind ellipsis alone. Use one column, with no horizontal scrolling except the existing workflow strip. Menus open as sheets with title and close button, preserving the underlying draft and scroll position. Honor reduced motion.

## Editing contract

Use structured fields for every highlighted phrase. Do not parse prose or store translated strings. Use the same step draft and settings save coordinator for every path. Preserve the existing WorkflowStep payload outside the fields explicitly changed.

Valid edits to an existing workflow persist through a short background autosave. Keep the local draft and explicit Save changes affordance visible; suppress navigation risk only while the current revision matches the last background-saved revision. Temporary workflows stay explicit-save until created. Reloading after background autosave shows the persisted values, and failed background saves leave the draft repairable.

### Start and agent

- Automatically or manually toggles only the auto_start_agent entry action. Keep is_start_step independent. Reflect the badge immediately when changing the start designation through Board & access. Never silently reroute a conversation when changing launch mode.
- In order, show Task default, Initial conversation, Conversation from a step, Choose an agent profile and Conversation settings. Include descriptions and a selected check as in UI-01b. Use existing source eligibility, session_target and agent_profile_id handling. Only an eligible earlier direct source can be selected. Explain empty, missing, unhealthy and invalid sources. Preserve repair, undo and clear actions. Reuse healthy profile selection and its lifecycle controls. Conversation settings opens the same Agent & conversation group.
- The closed phrase reads “the default agent”, “the initial conversation”, “the conversation from {step}” or the chosen profile. Resolve names by ID and reflect renames. Ownership is derived. No model-specific options or owner picker.

### Completion and destination

The first condition menu has Move when, Pull request and Custom conditions in that order. Match UI-01c. The following table specifies the complete edit. Preserve the destination, other actions, auto-start, cancellation and all unrelated fields.

| Selection | Policy | Signal behavior |
| --- | --- | --- |
| The turn ends | Clear policy | Set auto_advance_requires_signal false |
| The agent signals completion | Clear policy | Set it true |
| An open PR exists | open, all optional predicates false | Preserve |
| A draft PR exists | draft, all optional predicates false | Preserve |
| PR is ready for review | ready, all optional predicates false | Preserve |
| PR is ready and checks pass | ready, required_ci true only | Preserve |
| Custom conditions… | Current PR state plus independent required_ci, resolved_threads and human_approval | Preserve |
| Reset in Custom | Explicit null for completion_conditions | Preserve |

A PR choice applies only to a compatible turn-completion move. If an explicit signal is also required, show “After the agent signals completion” with the PR rule, including on reload. Edit signal timing inside Custom conditions for PR rules. Keep every move in the sentence list only. A non-preset combination summarizes all selected conditions in plain language, for example “PR is ready, checks pass and threads are resolved”. Only the “and checks pass” preset adds required CI. The plain ready preset checks PR state alone. Keep human approval, agent completion and reviewer verdict distinct.

Custom replaces the menu content in place. Show Back, the PR state selector, Also require, the three independent checkboxes, Reset and Done. Entering custom for the first time starts with open and no checks selected without writing. Changes flow through normal draft autosave. Done only closes. Back returns to presets. Escape and outside dismissal do not roll back valid changes. Reset removes the PR policy and returns to the corresponding local label. Opening, closing and switching menus alone never mutate a workflow.

Destination choices map to no movement, move_to_next, move_to_previous or move_to_step by ID. Display relative choices as “next step” or “previous step” even when a named destination currently coincides. Show the color dot for an explicit step. Exclude self, preserve existing eligibility, indicate a missing target and offer repair. Never turn a relative move into an explicit ID on reorder. For no movement show “When [the turn ends] [wait for the user]” without dormant PR options. Keep manual and terminal steps free of fabricated transitions. Removing a gated move requires clearing its policy explicitly or repairing the draft.

### Add rule and conflicts

Present A turn starts, A turn ends, All child tasks finish, A PR is merged and A PR is closed. Map respectively to on_turn_start, on_turn_complete, on_children_completed, on_pr_merged and on_pr_closed. Mark configured events “Already configured” and prevent duplicate moves. Choose an event then a destination. Abandoning an incomplete choice leaves no draft action. Show the primary completion sentence first when present, then other configured events in the menu's order. Each secondary row has a named Remove action. Primary removal uses the no-move destination. A change affects only that event's move. Preserve other action types, order, options, guard metadata and unknown imported fields. If a valid existing configuration cannot round-trip through a sentence, expose its existing editor or an explicit read-only explanation and preserve the data.

Use the [same eligibility check as the backend](../../specs/tasks/system-design/workflow-completion.md#eligible-trigger-combinations). Prevent incompatible new PR policies on mixed or terminal steps. If a draft becomes incompatible, retain both sides visibly, stop invalid autosave and use UI-01k. For closed or merged PRs say “These rules conflict. PR checks need an open PR. Remove this move or change the completion rule before saving.” For other incompatible triggers name that trigger and explain that PR checks require a turn-completion move only. Recover by removing the incompatible move or clearing PR checks. Never silently clear a user's existing policy. A failed save keeps the local draft, with the existing retry and discard affordances. On stale WS updates reconcile by step ID and version before retry.

### Step settings

Use a single accordion with one open group at a time. Closed groups summarize effective values. Opening or closing a group is view state. Preserve hidden edits and dirty indicators. Do not duplicate settings in another panel.

| Group | Visible sentences and retained behavior |
| --- | --- |
| Agent & conversation | On entry [reuse the conversation], Start in [normal mode], Keep [original session settings], On exit [park the conversation]. Bind existing profile_session_start_policy and profile_session_end_policy, reset_agent_context restrictions, enable_plan_mode and override editor. Keep conditional rules, carry warnings and pending configuration resolution. Offer existing disable_plan_mode choices independently at turn completion and exit when applicable. |
| Step behavior | Show only when cancellation, disabling plan mode on exit or final-step completion applies. If cancelled [stay on this step / run completion actions] maps to cancel_triggers_turn_complete. On entry [keep the task open / complete the task] maps to complete_task_on_enter only for the final eligible step. Keep source exit and destination entry separate. |
| Capacity & queue | Allow up to [3] active tasks, Pull new tasks from [Backlog]. Preserve numeric input, zero as unlimited, no feeder, valid other-step IDs, feeder guidance and existing cycle diagnostics. |
| Board & access | [Allow] manual moves, [Show] in the command panel, [Use] as the starting step. Reuse allow_manual_move, show_in_command_panel and is_start_step validation, including exclusive start selection. |
| Hold & archive | Hold step [Off] retains stage_type semantics and restores the previous type on release. Auto-archive [Off] enables the existing hours field when turned on. Preserve auto_archive_after_hours validation and disable behavior. |

## Implementation and review

- Start in StepConfigPanel in apps/web/components/settings/workflow-pipeline-editor-panels.tsx. Compose small header, phrase, rule and settings components. Use useStepActions and existing selectors, prompt and WIP controls. Keep the existing panel ID, dirty markers, read-only state, source repair and debounced name and prompt behavior. Key drafts by step ID. Guard step switches during pending edits, stale responses, deleted steps and hot WS refreshes. Do not lose prompts or write them to another step. Update affected page objects to operate visible controls.
- Preserve visible help, permission boundaries and error feedback. In read-only mode allow inspection and expansion with no writes or destructive actions. Keep machine facts out of the editor. The task-level wait and recovery row remains UI-02 and UI-03 in the manifest.
- Each phrase is a keyboard button with an accessible purpose and value. Use native menu/listbox behavior, expanded state, arrows, Enter or Space, Escape and focus return. Provide accessible names for dot, pencil, close, expand and remove. Trap focus only in modal surfaces. Announce errors and save outcomes once. No hover-only controls or color-only signals. Use i18next in every locale. Test pseudo-localized long names, light and dark themes, keyboard-only and coarse and fine pointers.
- Compare each pair at the exact reference viewports after fonts settle. Record actual screenshots, measured panel geometry, wrapping, selected markers, open surface, dirty state and independent persisted readback. Match the reference order, density, example values and control hierarchy. Investigate spacing differences over 4 CSS pixels in stable panel regions at the reference size. Ignore browser font rasterization, unrelated shell content and ambient scroll. Document differences for real eligibility, dynamic content, localized text, safe area and required touch targets. Measure non-overlapping 44 × 44 minimum phone targets, including icon buttons. Check 320 × 640, 639/640 and 767/768 widths, 200% zoom and mobile keyboard recovery.
- Keep the original PNGs immutable across implementation attempts. Do not ship them in the app, use them as passing screenshots, or update them to conceal drift. Record actual captures privately under the work order's evidence rules. Independent review compares the rendered product with these same references.
