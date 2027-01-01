"use client";

import { useKanbanOff } from "@/hooks/use-workspace-apps";
import { useCallback, useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconInbox } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Badge } from "@kandev/ui/badge";
import Link from "@/components/routing/app-link";
import { useAppStore } from "@/components/state-provider";
import { useQuickChatLauncher } from "@/hooks/use-quick-chat-launcher";
import { useQuickTerminalLauncher } from "@/hooks/use-quick-terminal-launcher";
import { useStaticDestinations } from "@/hooks/use-app-destinations";
import { useOfficeModeState } from "@/hooks/use-in-office";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { CHAT_CARD_PAGE_OWNER } from "@/lib/plugins/chat-card-page-nav";
import { cn } from "@/lib/utils";
import { usePathname } from "@/lib/routing/client-router";
import {
  useSidebarLayoutNavigation,
  type SidebarAutomationData,
} from "@/hooks/domains/sidebar/use-sidebar-layout-navigation";
import { requestNewTaskCreation } from "@/lib/desktop/new-task-request";
import type { ProjectedSidebarNode, ProjectedShortcut } from "@/lib/sidebar/layout-projection";
import type { ResolvedDestination } from "@/lib/navigation/types";
import type { ShortcutCatalogEntry } from "@/lib/sidebar/shortcut-catalog";
import { ShortcutSection } from "@/components/app-sidebar/shortcut-section";
import type { ShortcutActivation } from "@/components/app-sidebar/shortcut-section-actions";
import { workspaceSettingsHref } from "@/lib/settings/workspace-settings-tabs";
import {
  formatAttentionCountLabel,
  selectAttentionCount,
  selectAttentionIncomplete,
  selectAttentionTruncated,
} from "@/lib/needs-you-inbox/attention-count";
import { selectOfficeInboxCount } from "@/lib/state/slices/office/selectors";
import { NEEDS_YOU_INBOX_HREF } from "@/lib/navigation/needs-you-inbox-destination";
import { MobileSidebarCustomization } from "./mobile-sidebar-customization";
import { MobileNewTaskRow } from "./mobile-new-task-row";
import { DestinationRows } from "./destination-rows";
import { MobileAutomationsSection } from "./mobile-automations-section";
import { MobileAutomationRow } from "./mobile-automation-row";
import { MobileCoordinatorsSection } from "./mobile-coordinators-section";
import { MobileCanvasesSection } from "./mobile-canvases-section";
import { MobileIntegrationsSection } from "@/components/integrations/integrations-menu";

import {
  integrationPluginLayout,
  integrationPluginDestinations,
} from "@/lib/sidebar/integration-plugin-layout";

type MobileSidebarLayoutNavigationProps = {
  quickActions?: ReactNode;
  homeCoversListings?: boolean;
  onNavigate: () => void;
  omitSections: Set<string>;
  omitDestinations: string[];
  sidebarCustomizationTarget?: HTMLDivElement | null;
};

type MobileLayoutNodeProps = {
  quickActions?: ReactNode;
  homeCoversListings?: boolean;
  node: ProjectedSidebarNode;
  integrationPlugins: ResolvedDestination[];
  homeDestination?: ResolvedDestination;
  destinationHrefs: Map<string, string | undefined>;
  workspaceId?: string;
  canvasEntries: ShortcutCatalogEntry[];
  catalog: ReturnType<typeof useSidebarLayoutNavigation>["catalog"];
  omitSections: Set<string>;
  omitDestinations: string[];
  activity: ReturnType<typeof useSidebarLayoutNavigation>["activity"];
  automationData: SidebarAutomationData;
  onActivateShortcut: ShortcutActivation;
  onNavigate: () => void;
};

function destinationHrefsFrom(catalog: ShortcutCatalogEntry[]) {
  return new Map(
    catalog
      .filter((entry) => entry.target.kind === "destination")
      .map((entry) => [entry.target.id, entry.href]),
  );
}

