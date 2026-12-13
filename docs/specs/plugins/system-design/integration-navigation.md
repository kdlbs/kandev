---
status: current
system: plugins
requirements:
  - REQ-PLUGINS-INTEGRATION-NAVIGATION-001
---

# Workspace integration navigation for plugins

## Purpose and boundaries

The plugin registry owns contributed navigation, integration identity, and
published workspace state. The navigation hook combines those inputs with the
user preference. The sidebar layout applies the user's saved presentation to
eligible destinations.

## Requirement mapping

| Requirement | Design sections |
| --- | --- |
| `REQ-PLUGINS-INTEGRATION-NAVIGATION-001` | [Registration](#registration), [Availability](#availability), [Layout and mobile navigation](#layout-and-mobile-navigation) |

## Registration

Add `integrationId?: string` to the public `PluginRegistry.registerNavItem`
argument and the host `NavItem` type. The value identifies a
`registerIntegrationSettings` registration. Apply it only when the nav item's
section is `"integrations"`.

The registry already retains the nav item and its owner in
`getNavRegistrations()`. Resolve the integration ID when reading these
registrations so the plugin can register its nav item before its settings.
Use `getIntegrationSetting(integrationId)` to check the owning plugin.
Treat other sections, absent IDs, unknown IDs, and foreign IDs as unlinked.

The plugin registers its integration before it calls
`host.setIntegrationEnabled(integrationId, workspaceId, enabled)`. The registry
checks the publisher's ownership, keeps the value in memory, and notifies
subscribers when the value changes. Plugin unload revokes the integration and
clears its published values. The plugin republishes saved values after load.

## Availability

`useNavAvailability()` exposes its existing first-party availability map, the
`hideDisabled` preference, and the validated active workspace ID
(`scopedWorkspaceId`). Use the validated ID for plugin lookups. A missing or
stale active ID makes plugin state unknown. The built-in availability probes
continue to use their existing workspace resolution.

`useAppDestinations` subscribes to workspace changes, the preference, and the
versioned plugin registry. Before it calls `resolveDestinations`, omit a linked
integration item when all of the following conditions hold.

1. The preference is on.
2. The active workspace ID is valid.
3. The integration ID belongs to the nav item's plugin.
4. `getIntegrationEnabled(integrationId, scopedWorkspaceId)` returns `false`.

This uses one state source for all linked items, including several items that
reference one integration. The remaining registrations use the shared
destination resolver. Static navigation uses its existing path without
mounting integration probes.

## Layout and mobile navigation

The desktop Integrations section and the phone Integrations disclosure consume
the same eligible destinations. The phone keeps its existing navigation drawer
and scroll region. Tapping an eligible row opens its route and closes the
drawer. The Integration settings link stays reachable from the section.

`useSidebarShortcutCatalog` reads the gated sidebar destinations before
`projectSidebarLayout` applies saved positions. The destination ID continues to
use `pluginDestinationId(pluginId, itemId)`, so eligibility changes keep saved
IDs and ordering. The live layout omits the unavailable original destination.
Saved pins resolve to the existing inert unavailable state until the
destination returns. The layout editor retains those references.

## Related contracts

- [Shared navigation manifest and plugin identity](../../../decisions/2026-08-04-navigation-manifest-boundaries.md)
- [Plugin integration registration and ownership](../../../decisions/2026-08-05-plugin-native-integration-settings.md)
- [Sidebar layout projection](../../ui/system-design/sidebar-customization.md)
- [Mobile navigation](../../ui/system-design/unified-mobile-navigation.md)
