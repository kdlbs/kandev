---
status: current
system: ui
requirements:
  - REQ-UI-PERSISTENT-STATUS-MOTION-001
  - REQ-UI-PERSISTENT-STATUS-MOTION-002
  - REQ-UI-PERSISTENT-STATUS-MOTION-003
  - REQ-UI-PERSISTENT-STATUS-MOTION-004
  - REQ-UI-PERSISTENT-STATUS-MOTION-005
  - REQ-UI-PERSISTENT-STATUS-MOTION-006
---

# Persistent Status Motion System Design

## Reduced-motion extension

`REQ-UI-PERSISTENT-STATUS-MOTION-006` governs reduced-motion behavior.
This section supersedes earlier preservation of each primitive's reduced-motion
policy only for the host-owned persistent indicators in that requirement.

Reuse `persistent-motion-visibility.tsx`, `CompositorSpin`, `CompositorPulse`,
and `GridSpinner`. The shared visibility helper already exists; do not rebuild
its document/intersection lifecycle. Keep no-preference timing, stagger, color,
geometry, and labels. Suppress infinite motion when `matchMedia` reports reduce,
including runtime preference changes. Set a deliberate static transform and
opacity so a grid cell cannot stop at zero scale or a status at zero opacity.
Scope equivalent CSS fallback rules to owned indicators. Do not scan and pause
all document animations. Cancel or pause owned effects consistently and clean
up preference listeners. A visible unfocused split pane remains eligible for
normal motion. Hidden document, offscreen target, and hidden panel gates remain.

The shared `@kandev/ui/spinner` also supplies persistent loading indicators on
host-rendered plugin actions. Its CSS rotation uses `motion-reduce:animate-none`
to keep the same visible SVG and accessible busy semantics under reduce. The
media query responds to preference changes without another observer or listener.
Normal rotation and the action's enabled state remain unchanged. The same rule
also applies to bounded uses of this shared component.

Component tests cover preference changes, fallback, active-state changes while
hidden, and cleanup. Desktop and phone browser tests assert visible static
status under reduce and the original visible motion under no-preference.
Performance captures count running and paused animations separately; the
number returned by `getAnimations()` is not an active-animation count.

## Purpose and boundaries

This design moves persistent task, session, and run motion from main-thread CSS
sampling to compositor-backed HTML animation targets. It changes rendering
ownership only. Task state, icon selection, copy, motion design, and interaction
behavior do not change.

The shared grid component is covered because a single instance can remain
mounted for the lifetime of a running turn and its nine CSS animations were the
dominant recurring source in the captured steady-state trace. Optimizing the
shared component also benefits bounded uses without changing their contract.
One-shot attention and transition effects remain outside this design.

## Requirement mapping