function resourceShortcuts(
  node: ProjectedSidebarNode,
  entries: ReturnType<typeof useSidebarLayoutNavigation>["catalog"]["catalog"],
  omitDestinations: string[],
): ProjectedSidebarNode {
  const shortcuts: ProjectedShortcut[] = entries
    .filter(
      (entry) => entry.target.kind !== "destination" || !omitDestinations.includes(entry.target.id),
    )
    .map((entry, index) => ({
      id: `${node.id}:${entry.target.kind}:${entry.target.id}:${index}`,
      target: entry.target,
      label: entry.label,
      icon: entry.icon ?? node.icon,
      ...(entry.href ? { href: entry.href } : {}),
      source: entry.source ?? "builtin",
      available: entry.available,
    }));
  return { ...node, shortcuts };
}

function filterNodeShortcuts(
  node: ProjectedSidebarNode,
  omitDestinations: string[],
): ProjectedSidebarNode {
  return {
    ...node,
    shortcuts: node.shortcuts.filter(
      (shortcut) =>
        shortcut.target.kind !== "destination" || !omitDestinations.includes(shortcut.target.id),
    ),
  };
}

function isCardPageNode(node: ProjectedSidebarNode): boolean {
  return node.destinationId?.startsWith(`plugin:${CHAT_CARD_PAGE_OWNER}:`) === true;
}

export function MobilePluginRow({
  node,
  href,
  onNavigate,
}: {
  node: ProjectedSidebarNode;
  href?: string;
  onNavigate: () => void;
}) {
  const Icon = node.icon;
  const pathname = usePathname();
  const isCardPage = isCardPageNode(node);
  const current = isCardPage && pathname === href;
  const content = (
    <>
      <Icon className="h-4 w-4 shrink-0" />
      <span className="min-w-0 flex-1 truncate text-left">{node.label}</span>
    </>
  );
  if (!href) {
    return (
      <Button
        variant="outline"
        disabled
        className="h-11 w-full justify-start gap-3 px-3"
        data-testid={`mobile-plugin-nav-item-${node.pluginItemId ?? node.destinationId ?? node.id}`}
      >
        {content}
      </Button>
    );
  }
  return (
    <Button
      asChild
      variant="outline"
      className={cn(
        "h-11 w-full cursor-pointer justify-start gap-3 px-3",
        isCardPage && "aria-[current=page]:bg-primary/10 dark:aria-[current=page]:bg-primary/10",
      )}
    >
      <Link
        href={href}
        onClick={onNavigate}
        aria-current={current ? "page" : undefined}
        data-testid={`mobile-plugin-nav-item-${node.pluginItemId ?? node.destinationId ?? node.id}`}
      >
        {content}
      </Link>
    </Button>
  );
}

function MobileRequiredRows({
  onNavigate,
  omitSections,
  omitDestinations,
  inboxKind = "none",
}: {
  onNavigate: () => void;
  omitSections: Set<string>;
  omitDestinations: string[];
  inboxKind?: "office" | "needs-you" | "none";
}) {
  const primary = useStaticDestinations("mobileMenu", "primary");
  if (omitSections.has("primary")) return null;
  if (inboxKind !== "none") return <MobileInboxRow kind={inboxKind} onNavigate={onNavigate} />;
  const fixedDestinations = primary.filter(
    (destination) =>
      (destination.id === "tasks" || destination.id === "threads") &&
      !omitDestinations.includes(destination.id),
  );
  if (!fixedDestinations.length) return null;
  return (
    <div className="flex flex-col gap-3" data-testid="mobile-sidebar-fixed-navigation">
      {fixedDestinations.length > 0 && (
        <DestinationRows
          destinations={fixedDestinations}
          onNavigate={onNavigate}
          className="h-11 gap-3 px-3 text-sm aria-[current=page]:bg-primary/10"
        />
      )}
    </div>
  );
}

