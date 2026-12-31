---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-UI-KIT-001
---

# Plugin UI kit system design

## Requirement mapping

REQ-PLUGINS-UI-KIT-001 maps to the inventory and compatibility policy (.1),
menu interaction (.2), sample states (.3) and independently built routes (.4).
The plugins system owns the public SDK surface. Core UI keeps its implementation.

## Inventory and compatibility

At 8639e0482e the 136 keys of `PluginUIShape` in
`apps/packages/plugin-sdk/src/index.ts` exactly match `PLUGIN_UI` in
`apps/web/lib/plugins/host-api.ts`. The following groups partition the keys.
A star includes the base and every exported suffix in that family only.

| Support | Names | Contract |
| --- | --- | --- |
| Typed, stable in documented contexts | Action, ActionGroup, PromptMentionText, SettingsRow, WorkspaceAgentChat, WorkspaceTaskStatus, WorkspaceTaskUsage | Preserve public props. Action and ActionGroup require a mounted action surface. |
| Existing opaque primitives | Accordion*, Alert*, Badge, Button, Card*, Chart*, Checkbox, Collapsible*, Empty*, Input, Kbd*, Label, Pagination*, Progress, ScrollArea, Select*, Separator, Skeleton, Spinner, Switch, Table*, Tabs*, Textarea | Preserve names and documented usage via host.jsx. No inference of private prop types. |
| Opaque composition needing interaction adapters | Dialog*, Drawer*, DropdownMenu*, Popover*, Sheet*, Tooltip*, Combobox | Only DropdownMenu composition gains a typed adapter here. Direct composition retains author responsibility for behavior. |
| Existing opaque app components | ChangeRequest*, Integration*, PageTopbar, RichTextEditor, RichTextReadOnly, SettingsSection, SettingsCard, TaskCreateDialog, TaskRowIndicator, WorkspaceScopedSection | Preserve existing use. Require a demonstrated need before adding generic typed wrappers. |
| Internal | Unlisted primitives such as Command, ContextMenu and Sidebar, Radix contexts, host hooks, registry internals, stores | No plugin imports or new exposure. |

The SDK also ships public prop types for the shared `host.ui` components. The
`PluginUIShape` entries for Accordion*, Alert*, Badge, Button, Card*, Checkbox,
Collapsible*, Combobox, Dialog*, Drawer*, DropdownMenu*, Empty*, Input, Kbd*,
Label, Pagination*, Popover*, Progress, ScrollArea, Select*, Separator,
SettingsCard, SettingsSection, Sheet*, Skeleton, Spinner, Switch, Table*, Tabs*,
Textarea and Tooltip* use `Component<Plugin...Props>`. The action and workspace
surfaces keep their dedicated public prop types, and `PluginToastOptions` types
`host.toast` options while `Record<string, unknown>` keeps extra keys accepted.
The rest stay `unknown`: Chart*, ChangeRequest*, Integration*, PageTopbar,
RichText*, TaskCreateDialog, TaskRowIndicator and WorkspaceScopedSection. Each
props type is a small stable subset of the real component. Compile-time
contract tests in `apps/web/lib/plugins/host-ui-props.test.tsx` compare the SDK
aliases with the host components through `ComponentProps`; update both
together. `host.jsx` itself does not check props.

Keep `createPluginUIApi` owner bindings for IntegrationEnabledControl and
WorkspaceAgentChat and the current workspace status and usage implementations.
The host's extra string index grants no SDK keys. Use the existing
[additive action policy](../../../decisions/2026-09-25-additive-plugin-action-chrome.md)
and [SDK release policy](../../../decisions/2026-10-09-published-plugin-sdk.md).
Add the optional component via an intersection on `PluginUIApi` outside
the mapped conditional so undefined cannot erase prop inference. Export
`PluginActionMenuProps` and reuse that type in the host. Keep SDK runtime-free.
ActionMenu is planned for a future SDK release. Its host release and minimum
version are pending.
Check the Stable SDK record and set the manifest floor before distribution.
Deprecate in SDK docs with a
replacement and migration before incompatible removal (minor bump before
1.0, major afterward). No parallel kit version or release here.

## Menu interaction

Proposed `host.ui.ActionMenu` takes a localized nonblank label and readonly
items with unique nonempty string id, localized label, optional disabled flag
and synchronous onSelect callback. Keep ids stable across translation.
Disable the trigger for empty or ambiguous lists. Never call disabled items.
Feature-detect the component. A missing adapter leaves a localized unavailable
message and the rest of the page usable. Existing Button and raw slots stay intact.

Use host Button as the DropdownMenuTrigger child and render one
DropdownMenuItem per choice with onSelect only. Keep the label visible beside
a decorative host chevron. Preserve native keyboard traversal, disabled
skipping, Escape and focus return to a persistent trigger. Outside dismissal
must respect the user's next focus target. Run one local callback per selection.
No asynchronous command service, grants or persistence. Existing plugin error
boundaries cover render failures. Authors handle callback failures.

Reuse the shared `mobile-menu-root` treatment in `apps/web/app/globals.css`
for short choices below 640px with one inset, safe-area-aware scrolling menu.
At 640px and above anchor it to the trigger. Keep the same menu mounted across
rotation. Use `useResponsiveBreakpoint` for phone (below 768px) or coarse
pointer sizing, with 44px minimum targets and 36px phone toolbar faces.
Ordinary fine desktop buttons use 28px. Wrap long labels, constrain portaled
content to available viewport height and leave global selectors untouched.

## Independently built routes and sample states

Use `registerRoute` plus a main `registerNavItem` per sample with distinct
paths and IDs. Keep default PluginPageFrame and PageShell for fixed navigation
and one body scroller. Follow MobilePluginNavSection in the phone menu.
The gallery is a documented, installable test fixture. The second plugin
lives in its own local repository. Separate hosting and verification remain pending. Each uses only the public SDK types and injected
host.React, host.jsx, host.ui and host.i18n. Bundle neither React nor Radix.
Use the same action semantics on different sample data. No first-party bypass.

Start with a populated list. Menu choices show results, loading, empty or
error, plus a disabled choice. These deterministic local previews need no
timers. Retry from error via the same menu to restore results. One translated
status region announces progress (Spinner hidden from assistive technology)
and outcomes. Use Empty and Alert for empty and failure, avoid duplicate
announcements. Render long lists for scroll tests. Preserve local state on
locale and viewport changes. Unmount discards it. Remove contributions through
existing plugin cleanup. No host task writes or automatic activation.

Use [plugin localization](../../../decisions/2026-08-12-plugin-localization-contract.md)
with registerTranslations, English fallback, all supported human catalogs,
live metadata getters and host.i18n.useTranslation(). Scope custom styles to
the sample root, inherit fonts, use rem spacing and semantic CSS variables
`--background`, `--foreground`, `--muted-foreground` with currentColor icons.
Host controls own theme, geometry, portal and keyboard behavior. Authors own
translations, accessible content, contrast, status semantics, custom hit areas,
scrolling and recovery. No generated utility class, DOM selector or private
token guarantee. Trusted custom JavaScript remains outside those guarantees.
