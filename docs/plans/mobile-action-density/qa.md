# Mobile journey review

Reviewed the current product before implementation in Chromium with touch
emulation. The seven existing specs below passed all 36 cases. A temporary
probe also inspected 320 x 760 and 390 x 760 CSS pixel layouts with English
labels and seeded data. These are browser checks, with no physical device,
software keyboard or screen reader coverage.

## Findings

**Workspace settings, Automations** (high priority).
Open a workspace with a rule named Daily issue triage. At 390px the three
actions fit in 44px. At 320px the primary command drops below Export and
Import YAML, consuming 96px including the gap. The three buttons measure 79px, 116px and 131px.
With two 8px gaps they need 342px, exceeding the 288px available by 54px.
Even removing both gaps leaves a 38px deficit. The first table starts at
y=434 at 320px. Keeping a single row and trimming the two separator gaps
would recover 76px at that width. The clear primary color helps, but giving
secondary commands the first row reverses the intended reading order.
See `components/automations/automations-list-page.tsx` lines 76-99 under
`apps/web`.

**Automation rows** (high priority).
The 423px table sits inside a 286px or 356px scroll area. Delete starts at
x=388 and requires horizontal scrolling at both widths. At 320px even
Trigger manually is outside the visible area. The document itself has no
horizontal overflow. Give each rule a visible action menu alongside its
name and state. Preserve delete confirmation and separate the toggle from
row navigation. See `components/automations/automations-table.tsx`.

**New Automation** (high priority).
Leave the name empty. At 320px the fixed Reset and Save changes group
squeezes validation into a column with roughly one word per line. The
floating bar covers schedule and condition content in the initial viewport.
At 390px it still obscures Watch for. Put the message above the actions
when space is tight and reserve scroll clearance for the measured height.
Check that the last field can scroll clear at enlarged text sizes.
See `components/settings/settings-floating-save.tsx`.

**Office Tasks** (medium priority).
At 390px the six toolbar icons fit on one row. At 320px Group by wraps
alone, using another 48px including the gap. List, board and nesting use
tooltip-only icons. A temporary Chromium style override hid the divider and removed column
gaps. All six 44px targets then fit in 264px of the available 272px at
320px. They also fit at 360px and 390px. Keep all six directly available. Supply accessible names for
the icon controls. See `app/office/tasks/tasks-toolbar.tsx` lines 59-100
and 145-181. Office navigation, workspace switching and expanded subtasks
worked.

**Appearance and workspace navigation**.
The theme selector and switches fit at both widths. Switches already use
small visible tracks in 44px buttons. Keep that pattern. The selected
workspace tab stayed visible after navigation. In the 320px editor the
last breadcrumb had only 1px available. Collapse an earlier crumb sooner
to preserve the current location.

**Kanban** (medium priority).
Select tasks occupies its own 44px line above the workflow navigator at
both widths, even for one card. Consider placing the entry in the existing
listing menu, with Cancel visible during selection. Keep the workflow
arrows and Add task accessible. Search, card actions, workflow changes,
empty boards and preference restoration passed. See
`components/kanban-board.tsx` around line 632.

**Tasks sheet header** (medium priority).
At 320px, Chat measured 28px tall and New measured 44px. Their centers
align but the outlines differ by 8px at each edge. QuickChatSheetButton
forces a small button with h-7 while its sibling uses the default size.
Apply one shared action size to both.

**Task details and picker** (medium priority).
A long task title truncates cleanly and the picker shows the selected
task. Views and Send stay visible. At 320px the composer shows 230px of
a 512px tool strip. Scrolling the strip reveals Attach files. Consider
pinning Attach files next to Send and moving less frequent tools into
overflow. The file navigation and retry test passed. Preserve the existing
specialized message controls.

## Touch checks and coverage gaps

The automation switch has a 24 x 14px visible box. A vertical hit test
through its center found 28 active CSS pixels including the extended area.
Increase the target without enlarging the track. The automation save bar
measured 162px tall at 320px and 74px at 390px. Check covered controls with
hit tests while scrolling. Add assertions for row action visibility, toolbar
wrapping and the first visible rule. Document width alone missed these issues.

