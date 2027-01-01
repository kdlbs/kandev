---
id: "01-phone-task-launcher"
title: "Move the phone task launcher into the header"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-COORDINATOR-COPILOT-EVERYWHERE-001
  - REQ-COORDINATOR-COPILOT-EVERYWHERE-002
acceptance_criteria:
  - AC-COORDINATOR-COPILOT-EVERYWHERE-001.1
  - AC-COORDINATOR-COPILOT-EVERYWHERE-001.7
  - AC-COORDINATOR-COPILOT-EVERYWHERE-002.1
system_design:
  - ../../specs/coordinator/system-design/copilot-everywhere.md
---

# Task 01 — Move the phone task launcher into the header

## Summary

Place the workspace copilot launcher beside app navigation in the phone task
header. Keep task chat Send accessible and retain Copilot's task chip and
full-screen sheet on the same route.

## In scope

- Expose a callback ref through the existing workspace copilot context for
  the phone task header to register and clear its launcher slot.
- Render the host's single launcher in that slot on eligible phone task
  pages. Use the existing floating launcher in views without a slot.
- Use the same button ref and handlers in both placements. Keep the existing
  focus return after Close and preserve the wider walkthrough offset.
- Cover a task chat touch send and phone Copilot open and close in Playwright.

## Out of scope

- Task chat layout, walkthrough controls, and navigation changes.
- Flag defaults, coordinator authorization, and backend changes.

## Acceptance

1. Below `md`, an eligible phone task workbench shows exactly one **Ask your
   coordinator** button in the header. The button occupies at least 44 by 44
   CSS pixels and leaves Send reachable. The task picker and header actions
   fit in the viewport.
2. A normal tap on Send delivers a task chat message. A tap on Copilot opens
   the full-screen sheet with its composer. Close returns focus to Copilot.
3. The floating launcher works on the board and on task routes without a
   phone header. At and above `md`, the floating placement still clears the
   walkthrough launcher when present.

## ASCII UI preview

### UI-01 Phone task chat

Open a task with the copilot panel closed. Copilot lives in the fixed header.
Send lives in the composer above the fixed bottom navigation.

```text
+--------------------------------+
| < Task title  [Copilot] [Menu] |
| Task chat                      |
| Compose                 [Send] |
| Chat   Plan   Changes    Files |
+--------------------------------+
```

