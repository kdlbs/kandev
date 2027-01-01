"use client";

import { useKanbanOff } from "@/hooks/use-workspace-apps";
import { IconHome, IconInbox, IconMessageCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { usePathname } from "@/lib/routing/client-router";
import { selectWorkspaceStartPageId } from "@/lib/navigation/workspace-start-page";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeInboxCount } from "@/lib/state/slices/office/selectors";
import {
  selectAttentionCount,
  selectAttentionIncomplete,
  selectAttentionTruncated,
} from "@/lib/needs-you-inbox/attention-count";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useOfficeModeState } from "@/hooks/use-in-office";
import { useQuickChatLauncher } from "@/hooks/use-quick-chat-launcher";
import { useQuickChatActivity } from "@/components/quick-chat/use-quick-chat-activity";
import { homeDestinationHref } from "@/lib/navigation/core-destinations";
import { NEEDS_YOU_INBOX_HREF } from "@/lib/navigation/needs-you-inbox-destination";
import { AppSidebarNavItem } from "./app-sidebar-nav-item";
import { AppSidebarNewTaskItem } from "./app-sidebar-new-task-item";

type AppSidebarPrimaryNavProps = {
  collapsed: boolean;
  showHome?: boolean;
  showNewTask?: boolean;
};

export function AppSidebarHomeItem({ collapsed }: { collapsed: boolean }) {
  const { t } = useTranslation();
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const startupPage = useAppStore((s) => s.userSettings.startupPage);
  const startPageId = useAppStore((s) => selectWorkspaceStartPageId(s, workspaceId));
  const mode = useOfficeModeState();
  const pathname = usePathname();
  const inOffice = mode === "office";
  const kanbanOff = useKanbanOff();
  const homeHref =
    mode === "unknown"
      ? undefined
      : homeDestinationHref({ workspaceId, inOffice, startupPage, kanbanOff, startPageId });

  return (
    <AppSidebarNavItem
      icon={IconHome}
      label={t("sidebar:home")}
      // The same rule the brand link resolves through, so the two "home"
      // affordances in this header can never point at different URLs.
      href={homeHref}
      disabled={mode === "unknown"}
      collapsed={collapsed}
      exactMatch
      isActive={mode === "kanban" ? ["/", "/tasks", "/threads"].includes(pathname) : undefined}
    />
  );
}

export function AppSidebarFixedNav({
  collapsed,
  showOfficeInbox = true,
  showNeedsYouInbox = true,
  showQuickChat = true,
}: {
  collapsed: boolean;
  showOfficeInbox?: boolean;
  showNeedsYouInbox?: boolean;
  showQuickChat?: boolean;
}) {
  const { t } = useTranslation();
  const inboxCount = useAppStore(selectOfficeInboxCount);
  const needsYouInboxEnabled = useFeature("needsYouInbox");
  const needsYouInboxCount = useAppStore(selectAttentionCount);
  const needsYouInboxIncomplete = useAppStore(selectAttentionIncomplete);
  const needsYouInboxTruncated = useAppStore(selectAttentionTruncated);
  const mode = useOfficeModeState();
  const inOffice = mode === "office";

  let needsYouBadgeSuffix: string | undefined;
  if (needsYouInboxIncomplete) {
    needsYouBadgeSuffix = " !";
  } else if (needsYouInboxTruncated) {
    needsYouBadgeSuffix = "+";
  }

  return (
    <>
      {inOffice && showOfficeInbox && (
        <AppSidebarNavItem
          icon={IconInbox}
          label={t("sidebar:inbox")}
          href="/office/inbox"
          badge={inboxCount}
          collapsed={collapsed}
        />
      )}
      {/* The destination is the Inbox (design-03#D4). "Needs you" names the one
          bucket it renders, not the place, and is used only in Office mode,
          where AC .3 keeps this entry present alongside Office's own Inbox row
          and two identically named rows would be indistinguishable. */}
      {needsYouInboxEnabled && showNeedsYouInbox && (
        <AppSidebarNavItem
          icon={IconInbox}
          label={inOffice ? t("sidebar:needsYouInbox") : t("sidebar:inbox")}
          href={NEEDS_YOU_INBOX_HREF}
          badge={needsYouInboxCount}
          badgeSuffix={needsYouBadgeSuffix}
          badgeDescription={
            needsYouInboxIncomplete ? t("needsYouInbox:pr.statusUnavailable") : undefined
          }
          collapsed={collapsed}
          testId="sidebar-needs-you-inbox"
        />
      )}
      {showQuickChat && <SidebarQuickChatItem collapsed={collapsed} />}
    </>
  );
}

function SidebarQuickChatItem({ collapsed }: { collapsed: boolean }) {
  const workspaceId = useAppStore((s) => s.workspaces.activeId);
  const kanbanOff = useKanbanOff();
  const open = useQuickChatLauncher(workspaceId);
  const { activity, label } = useQuickChatActivity(workspaceId);
  if (!workspaceId || (!collapsed && !kanbanOff)) return null;
  return (
    <AppSidebarNavItem
      icon={IconMessageCircle}
      label={label}
      onClick={open}
      collapsed={collapsed}
      activity={activity}
    />
  );
}

export function AppSidebarPrimaryNav({
  collapsed,
  showHome = true,
  showNewTask = true,
}: AppSidebarPrimaryNavProps) {
  const kanbanOff = useKanbanOff();
  return (
    <div className="flex flex-col gap-1">
      {showNewTask && !kanbanOff && <AppSidebarNewTaskItem collapsed={collapsed} />}
      {showHome && <AppSidebarHomeItem collapsed={collapsed} />}
      <AppSidebarFixedNav collapsed={collapsed} />
    </div>
  );
}