function MobileInboxRow({
  kind,
  onNavigate,
}: {
  kind: "office" | "needs-you";
  onNavigate: () => void;
}) {
  const { t } = useTranslation();
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const mode = useOfficeModeState();
  const enabled = useFeature("needsYouInbox");
  const count = useAppStore(selectAttentionCount);
  const attentionIncomplete = useAppStore(selectAttentionIncomplete);
  const attentionTruncated = useAppStore(selectAttentionTruncated);
  const officeCount = useAppStore(selectOfficeInboxCount);
  const office = kind === "office";
  if (office && mode !== "office") return null;
  if (!office && (!enabled || !workspaceId)) return null;
  const label = !office && mode === "office" ? t("sidebar:needsYouInbox") : t("sidebar:inbox");
  const badge = office ? officeCount : count;
  const incomplete = !office && attentionIncomplete;
  const truncated = !office && attentionTruncated;
  const badgeLabel = formatAttentionCountLabel(badge, incomplete, truncated);
  return (
    <Button
      asChild
      variant="outline"
      className="h-11 w-full cursor-pointer justify-start gap-3 px-3"
    >
      <Link
        href={office ? "/office/inbox" : NEEDS_YOU_INBOX_HREF}
        onClick={onNavigate}
        aria-description={incomplete ? t("needsYouInbox:pr.statusUnavailable") : undefined}
      >
        <IconInbox className="h-4 w-4 shrink-0" />
        <span className="flex-1 text-left">{label}</span>
        {badgeLabel && <Badge>{badgeLabel}</Badge>}
      </Link>
    </Button>
  );
}

function SavedMobileAutomationRows({
  node,
  catalog,
  workspaceId,
  activity,
  automationData,
  onNavigate,
}: MobileLayoutNodeProps) {
  const { t } = useTranslation();
  const entries = catalog.catalog.filter((entry) => entry.target.kind === "automation");
  const activityError = catalog.automations.some((item) => activity.getActivity(item.id)?.error);
  return (
    <div className="space-y-2">
      {catalog.loading && (
        <p role="status" className="text-sm text-muted-foreground">
          {t("common:loading")}
        </p>
      )}
      {(catalog.error || activityError) && (
        <div role="alert" className="space-y-2 text-sm">
          <p>
            {catalog.error
              ? t("automations:failedToLoadAutomations")
              : t("automations:failedToLoadAutomationActivity")}
          </p>
          <Button
            variant="outline"
            className="h-11 cursor-pointer"
            onClick={automationData.refresh}
          >
            {t("automations:tryAgain")}
          </Button>
        </div>
      )}
      {!catalog.loading && !catalog.error && (
        <div className="flex min-w-0 flex-col gap-0.5">
          {resourceShortcuts(node, entries, []).shortcuts.map((shortcut) => (
            <MobileAutomationRow
              key={shortcut.id}
              shortcut={shortcut}
              activity={activity.getActivity(shortcut.target.id)}
              failureExplained
              onNavigate={onNavigate}
            />
          ))}
        </div>
      )}
      <Button asChild variant="outline" className="h-11 w-full cursor-pointer justify-start px-3">
        <Link
          href={`${workspaceSettingsHref(workspaceId!, "automations")}/new`}
          onClick={onNavigate}
        >
          {t("automations:setUpAnAutomation")}
        </Link>
      </Button>
    </div>
  );
}

function MobileResource(props: MobileLayoutNodeProps) {
  const {
    node,
    workspaceId,
    canvasEntries,
    catalog,
    automationData,
    omitDestinations,
    onNavigate,
  } = props;
  switch (node.destinationId) {
    case "automations":
      return workspaceId ? (
        <MobileAutomationsSection
          workspaceId={workspaceId}
          onNavigate={onNavigate}
          automations={automationData.automations}
          definitionsLoading={automationData.definitionsLoading}
          definitionsError={automationData.definitionsError}
          summaries={automationData.summaries}
          summariesLoading={automationData.summariesLoading}
          summariesError={automationData.summariesError}
          refresh={automationData.refresh}
        >
          <SavedMobileAutomationRows {...props} />
        </MobileAutomationsSection>
      ) : null;
    case "canvases":
      return workspaceId ? (
        <MobileCanvasesSection
          workspaceId={workspaceId}
          entries={canvasEntries}
          loading={catalog.canvasLoading}
          error={catalog.canvasError}
          onRetry={catalog.refresh}
          onNavigate={onNavigate}
        />
      ) : null;
    case "integrations":
      return (
        <MobileIntegrationsSection
          onNavigate={onNavigate}
          showSetup
          collapsible={!!props.homeCoversListings}
          pluginDestinations={props.integrationPlugins}
          omitDestinations={omitDestinations}
        />
      );
    default:
      return null;
  }
}

