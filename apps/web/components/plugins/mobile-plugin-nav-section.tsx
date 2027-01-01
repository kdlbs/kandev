"use client";

import { useState, type MouseEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { AppSidebarWorkspaceActions } from "@/components/app-sidebar/app-sidebar-workspace-actions";
import { MainTopBarPluginActions } from "@/components/kanban/main-top-bar-plugin-actions";
import { DestinationRows } from "@/components/navigation/destination-rows";
import { resolveDestinations } from "@/lib/navigation/resolve-destinations";
import { NO_WORKSPACE_CONTEXT } from "@/lib/navigation/surface-policy";
import { usePluginRegistry } from "@/lib/plugins/registry";
import type { TaskListingPage } from "@/lib/task-listing/view-navigation";
import { cn } from "@/lib/utils";
import { PluginActionRowsContext } from "./plugin-action-surface";
import { PluginSlotPresence } from "./plugin-slot-presence";

export type MobilePluginWorkspaceContext = {
  workspaceId?: string;
  workspaceLabel?: string;
  currentPage: TaskListingPage;
};

type MobilePluginNavSectionProps = {
  /** Closes the surrounding menu sheet once a plugin page is opened. */
  onNavigate: () => void;
  /** Page-scoped plugin status and controls for this menu. */
  actions?: ReactNode;
  /** Custom sidebar layouts already place plugin destinations themselves. */
  includeDestinations?: boolean;
  /** Phone app navigation groups workspace slots with page contributions. */
  workspaceContext?: MobilePluginWorkspaceContext;
};

/**
 * A plugin panel opens under its trigger and may size itself from the trigger's
 * position. Scroll a low trigger up before the plugin's own handler measures it.
 */
function revealPluginTrigger(event: MouseEvent<HTMLDivElement>) {
  const trigger = (event.target as Element).closest('button[aria-expanded="false"]');
  if (!trigger || trigger.getBoundingClientRect().bottom <= window.innerHeight / 2) return;
  trigger.scrollIntoView({ block: "start" });
}

/**
 * Mobile counterpart to the desktop sidebar's `<PluginNavItems/>`: the
 * hamburger-sheet surface for plugin-registered "main"-section nav items
 * (`registerNavItem({ section: "main" })`, the default). The desktop rail is
 * `hidden md:block`, so without this section a plugin's own page has no phone
 * entry point at all. "integrations"-section items keep rendering inside
 * `MobileIntegrationsSection`.
 */
export function MobilePluginNavSection({
  onNavigate,
  actions,
  includeDestinations = true,
  workspaceContext,
}: MobilePluginNavSectionProps) {
  const { t } = useTranslation();
  const registry = usePluginRegistry();
  const [renderedTaskPluginIds, setRenderedTaskPluginIds] = useState<string[]>([]);
  const taskPluginIds = actions ? renderedTaskPluginIds : [];
  const { hasMainActions, hasSidebarActions } = workspaceSlotAvailability(
    registry,
    workspaceContext,
    taskPluginIds,
  );
  const hasWorkspaceActions = hasMainActions || hasSidebarActions;
  // Resolved directly rather than through `useStaticDestinations`: this group's
  // hrefs are static plugin paths, so it needs neither workspace context nor the
  // availability subscription. Matches the desktop rail in `plugin-nav-items.tsx`.
  const destinations = includeDestinations
    ? resolveDestinations({
        surface: "mobileMenu",
        section: "plugins",
        ctx: NO_WORKSPACE_CONTEXT,
        pluginItems: registry.getNavRegistrations(),
      })
    : [];

  if (!actions && !hasWorkspaceActions && destinations.length === 0) return null;

  return (
    <section
      className={cn("space-y-3", workspaceContext && "border-t border-border pt-4")}
      data-testid="mobile-plugin-nav-section"
      aria-label={t("common:plugins")}
    >
      <h3 className="text-sm font-medium">{t("common:plugins")}</h3>
      {(hasWorkspaceActions || actions) && (
        <PluginActionRowsContext.Provider value>
          <div
            className="flex min-w-0 flex-col items-stretch gap-2 [&_[data-slot=button][aria-expanded]]:justify-start [&_[data-slot=button][aria-expanded]]:gap-3 [&_[data-slot=button][aria-expanded]]:px-3"
            onClickCapture={revealPluginTrigger}
          >
            {hasWorkspaceActions && workspaceContext && (
              <WorkspacePluginControls
                context={workspaceContext}
                hasMainActions={hasMainActions}
                hasSidebarActions={hasSidebarActions}
                excludePluginIds={taskPluginIds}
              />
            )}
            {actions && (
              <PluginSlotPresence name="chat-top-bar" onChange={setRenderedTaskPluginIds}>
                {actions}
              </PluginSlotPresence>
            )}
          </div>
        </PluginActionRowsContext.Provider>
      )}
      {destinations.length > 0 && (
        <DestinationRows
          destinations={destinations}
          onNavigate={onNavigate}
          pluginTestIdPrefix="mobile-plugin-nav-item-"
        />
      )}
    </section>
  );
}

function WorkspacePluginControls({
  context,
  hasMainActions,
  hasSidebarActions,
  excludePluginIds,
}: {
  context: MobilePluginWorkspaceContext;
  hasMainActions: boolean;
  hasSidebarActions: boolean;
  excludePluginIds: readonly string[];
}) {
  return (
    <div className="flex min-w-0 flex-col items-stretch gap-2">
      {hasMainActions && (
        <MainTopBarPluginActions
          {...context}
          presentation="mobile"
          excludePluginIds={excludePluginIds}
        />
      )}
      {hasSidebarActions && context.workspaceId && (
        <AppSidebarWorkspaceActions
          workspaceId={context.workspaceId}
          workspaceLabel={context.workspaceLabel}
          presentation="mobile"
        />
      )}
    </div>
  );
}

function workspaceSlotAvailability(
  registry: ReturnType<typeof usePluginRegistry>,
  context?: MobilePluginWorkspaceContext,
  excludePluginIds: readonly string[] = [],
) {
  return {
    hasMainActions:
      !!context &&
      registry
        .getSlotRegistrations("main-top-bar")
        .some(({ pluginId }) => !excludePluginIds.includes(pluginId)),
    hasSidebarActions:
      !!context?.workspaceId &&
      registry.getSlotRegistrations("sidebar-workspace-actions").length > 0,
  };
}
