"use client";

import { useEffect, useState } from "react";

import { KanbanWithPreview } from "@/components/kanban-with-preview";
import { OnboardingDialog } from "@/components/onboarding-dialog";
import { selectWorkspaceStartPageId } from "@/lib/navigation/workspace-start-page";
import { useAppStore } from "@/components/state-provider";
import { getLocalStorage, setLocalStorage } from "@/lib/local-storage";
import { STORAGE_KEYS } from "@/lib/settings/constants";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { useTaskListingView } from "@/hooks/use-task-listing-view";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { BOARD_GRAPH_FOCUS_PARAM } from "@/lib/links";
import { getRecentTasks } from "@/lib/recent-tasks";
import { readStartupHomeIntent } from "@/lib/startup-page";
import { chatCardPageStartHref, resolveHomeStartup } from "@/lib/navigation/workspace-home";
import { useTranslation } from "react-i18next";

type PageClientProps = {
  workspaceId?: string;
  initialTaskId?: string;
  initialSessionId?: string;
};

export function PageClient({ workspaceId, initialTaskId, initialSessionId }: PageClientProps) {
  const { t } = useTranslation();
  const router = useRouter();
  const searchParams = useSearchParams();
  const hasBoardGraphFocus = Boolean(searchParams.get(BOARD_GRAPH_FOCUS_PARAM));
  const { isMobile } = useResponsiveBreakpoint();
  const { preferredView } = useTaskListingView();
  const workbenchEnabled = useAppStore((state) => state.features?.workbench ?? false);
  const startupPage = useAppStore((state) => state.userSettings.startupPage);
  const startPageId = useAppStore((state) =>
    selectWorkspaceStartPageId(state, workspaceId ?? state.workspaces.activeId),
  );
  const startupIntent = readStartupHomeIntent(searchParams, initialTaskId, initialSessionId);
  const skipWorkspaceStart = workbenchEnabled && searchParams.get("workspaceStart") === "home";
  const resolvedIntent = skipWorkspaceStart ? "overview" : startupIntent;
  const [recentTasks, setRecentTasks] = useState<ReturnType<typeof getRecentTasks> | null>(null);
  const { href: redirectHref, openingLastTask: startupOpeningLastTask } = resolveHomeStartup({
    startupPage,
    preferredView,
    workspaceId,
    recentTasks,
    intent: resolvedIntent,
  });
  let resolvedRedirectHref = redirectHref;
  if (skipWorkspaceStart) resolvedRedirectHref = null;
  else if (resolvedIntent === "startup" && startPageId)
    resolvedRedirectHref = chatCardPageStartHref(startPageId);
  const openingLastTask = !skipWorkspaceStart && startupOpeningLastTask;
  const [showOnboarding, setShowOnboarding] = useState(() => {
    if (typeof window === "undefined") return false;
    const completed = getLocalStorage(STORAGE_KEYS.ONBOARDING_COMPLETED, false);
    return !completed;
  });
  const [boardKey, setBoardKey] = useState(0);

  const handleOnboardingComplete = () => {
    setLocalStorage(STORAGE_KEYS.ONBOARDING_COMPLETED, true);
    setShowOnboarding(false);
    setBoardKey((prev) => prev + 1);
  };

  useEffect(() => {
    setRecentTasks(getRecentTasks());
  }, []);

  useEffect(() => {
    if (resolvedRedirectHref) router.replace(resolvedRedirectHref);
  }, [resolvedRedirectHref, router]);

  if (openingLastTask) {
    return (
      <div className="flex h-full min-h-0 w-full items-center justify-center bg-background">
        <p role="status" aria-live="polite" className="text-sm text-muted-foreground">
          {t("common:openingLastTask")}
        </p>
      </div>
    );
  }

  return (
    <>
      {showOnboarding && (
        <OnboardingDialog
          open={!isMobile && !hasBoardGraphFocus}
          onComplete={handleOnboardingComplete}
        />
      )}
      <KanbanWithPreview
        key={boardKey}
        initialTaskId={initialTaskId}
        initialSessionId={initialSessionId}
      />
    </>
  );
}