| Requirement                           | Design section                                                                                                                                                                                        |
| ------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `REQ-UI-PERSISTENT-STATUS-MOTION-001` | [Motion primitive](#motion-primitive), [Status surfaces](#status-surfaces), [Desktop and mobile composition](#desktop-and-mobile-composition)                                                         |
| `REQ-UI-PERSISTENT-STATUS-MOTION-002` | [Grid activity motion](#grid-activity-motion), [Animation lifecycle and fallback](#animation-lifecycle-and-fallback), [Verification and performance evidence](#verification-and-performance-evidence) |
| `REQ-UI-PERSISTENT-STATUS-MOTION-003` | [Opacity pulse motion](#opacity-pulse-motion), [Desktop and mobile composition](#desktop-and-mobile-composition), [Verification and performance evidence](#verification-and-performance-evidence)     |

Requirement 004 maps to [Visibility lifecycle](#visibility-lifecycle).
Requirement 006 maps to [Reduced-motion extension](#reduced-motion-extension).

## Motion primitive

`apps/packages/ui/src/compositor-spin.tsx` owns a small presentation primitive.
It renders an `inline-flex` HTML `span` with the existing transform rotation and
the `will-change: transform` hint. The child SVG stays static and inherits its
size and color from the wrapper.

The wrapper retains the `animate-spin` class for the existing selector and
compatibility contract. In browsers with `Element.animate`, the primitive reads
the duration from that class, disables the CSS animation, and starts an
infinite linear Web Animations API animation from `rotate(0deg)` to
`rotate(360deg)` on the HTML element. It applies the transform promotion hint
and cancels the animation when the primitive is cleaned up. If Web Animations
are unavailable, the retained CSS animation remains the fallback.

The wrapper owns animation classes, dimensions, margins, status test IDs, and
other non-SVG attributes. The SVG owns only its path and `aria-hidden` state.
This split gives Chromium a stable HTML transform target that it can promote to
a compositor layer.

The primitive accepts normal wrapper attributes and children. It does not
select task state, add labels, or own status precedence.

## Grid activity motion

`apps/web/components/grid-spinner.tsx` keeps its existing status wrapper and
nine `.spinner-grid-cube` HTML children. The component establishes one Web
Animations API transform effect per cube when `Element.animate` is available.
The effects use the current scale keyframes, 1.3-second duration, easing, and
per-cell stagger from `apps/web/app/globals.css`.

The CSS classes remain the visual and compatibility contract. The component
reads the computed CSS timing before it disables CSS sampling on each live
animation target. Change only `animation-name` so the visibility controller
retains its separate `animation-play-state` pause through preference changes.
The Web Animations effects then own the same staggered motion.
The grid wrapper retains its dimensions, `role="status"`, translated accessible
label, and public class names. The cube elements remain decorative.

The component does not replace the grid with a rotating icon, static state,
canvas, or request-animation-frame loop. It does not add permanent
`will-change` declarations unless the repeat trace demonstrates that Chromium
needs them; nine unnecessary promoted layers would trade CPU for memory.

## Opacity pulse motion

`apps/packages/ui/src/compositor-pulse.tsx` owns a narrow HTML opacity-motion
primitive patterned after `CompositorSpin`. It accepts ordinary span attributes
plus the minimum opacity needed by the surface. It reads the current CSS
duration and easing, disables CSS sampling only after setup, and starts an
infinite Web Animations API opacity effect on the HTML span.

Outside the [standard phone composer](phone-composer-actions.md),
the chat composer replaces its animated `::after` pseudo-element with an
`aria-hidden` absolute HTML pulse target inside the existing isolated wrapper.
The target retains the running and starting glow classes and their two- or
three-second cadence. Its `fadeSteps` option holds the halo at each extreme and
uses `steps()` easing between opacity 1 and 0.35, so Chromium draws about five
frames per second instead of one per display refresh. The CSS keyframes repeat
the same holds and steps for the fallback path. The halo stays within a few
pixels of the border to keep its blurred layer small. The editor, resize handle,
focus behavior, and input geometry remain unchanged.

Long-lived `animate-pulse` status dots on task, session, agent, and run surfaces
use `CompositorPulse` after a call-site audit. Short request feedback and
one-shot attention cues remain on their existing implementations. State owners
continue to decide when each target mounts; the primitive owns only motion.

## Animation lifecycle and fallback

Each Web Animations effect starts after mount and is cancelled during effect
cleanup or before replacement. A duration or active-state change first restores
the CSS declaration, reads the new computed timing, and then replaces the live
effect. Grid presentation-class changes leave the existing effects in place so
they do not reset the visible stagger. This prevents stale inline `animation:
none` from suppressing later motion.

If `Element.animate` is unavailable, CSS keeps the existing animation. If the
computed animation name is `none`, including under a surface's existing
reduced-motion media rule, the compositor path does not start a replacement
effect. A mounted target also subscribes to `prefers-reduced-motion` changes:
enabling reduced motion cancels the Web Animations effect and restores the CSS
declaration, while disabling it allows the target to establish the compositor
effect again. This preserves current reduced-motion behavior without creating a
new setting.

## Status surfaces

The first migration covers persistent indicators that can remain mounted in an
active Kandev task view:

- shared task and session icons in `apps/web/lib/ui/state-icons.tsx`;
- sidebar task rows in `apps/web/components/task/task-item.tsx`;
- task board cards in `apps/web/components/kanban-card-content.tsx`;
- focused-task topbar, session timeline, agent-turn, and queued-run indicators
  in `apps/web/components/task/simple/components/`;
- task-list and Office task, agent, and run status rows that use the same
  long-lived domain states.

Implementation starts with a call-site audit. A spinner is in scope only when
its lifetime follows task, session, agent, or run state. A spinner that follows
one bounded UI request stays unchanged.

`getTaskStateIcon` and `getSessionStateIcon` keep their current selection and
precedence logic. Their icon configuration separates static icon classes from
the Boolean rotation state. Rotating configurations use the shared wrapper.

## Desktop and mobile composition

The phone task header and session row replace the static generating dot with
the existing compositor rotation primitive (AC-UI-PERSISTENT-STATUS-MOTION-001.6).
The override belongs to these two phone components. `SESSION_STATE_ICONS` keeps
its `RUNNING` entry, so desktop surfaces do not change.

Desktop and mobile task switchers share task-row rendering. The wrapper keeps
the current inline size and does not add a new touch target, scroll owner, or
layout branch. Focusable tooltip wrappers and accessible labels stay outside
the rotating element.

Keep the shared grid spinner on phones. For REQ-UI-PERSISTENT-STATUS-MOTION-003,
the standard phone composer omits the glow target during startup and
active turns. Keep activity visible through the existing status controls.
Wider layouts keep the pointer-inert glow. Mobile coverage uses those surfaces
and confirms that the document has no horizontal overflow.

## Verification and performance evidence

Component tests assert that the animation class and transform hint are on an
HTML wrapper. They also assert that the nested SVG has no animation class.
Existing state-precedence tests continue to validate which icon appears.

Grid component tests stub `Element.animate` and assert nine infinite effects,
the existing keyframes and stagger, cleanup cancellation, preserved semantics,
and CSS fallback. Pulse tests assert computed timing, opacity bounds, cleanup,
CSS fallback, and suppression when the computed animation name is `none`.

Desktop Playwright coverage holds a task in its running state. It checks the
rotating wrapper and then checks the settled icon after the state changes.
Mobile Playwright coverage checks the same wrapper in the task switcher and
confirms the existing touch navigation.

Desktop and mobile Playwright coverage also holds a Quick Chat or task turn in
a running state. It checks that grid cells and pulse targets have running
infinite Web Animations effects, that motion ends with the owning state, that
the same user-visible status remains, and that mobile geometry does not
overflow.

After implementation, capture the same steady focused-task state in Chromium.
Attribute recurring `UpdateLayoutTree`, `Layerize`, and frame activity to
individual animation targets. In the production control, keep the live
Web Animations API target running while disabling unrelated grid and persistent
status animations, wait for the page to settle, and inspect the following
8.34-second window. That window records zero recurring layout-tree or layerize
events and no target invalidations. With the unrelated grid animation enabled,
the page records 150 of each event and 1,350 grid-cube invalidations. A CSS
animation control for the same target records 41 of each event, while the Web
Animations API path records only one-time setup activity. The remaining
enabled-page frame work is therefore attributed to the unrelated grid
animation, not the migrated status target.

The next acceptance capture repeats the same production-build protocol. After
one second of settling, it records an 8.34-second window with one grid spinner
and the running composer glow visible. Node attribution must show no recurring
`UpdateLayoutTree` or `Layerize` work from their Web Animations targets. A CSS
fallback control must remain visibly animated and provides the comparison when
the Web Animations path is disabled.

## Failure and compatibility

If a browser does not provide Web Animations, the retained CSS animation still
rotates the wrapper normally. No state or content is lost. The duration is
read from the existing CSS class on the Web Animations path, so speed and
visual timing remain compatible.

The same fallback rule applies to grid and opacity motion. If an effect cannot
be established, the component leaves the CSS animation intact rather than
showing a static indicator. Partial grid setup cancels effects already created
and restores CSS for all nine cells so one grid never mixes timing engines.

The wrapper preserves existing test IDs and semantic attributes. Tests and
assistive technology do not need to depend on the nested SVG element.

## Visibility lifecycle

Keep animation ownership in `CompositorSpin`, `CompositorPulse`, and
`GridSpinner`. Reuse the shared lifecycle helper in
`apps/packages/ui/src/` for their owned animation handles. It must not scan or
pause arbitrary document animations in production. Diagnostic controls may do
so only inside the isolated performance fixture.

Combine document visibility with target intersection and, where geometry alone
does not reflect a hidden panel, the existing owner visibility signal. The
desktop panel layer already uses `usePanelActive` in
`apps/web/components/task/dockview-panel-content.tsx`. Do not equate an unfocused
but visible split pane with a hidden pane. Inspect owner semantics before wiring.

Use visibility and intersection events, not polling or a frame loop. Observe
the stable outer wrapper, not an animated zero-scale grid cell. A grid shares
one observation across its nine effects. Reuse a document subscription across
targets if the audit shows many instances; do not notify unrelated app state.
This helper belongs to the UI package and must not import the web store.

When ineligible, pause owned Web Animations handles; resume existing handles
when eligible. Apply equivalent scoped `animation-play-state` handling to CSS
fallbacks. Restore prior inline declarations on cleanup. A new effect created
while hidden starts paused, including after a class or reduced-motion change.
Cancel old handles before replacement. Disconnect observers and listeners on
unmount. If observation is unavailable, assume intersection and retain document
visibility gating. Preserve each primitive's reduced-motion policy from requirement 006.

The legacy Threads status SVG uses this same helper directly for requirements
004 and 006. It retains its current transform target while the separate 001
HTML-target migration remains unresolved. The board passes geometric column
visibility, independently of detail activation or preload eligibility. A known
hidden owner pauses before paint and allocates no intersection observer. A
visible owner also checks the icon's intersection. Unknown board geometry
retains the intersection/document fallback. Retired observer callbacks cannot
change current eligibility. This path adds no wrapper or animation engine.

Domain updates and subscriptions continue while presentation motion pauses.
Do not unmount editors, transcripts, terminals, or panels to pause an indicator.
Do not introduce settings, persistence, backend changes, or plugin controls.

## Proposed rendering CPU follow-up

The context-ring and attribution work in this section remains draft. Earlier
sections describe the accepted status-motion implementation.
The [follow-up plan](../../../plans/frontend-rendering-cpu/plan.md) owns delivery
and the outstanding attribution investigation.

### Mapping

| Requirement                         | Proposed boundary             |
| ----------------------------------- | ----------------------------- |
| REQ-UI-PERSISTENT-STATUS-MOTION-005 | Context-ring transition below |

### Context-ring transition

`ContextWindowRing` in `token-usage-display.tsx` uses `transition-all`. Restrict
that circle to `stroke-dashoffset`, retaining 300 ms and the current easing.
Apply threshold color changes immediately. Do not change global scrollbar CSS
or the separate expanded usage bar. This bounds the confirmed transition cost;
it does not make SVG stroke animation compositor-backed.

### Attribution and acceptance

Extend `e2e/tests/chat/animation-performance-trace.spec.ts`. Its current capture
disables script execution and unrelated CSS motion. That proves a narrow
compositor control, not normal whole-page behavior. Retain that control, and add
a normal-script baseline plus CSS-and-Web-Animations pause and restoration arms.
Include target IDs, selectors, keyframes, play states, visibility, and trace
invalidation events. Match backend node IDs where available; do not rely only
on a class-name substring in serialized trace arguments.

Compare equal settled windows on the same build, browser, display cadence,
viewport, data, and plugin state. Use three runs per arm. Report medians and
ranges, main-thread CPU when available, layer/style counts and durations, and
target invalidations. Never add nested event durations as independent CPU time.
Exclude profiler startup. Record controlled extension-free runs separately from
the user's Vivaldi recording and do not claim cross-machine percentage savings.

Before a root-cause repair, identify an owned target whose pause removes the
recurring work and whose restoration brings it back. If that does not happen,
continue attribution to style invalidators rather than assuming animation is
the cause. A plugin cause belongs to its dedicated repository. Broad transcript
virtualization requires a separate design after a DOM-size control proves value.

Desktop and phone retain their current task layouts. The mobile exemplar is
`task-layout.tsx` and `mobile-persistent-animation-motion.spec.ts`. Extend the
existing desktop/mobile motion tests for hidden-to-visible and settled-while-
hidden states. Preserve the existing scroll owner, safe areas, touch controls,
and no-horizontal-overflow assertions. No new user-facing copy is needed.