The first temporary probe selected a hidden Appearance label. A second
attempt assumed the Office fixture opened Kanban at the root and timed out.
The successful rerun used visible labels and an explicit board route with
the standard fixture. Office was inspected separately in the Office fixture.

## Reproduce the existing suite

```bash
cd apps/web
pnpm e2e:run --host --shards 1 --project mobile-chrome tests/kanban/mobile-kanban.spec.ts tests/kanban/mobile-kanban-topbar.spec.ts tests/office/mobile-office-navigation.spec.ts tests/office/mobile-tasks.spec.ts tests/settings/mobile-automations-settings.spec.ts tests/settings/mobile-workspace-settings-tabs.spec.ts tests/task/mobile-task-navigation-responsiveness.spec.ts
```

The measurements above describe the baseline. The work orders record the follow-up checks.

## Composer investigation

On the standard task composer, a 512px strip occupied 230px, 270px and
300px at phone widths of 320px, 360px and 390px. The right fade can
obscure a model label. After scrolling, earlier actions disappear. The
hidden scrollbar gives no indication of how many tools remain.

A disposable Chromium geometry check used copies of the live buttons,
a placeholder More control and a flexible model column. The model had
134px, 174px and 204px respectively. Mock Fast fit at each width, and a
long test label truncated without overflowing. These measurements cover
the standard idle row only. They do not prove sheet interaction or plugin fit.

Seven existing mobile checks passed across mobile-model-selector,
mobile-session-configuration-feedback and mobile-session-mode-mismatch.
They cover actual switching, draft retention and feedback. A tap can
auto-scroll a target, so test initial containment before tapping.

### Upstream comparisons

Terra reviewed source for both products. Neither external app was run.

- [T3 Code mobile composer](https://github.com/pingdotgg/t3code/blob/fad28598f2ed3a3c0dad091119294a22e7928e31/apps/mobile-nitro/src/features/thread/Composer.tsx#L1327-L1354)
  keeps attachment and model entry points accessible. Its [compact chip](https://github.com/pingdotgg/t3code/blob/fad28598f2ed3a3c0dad091119294a22e7928e31/apps/mobile-nitro/src/features/thread/Composer.tsx#L464-L493)
  hides the name until expanded. Keep the name in Kandev because the
  provider icon alone cannot distinguish multiple models from one agent.
- [Paseo density rules](https://github.com/getpaseo/paseo/blob/9b3fbfe577679e34e991d52f9f05fba40e21ebb4/packages/app/src/composer/agent-controls/layout.ts#L11-L46)
  consolidate mode, thinking and feature controls under model settings as
  space shrinks. Reuse that grouping for model-related settings. Keep
  unrelated context and prompt tools under More.

## Follow-up verification

At 320px the Automations list starts at y=358, recovering 76px. The
first row exposes its own switch and action menu. Opening the transfer menu
and cancelling import restores focus to the trigger. A simulated export
failure allowed a second attempt to download a ZIP. A blank automation
keeps one full-width warning above the buttons in a separate footer.

All six Office controls share y=172 at 320px and measure 44px square.
The row starts at x=24 and ends at x=288. Grouping and persisted filters
work, and switching to board removes the list-only controls. The Tasks
sheet gives Chat and New aligned outlines. Moving selection into the
Kanban header frees the previous standalone row.

At 320, 360 and 390px, the composer has 278, 318 and 348px available.
The model uses 134, 174 and 204px respectively. The other three targets
are each 44px. A long model name and a 20px root font revealed that the
previous 110px editor shell could clip the typing area after wrapping.
The shell now grows with the controls and leaves 60px for typing in that
case. Additional coverage includes permission mismatch, model feedback
with a draft, plugin submission, context reset and MCP configuration.

The pull request contains phone captures. Desktop and tablet comparisons
are recorded in the work orders. The browser checks use emulated input.