function MobileBuiltinNodeContent(props: MobileLayoutNodeProps) {
  const {
    node,
    homeCoversListings,
    homeDestination,
    quickActions,
    omitSections,
    omitDestinations,
    catalog,
    activity,
    onActivateShortcut,
    onNavigate,
  } = props;
  if (node.destinationId === "inbox" || node.destinationId === "needs_you_inbox")
    return (
      <MobileRequiredRows
        inboxKind={node.destinationId === "inbox" ? "office" : "needs-you"}
        onNavigate={onNavigate}
        omitSections={omitSections}
        omitDestinations={omitDestinations}
      />
    );
  if (node.destinationId === "home") {
    if (omitSections.has("primary") || omitDestinations.includes("home")) return null;
    return homeDestination ? (
      <>
        <DestinationRows
          destinations={[homeDestination]}
          onNavigate={onNavigate}
          homeCoversListings={homeCoversListings}
          className="h-11 gap-3 px-3 text-sm aria-[current=page]:bg-primary/10"
        />
        {quickActions}
      </>
    ) : null;
  }
  if (node.destinationId === "new_task")
    return omitSections.has("primary") || omitDestinations.includes("new_task") ? null : (
      <MobileNewTaskRow onNavigate={onNavigate} />
    );
  if (node.destinationId === "coordinators")
    return <MobileCoordinatorsSection onNavigate={onNavigate} />;
  if (homeCoversListings) return <MobileResource {...props} />;

  const entries = catalog.catalog.filter((entry) => {
    if (node.destinationId === "automations") return entry.target.kind === "automation";
    if (node.destinationId === "canvases") return entry.target.kind === "canvas";
    return false;
  });
  return (
    <ShortcutSection
      node={resourceShortcuts(node, entries, omitDestinations)}
      mobile
      getActivity={activity.getActivity}
      onActivateShortcut={onActivateShortcut}
      onNavigate={onNavigate}
    />
  );
}

function MobileBuiltinNode(props: MobileLayoutNodeProps) {
  if (props.node.destinationId === "integrations")
    return props.omitSections.has("integrations") ? null : <MobileResource {...props} />;
  return <MobileBuiltinNodeContent {...props} />;
}

function MobileLayoutNode(props: MobileLayoutNodeProps) {
  const { node, omitSections, omitDestinations, destinationHrefs, onNavigate } = props;
  if (node.kind === "plugin") {
    if (omitSections.has(node.pluginSection ?? "plugins")) return null;
    return (
      <MobilePluginRow
        node={node}
        href={node.destinationId ? destinationHrefs.get(node.destinationId) : undefined}
        onNavigate={onNavigate}
      />
    );
  }
  if (node.kind === "shortcuts") {
    return (
      <ShortcutSection
        node={filterNodeShortcuts(node, omitDestinations)}
        mobile
        getActivity={props.activity.getActivity}
        onActivateShortcut={props.onActivateShortcut}
        onNavigate={onNavigate}
      />
    );
  }
  return <MobileBuiltinNode {...props} />;
}

function isPhonePrimaryNode(node: ProjectedSidebarNode) {
  return (
    node.kind === "builtin" && (node.destinationId === "home" || node.destinationId === "new_task")
  );
}