See the [full preview](plan.md#ascii-ui-preview), including the reported overlap
and `UI-02` for wider screens. The preview covers
`AC-COORDINATOR-COPILOT-EVERYWHERE-001.1`,
`AC-COORDINATOR-COPILOT-EVERYWHERE-001.7`, and
`AC-COORDINATOR-COPILOT-EVERYWHERE-002.1`.

## Verification

Write **taps task Send and opens Copilot from the phone header** first. Seed
one coordinator and an idle mock-agent task, then open it from the task card
on the phone board. At 390 by 667 CSS pixels, type `/e2e:simple-message` and
check which element owns the center of the enabled Send button. On the
baseline, the launcher receives the hit. Record the expected failure.

After the correction, tap Send without force. Compare the number of mock
replies before and after the tap. Check the launcher's bounds within the
header, the task picker's hit area, and the document width. Tap Copilot and
check that the sheet spans the viewport and contains its composer. The seeded
kanban task has no identifier, so AC-COORDINATOR-COPILOT-EVERYWHERE-002.1
requires no page chip; assert the chip row is absent. Tap Close and check focus
on the launcher.

Extend `copilot-everywhere.spec.ts` with **stacks above the walkthrough and
moves between the header and the corner**. Seed its task with
`/e2e:walkthrough-basic`, as in `e2e/tests/review/walkthrough.spec.ts`. Check
that the two launchers have separate bounds with Copilot above Walkthrough.
Check one Copilot launcher at 767px and 768px in the fine-pointer context.
Check the header placement below `md` and the computed fixed position at
`md`. Exercise the simple task view below `md` for the floating fallback.
Review the rendered phone header and composer against the plan preview.

Also cover the header edge cases in `mobile-workspace-copilot-task-send.spec.ts`
with **keeps the identity controls tappable in a crowded 320px header** and
**keeps the launcher reachable while the previous task header is inert**. The
first test seeds a GitLab repository link, a linked MR, and an enabled
port-forward preference at 320px and checks every visible control's hit area.
The second holds a same-workspace task read open and checks the floating
launcher above the inert outgoing header before the new header takes over.

Run the mobile command for both Red and Green. Run the Chromium command
against the same successful Green build.

```bash
pnpm --dir apps install --frozen-lockfile
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --project mobile-chrome tests/coordinator/mobile-workspace-copilot-task-send.spec.ts
scripts/run-quiet e2e --summary -- pnpm --dir apps/web e2e:run --host --shards 1 --no-build --project chromium tests/coordinator/copilot-everywhere.spec.ts
pnpm --dir apps/web exec vitest run app/coordinator/copilot components/task/mobile/session-mobile-top-bar.test.tsx components/task/mobile/use-mobile-top-bar-overflow.test.tsx src/task-detail-route.test.tsx
pnpm --dir apps/web run typecheck
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
git diff --check
```

## Files likely touched

- `apps/web/app/coordinator/copilot/workspace-copilot-host.tsx`
- `apps/web/app/coordinator/copilot/workspace-copilot-launcher.tsx`
- `apps/web/hooks/domains/coordinator/workspace-copilot-context.tsx`
- `apps/web/components/task/mobile/session-mobile-top-bar.tsx`
- `apps/web/components/task/mobile/use-mobile-top-bar-overflow.ts`
- `apps/web/components/task/task-shell-interactive-context.tsx`
- `apps/web/src/task-detail-route.tsx`
- `apps/web/app/coordinator/copilot/workspace-copilot-host.test.tsx`
- `apps/web/components/task/mobile/session-mobile-top-bar.test.tsx`
- `apps/web/components/task/mobile/use-mobile-top-bar-overflow.test.tsx`
- `apps/web/e2e/tests/coordinator/mobile-workspace-copilot-task-send.spec.ts`
- `apps/web/e2e/tests/coordinator/copilot-everywhere.spec.ts`

## Dependencies

None.

## Risks

- Registration and cleanup must follow the actual header mount. An old slot
  can detach when the user resizes or navigates to another view.
- A slot without a launcher must collapse. Extra header width can displace
  the task picker or competing phone actions.

## Parallelism

`sequential`

## Inputs

- [Coordinator requirements](../../specs/coordinator/requirements/copilot-everywhere.md#requirements)
- [Coordinator phone design](../../specs/coordinator/system-design/copilot-everywhere.md#phone)
- [Phone task chrome](../../specs/ui/system-design/mobile-task-chrome.md#mobile-design-contract)
- [Baseline evidence](plan.md#reproduction-and-root-cause)
- `AppNavTrigger` for header geometry and the phone task card for chat setup.

## Results

The Red evidence is the recorded Playwright probe in the plan: the Send
hit-test returned the launcher and the physical tap opened Copilot. The final
regression passed on the rebuilt Green build.

Implemented. `SessionMobileTopBar` registers a header slot through the
workspace copilot context. `WorkspaceCopilotHost` portals its single launcher
into that slot below `md` on a `taskDetail` route and keeps the floating
launcher everywhere else. The header button uses the existing label, test ID,
open handler, and focus ref at 44 by 44 CSS pixels. The slot collapses while
empty, and the host clears it when the header unmounts or becomes inert.

The header also measures whether its identity controls fit against their
required width, not their allocated width. When they are squeezed, the MR
control moves into the app navigation and the port-forward shortcut leaves the
header; port forwarding keeps its existing Panels entry. The same mounted
header restores the controls when the viewport widens. The MR link dialog is
owned above the compact branch so its draft survives the transition, and
selecting Review closes the navigation sheet. This preserves the back button,
repository link, and task picker hit areas on a 320px phone without changing
the wider layout.

A task-to-task navigation that waits on a read keeps the outgoing shell inert
under the loading overlay. The header slot unregisters while that shell is
inert, so the host uses the floating launcher above the overlay instead of a
hidden portal. The slot returns when the new task header becomes interactive.

The new `mobile-workspace-copilot-task-send.spec.ts` passed all three cases on
`mobile-chrome`. The Send case reached the task chat button, added one mock
reply, kept a 44px header touch target, kept the task picker's hit area, and
closed the full-screen sheet back to the launcher. The identifier-less kanban
task correctly showed no page chip (AC-COORDINATOR-COPILOT-EVERYWHERE-002.1).
The 320px case compacted the optional actions, kept every visible control's
center reachable, expanded the same header again at 390px, narrowed it back,
opened the MR menu from app navigation, closed the sheet on Review, preserved
the link dialog draft across a compact transition, and kept port forwarding in
Panels. The inert-header case read the destination task behind a held request,
used the floating launcher above the loading overlay, focused it, and returned
the launcher to the destination header after release.

The extended `copilot-everywhere.spec.ts` passed all five `chromium` cases:
Copilot sat directly above Walkthrough with the same right edge on a wide task
page, moved into the header at 767px, floated with a fixed position at 768px,
and used the floating fallback on a simple phone task view.

Also passed: the focused Vitest suites for the workspace copilot, the phone
task bar, the header overflow hook, and the task detail route (228 tests),
`pnpm --dir apps/web run lint`, `pnpm --dir apps/web run typecheck`,
`python3 scripts/list-docs.py validate`,
`python3 scripts/lint-spec-files.py --all`, and `git diff --check`.
