# Control sizing

Use this guide when you add, change, or audit buttons, single-line inputs,
select triggers, combobox triggers, or their shared wrappers.

## Size contract

| Context | Control height | Usage |
| --- | --- | --- |
| Desktop, fine pointer | 28px | Ordinary actions and single-line fields |
| Compact desktop, fine pointer | 24px | Deliberate inline actions in dense chrome |
| Phone or coarse pointer | At least 44px | Action hit areas and single-line fields |

The pixel values assume the standard 16px root font. Preserve root-font scaling.
The desktop Start Task dialog is the reference for ordinary action density.
The default `@kandev/ui` Button, Input, and SelectTrigger already use `h-7`.
An action's importance changes its variant, not its height.

Use the same size for neighboring actions, inputs, and selectors within one row.
Use matching square dimensions for standalone icon controls.
Retain existing specialized controls, such as editor chrome and mobile pills,
only with a named purpose and an adjacent precedent.

Selection cards, navigation rows, multiline fields, and menu options have content
geometry. Do not force their entire surface to the ordinary button height.
Their embedded ordinary buttons still follow the control contract.

## Phone toolbar and list actions

Below 768px, use a 36px (2.25rem) visible face for routine toolbar,
list-header and inline status-row actions, such as a composer recovery bar.
Size them to their labels; do not stretch an inline action across the row.
The `phone-action` class in `app/globals.css` implements this. Center it inside a single semantic button with a minimum
44px target in both axes. At the default scale a single action row occupies
44px. The 4px above and below the face already contributes to separation.
Keep the full target inside its container and clear of neighboring targets.
Do not grow hit areas over adjacent actions with absolute overlays.

Choose one visible height for every button in an action row, including
icon-only and secondary actions. Align top and bottom edges, use matching
padding and let widths follow labels. Use color or emphasis for priority.

Check available width inside the container after page insets. Use intrinsic
widths, a single icon-to-label gap and consistent horizontal padding. Remove
redundant decorative icons if the label already communicates the action.
When a button would wrap alone, keep the primary command visible and group
secondary commands in a visible, accessibly named menu. Keep the grouping
stable across phone widths. Preserve text size and touch targets.

For icon rows, count the transparent insets as the gap between faces.
Remove decorative separators and redundant gaps before grouping actions.
Six 44px targets need 264px. Keep every icon directly available when it fits.

At 320px, 360px and 390px, check that related actions share one line at
default English text size. Compare their vertical centers and check that
the whole group fits its parent. A page overflow check misses wrapped rows.
Let longer translations and larger type reflow without clipping. Measure
painted bounds and edge taps, including near adjacent actions.

Keep existing field groups, menu and navigation rows, floating creation
buttons, dialog footers and specialized mobile chrome at their own sizes.
Coarse tablets retain the existing touch treatment.

## Shared implementation

Use existing shared primitives and sizing helpers before adding local classes.
Inspect the current implementation before referencing a new helper from a plan.
Keep the fine-pointer desktop size as the base value.
Apply larger hit areas through a phone or coarse-pointer condition.
Use the canonical 768px phone boundary for new shared sizing rules.
Preserve existing overlay boundaries unless the task changes their composition.

Feature callers must not use a desktop repair class such as
`min-h-11 md:min-h-9`: it produces a 36px desktop control and bypasses the
28px standard. Leave Button, Input, and SelectTrigger defaults in place when
only layout or width needs changing, or use the shared sizing helper. If a
caller needs a custom touch target, scope it to the phone or coarse-pointer
condition instead of overriding the desktop base.

Do not add a global CSS rule that assigns one height to every HTML button.
Do not change existing compact or large variant meanings to repair individual callers.
Use the standard variant at ordinary action call sites.
Keep single-line fields aligned with their attached reveal, clear, and picker buttons.

Check `height`, `min-height`, `max-height`, padding, line height, and parent stretching together.
An `h-7` button with `min-h-11` still occupies at least 44px.
A helper with `md:min-h-7` does not shrink a caller's explicit `h-11`.
SelectTrigger can also carry a `data-[size=default]:h-*` rule.
Verify the CSS cascade in the browser after changing these combinations.

## Sweep procedure

1. Search shared primitives, application components, route files, and CSS for height overrides.
2. Inspect ordinary Buttons, raw buttons, Inputs, SelectTriggers, combobox wrappers, and inline height styles.
3. Follow named class constants, wrapper helpers, size props, and responsive branches to their callers.
4. Classify each candidate as standard, compact, touch-only, content-sized, or a documented exception.
5. Replace ordinary desktop overrides with the standard size.
6. Preserve touch minimums and existing interaction behavior.
7. Record each retained exception and its reason in the sweep inventory.
8. Repeat the search after migration to find missed wrappers and newly exposed controls.

This search produces candidates, not confirmed defects:

```bash
rg -n '(min-h-|max-h-|h-|size-)(8|9|10|11|12|\[)|size="(sm|lg)"|height\s*:' \
  apps/web/components apps/web/app apps/packages/ui/src \
  -g '*.tsx' -g '*.ts' -g '*.css' -g '!*.test.*'
```

Also inspect controls with padding-only sizing and responsive height resets.
Do not apply a blanket replacement to this search output.

## Rendered verification

Verify representative dialog, task, settings, and shared-picker surfaces.
For each changed family, include normal, disabled, busy, and long-label states.
Compare the actual controls, not only their containers or class strings.

At the standard root font, ordinary desktop controls must measure 28px within 1px.
Compact desktop controls must measure 24px within 1px.
A desktop assertion of only `height >= 28` permits oversized controls to pass.
Touch actions must retain their 44px minimum active dimension.
Standalone touch icons need both height and width checks.

Include desktop fine pointers, phone widths below 768px, and coarse-pointer tablets.
Verify keyboard activation, touch activation, and the absence of overlapping hit areas.
Preserve the existing coarse-pointer input anti-zoom rule.
Check translated labels without reducing their text size to fit a fixed height.

The durable contract is in
[Control sizing requirements](../../../../docs/specs/ui/requirements/control-sizing.md).

## Inline agent task references

Agent-authored task links inside prose use a 24px minimum height on phones
and coarse pointers. This user-approved exception preserves the surrounding
text line height; long titles grow with their content. Keep hit areas within
the visible chip to avoid overlapping adjacent text links. Verify wrapping
and direct tap navigation in the mobile task-reference browser test.