export function MobileSidebarLayoutNavigation({
  quickActions,
  homeCoversListings,
  onNavigate,
  omitSections,
  omitDestinations,
  sidebarCustomizationTarget,
}: MobileSidebarLayoutNavigationProps) {
  const navigation = useSidebarLayoutNavigation();
  const { workspaceId, catalog, projection, activity } = navigation;
  const workspaceMode = useOfficeModeState();
  const kanbanOff = useKanbanOff();
  const openQuickChat = useQuickChatLauncher(workspaceId);
  const openQuickTerminal = useQuickTerminalLauncher(workspaceId);
  const primary = useStaticDestinations("mobileMenu", "primary");
  const destinationHrefs = useMemo(() => destinationHrefsFrom(catalog.catalog), [catalog.catalog]);
  const activateShortcut: ShortcutActivation = useCallback(
    (shortcut) => {
      if (shortcut.target.kind !== "host_action") return;
      onNavigate();
      if (!kanbanOff && shortcut.target.id === "new_task") requestNewTaskCreation();
      if (shortcut.target.id === "quick_chat") openQuickChat();
      if (shortcut.target.id === "quick_terminal") void openQuickTerminal();
    },
    [kanbanOff, onNavigate, openQuickChat, openQuickTerminal],
  );
  // The phone projection keeps saved tools in order without rewriting desktop preferences.
  const grouped = integrationPluginLayout(projection.nodes);
  const integrationPlugins = integrationPluginDestinations(projection.nodes, catalog.catalog);
  const visibleNodes = (workspaceMode === "office" ? projection.nodes : grouped.topLevel).filter(
    (node) => node.visible,
  );
  const hasVisibleHome =
    !omitSections.has("primary") &&
    !omitDestinations.includes("home") &&
    visibleNodes.some((node) => node.destinationId === "home");
  const homeDestination = primary.find((destination) => destination.id === "home");
  const canvasEntries = catalog.catalog.filter((entry) => entry.target.kind === "canvas");
  const phoneMain = homeCoversListings && workspaceMode === "kanban";
  const primaryNodes = phoneMain
    ? [
        ...visibleNodes.filter(
          (node) => isPhonePrimaryNode(node) && node.destinationId === "new_task",
        ),
        ...visibleNodes.filter((node) => isPhonePrimaryNode(node) && node.destinationId === "home"),
      ]
    : visibleNodes;
  const toolNodes = phoneMain ? visibleNodes.filter((node) => !isPhonePrimaryNode(node)) : [];
  const renderNode = (node: ProjectedSidebarNode) => (
    <MobileLayoutNode
      key={node.id}
      node={node}
      integrationPlugins={integrationPlugins}
      homeDestination={homeDestination}
      homeCoversListings={homeCoversListings}
      quickActions={quickActions}
      destinationHrefs={destinationHrefs}
      workspaceId={workspaceId}
      canvasEntries={canvasEntries}
      catalog={catalog}
      omitSections={omitSections}
      omitDestinations={omitDestinations}
      activity={activity}
      automationData={navigation}
      onActivateShortcut={activateShortcut}
      onNavigate={onNavigate}
    />
  );

  return (
    <div
      className="flex min-w-0 flex-col gap-4 md:gap-6"
      data-testid="mobile-sidebar-layout-navigation"
    >
      <div className="flex min-w-0 flex-col gap-2 md:gap-3">
        {!hasVisibleHome && quickActions}
        {primaryNodes.map(renderNode)}
      </div>
      {toolNodes.length > 0 && (
        <div className="flex min-w-0 flex-col gap-3">{toolNodes.map(renderNode)}</div>
      )}
      <MobileSidebarCustomization
        nodes={projection.nodes}
        catalog={catalog.catalog}
        onNavigate={onNavigate}
        headerTarget={sidebarCustomizationTarget}
      />
      <MobileRequiredRows
        onNavigate={onNavigate}
        omitSections={omitSections}
        omitDestinations={omitDestinations}
      />
    </div>
  );
}
