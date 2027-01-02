"use client";

import { useEffect, type ReactNode } from "react";
import { IconDots } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { toast } from "@/lib/toast/sonner";
import { PageShell } from "@/components/page-shell";
import Link from "@/components/routing/app-link";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useSidebarCustomization } from "@/hooks/domains/sidebar/use-sidebar-customization";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { workspaceHomeFallbackHref } from "@/lib/navigation/workspace-home";
import { cardReadsTasks } from "@/lib/plugins/chat-card-data-access";
import {
  allowChatCard,
  declineChatCard,
  retryChatCard,
  setChatCardHomeHidden,
  setChatCardPage,
  type ChatCardSnapshot,
  undoChatCard,
  useChatCard,
} from "@/lib/plugins/chat-card";
import { resolveChatCardPageStart } from "@/lib/plugins/chat-card-page-nav";
import { getCardOriginChat, type CardOriginChat } from "@/lib/plugins/chat-card-origin";
import { normalizeCardEntries } from "@/lib/plugins/chat-card-types";
import { PanelBody } from "./chat-card-panel";
import { OpenChatMenuItem } from "./chat-card-open-chat-menu-item";
import { ChatCardRefreshMenuItems } from "./chat-card-refresh-menu-items";
import { PluginActionSurfaceProvider } from "./plugin-action-surface";

const TEXT = "text-sm text-muted-foreground";

function PageActions({
  id,
  canUndo,
  disabled,
  refresh,
  originChat,
  touch,
  isStartPage,
  homeHidden,
}: {
  id: string;
  canUndo: boolean;
  disabled: boolean;
  refresh?: ChatCardSnapshot["refresh"];
  originChat: CardOriginChat | null;
  touch: boolean;
  isStartPage: boolean;
  homeHidden: boolean;
}) {
  const { t } = useTranslation("plugins");
  const { mutate, status, enabled } = useSidebarCustomization();
  const startPageDisabled = disabled || !enabled || status === "saving";
  const toggleHomeHidden = () => {
    void setChatCardHomeHidden(id, !homeHidden).then((result) => {
      if (result === "home_full") toast.error(t("chatCardHomeFull"));
      else if (result === "error") toast.error(t("chatCardHomeHiddenActionFailed"));
    });
  };
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t("chatCardMenu")}
          className="h-11 w-11 md:size-8"
        >
          <IconDots className="h-4 w-4" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-40">
        <OpenChatMenuItem
          originChat={originChat}
          disabled={disabled}
          className="min-h-11 md:min-h-8"
        />
        {canUndo ? (
          <DropdownMenuItem
            className="min-h-11 md:min-h-8"
            disabled={disabled}
            onSelect={() => void undoChatCard(id)}
          >
            {t("chatCardUndo")}
          </DropdownMenuItem>
        ) : null}
        <DropdownMenuItem
          className="min-h-11 md:min-h-8"
          disabled={disabled}
          onSelect={toggleHomeHidden}
        >
          {t(homeHidden ? "chatCardShowOnHome" : "chatCardHideFromHome")}
        </DropdownMenuItem>
        <DropdownMenuItem
          className="min-h-11 md:min-h-8"
          disabled={startPageDisabled}
          onSelect={() =>
            void mutate((layout) =>
              layout.startPageId === id
                ? { ...layout, startPageId: undefined }
                : { ...layout, startPageId: id },
            )
          }
        >
          {t(isStartPage ? "chatCardStopUsingAsStartPage" : "chatCardUseAsStartPage")}
        </DropdownMenuItem>
        <ChatCardRefreshMenuItems id={id} refresh={refresh} disabled={disabled} touch={touch} />
        <DropdownMenuItem
          variant="destructive"
          className="min-h-11 md:min-h-8"
          disabled={disabled}
          onSelect={() => void setChatCardPage(id, false)}
        >
          {t("chatCardRemovePage")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function PageBody({
  id,
  unavailable,
  homeHref,
}: {
  id: string;
  unavailable: boolean;
  homeHref: string;
}) {
  const snapshot = useChatCard();
  const entry = snapshot.cards?.find((card) => card.id === id);
  const serverEntry = normalizeCardEntries(snapshot.state).find((card) => card.id === id);
  if (pageNotAvailable(snapshot, entry, unavailable))
    return <PageUnavailable homeHref={homeHref} />;
  if (!snapshot.state) {
    return (
      <PanelBody
        snapshot={{ ...snapshot, phase: snapshot.loadFailed ? "offline" : "loading" }}
        onRetry={() => retryChatCard(id)}
        onAllow={() => void allowChatCard(id)}
        onDecline={() => void declineChatCard(id)}
      />
    );
  }
  if (entry?.pageRemoved) {
    return (
      <PageRemoved
        id={id}
        homeHref={homeHref}
        canUndo={serverEntry?.canUndo === true}
        disabled={entry.phase === "offline" || entry.removing || entry.undoing || entry.answering}
      />
    );
  }
  if (!entry || !hasVisiblePage(entry, serverEntry)) return <PageUnavailable homeHref={homeHref} />;
  return (
    <PanelBody
      snapshot={entry}
      onRetry={() => retryChatCard(id)}
      onAllow={() => void allowChatCard(id)}
      onDecline={() => void declineChatCard(id)}
    />
  );
}

function pageNotAvailable(
  snapshot: ChatCardSnapshot,
  entry: ChatCardSnapshot | undefined,
  unavailable: boolean,
): boolean {
  return unavailable || snapshot.accessRefused || entry?.phase === "removed";
}

function hasVisiblePage(
  entry: NonNullable<ReturnType<typeof useChatCard>["cards"]>[number],
  serverEntry: ReturnType<typeof normalizeCardEntries>[number] | undefined,
): boolean {
  return entry.page === true && Boolean(entry.card || serverEntry?.pending);
}

function PageUnavailable({ homeHref }: { homeHref: string }) {
  const { t } = useTranslation("plugins");
  return (
    <PageMessage
      message={
        <p role="status" className={TEXT}>
          {t("chatCardPageUnavailable")}
        </p>
      }
      actions={
        <Button asChild variant="outline">
          <Link href={homeHref}>{t("chatCardBackHome")}</Link>
        </Button>
      }
    />
  );
}

function PageRemoved({
  id,
  canUndo,
  disabled,
  homeHref,
}: {
  id: string;
  canUndo: boolean;
  disabled: boolean;
  homeHref: string;
}) {
  const { t } = useTranslation("plugins");
  return (
    <PageMessage
      message={
        <p role="status" className={TEXT}>
          {t("chatCardPageRemoved")}
        </p>
      }
      actions={
        <>
          {canUndo ? (
            <Button
              type="button"
              variant="outline"
              disabled={disabled}
              onClick={() => void undoChatCard(id)}
            >
              {t("chatCardUndo")}
            </Button>
          ) : null}
          <Button asChild variant="outline">
            <Link href={homeHref}>{t("chatCardBackHome")}</Link>
          </Button>
        </>
      }
    />
  );
}

function PageMessage({ message, actions }: { message: ReactNode; actions: ReactNode }) {
  return (
    <div
      data-testid="chat-card-page-message"
      className="flex min-h-0 flex-1 flex-col items-center justify-center gap-4 text-center"
    >
      {message}
      <div
        data-testid="chat-card-page-message-actions"
        className="flex items-center justify-center gap-3"
      >
        {actions}
      </div>
    </div>
  );
}

export function ChatCardPage({ id }: { id: string }) {
  const { t } = useTranslation("plugins");
  const router = useRouter();
  const searchParams = useSearchParams();
  const { isMobile } = useResponsiveBreakpoint();
  const snapshot = useChatCard();
  const workspaces = useAppStore((state) => state.workspaces);
  const officeEnabled = useAppStore((state) => state.features.office);
  const startupPage = useAppStore((state) => state.userSettings.startupPage);
  const sidebarLayouts = useAppStore((state) => state.userSettings.sidebarLayoutsByWorkspace);
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId ?? null);
  const activeAccountId = useAppStore((state) => state.auth.user?.id ?? "");
  const activeWorkspace = workspaces.items.find((workspace) => workspace.id === activeWorkspaceId);
  const homeHref = workspaceHomeFallbackHref(activeWorkspace, startupPage, officeEnabled);
  const automaticStart = searchParams.get("workspaceStart") === "1";
  const automaticStartState = automaticStart
    ? resolveChatCardPageStart(snapshot, id, {
        account: activeAccountId,
        workspaceId: activeWorkspaceId,
      })
    : "available";
  const isStartPage = Boolean(
    activeWorkspaceId && sidebarLayouts?.[activeWorkspaceId]?.start_page_id === id,
  );
  const model = buildPageModel(
    snapshot,
    id,
    activeWorkspaceId,
    activeAccountId,
    t("chatCardPageTitle"),
  );
  useEffect(() => {
    if (automaticStart && automaticStartState === "unavailable") router.replace(homeHref);
  }, [automaticStart, automaticStartState, homeHref, router]);
  let pageBody: ReactNode;
  if (automaticStartState === "unavailable") pageBody = null;
  else if (automaticStartState === "loading") {
    pageBody = (
      <div role="status" className="sr-only">
        {t("common:loading")}
      </div>
    );
  } else pageBody = <PageBody id={id} unavailable={model.unavailable} homeHref={homeHref} />;
  return (
    <PageShell
      title={model.title}
      backHref={homeHref}
      backLabel={t("chatCardBackHome")}
      actions={
        <PageFrameActions id={id} model={model} isStartPage={isStartPage} touch={isMobile} />
      }
      contentClassName="flex flex-col p-4"
      contentTestId="chat-card-page-content"
    >
      <div
        data-testid="chat-card-page-frame"
        className={[
          "mx-auto flex min-h-0 w-full flex-1 flex-col [&_[data-testid='tasks-frame-scroll']]:max-h-none [&_[data-testid='tasks-frame-scroll']]:overflow-visible",
          model.fullWidth ? "max-w-none" : "max-w-2xl",
        ].join(" ")}
      >
        <PluginActionSurfaceProvider
          value={{ surface: "composer", presentation: isMobile ? "mobile" : "desktop" }}
        >
          {pageBody}
        </PluginActionSurfaceProvider>
      </div>
    </PageShell>
  );
}

type PageModel = {
  entry?: ChatCardSnapshot;
  unavailable: boolean;
  isPage: boolean;
  title: string;
  fullWidth: boolean;
};

function buildPageModel(
  snapshot: ChatCardSnapshot,
  id: string,
  activeWorkspaceId: string | null,
  activeAccountId: string,
  fallbackTitle: string,
): PageModel {
  const entry = snapshot.cards?.find((card) => card.id === id);
  const serverEntry = normalizeCardEntries(snapshot.state).find((card) => card.id === id);
  const unavailable = isPageUnavailable(snapshot, activeWorkspaceId, activeAccountId);
  return {
    entry,
    unavailable,
    isPage: canOpenPage(entry, unavailable),
    title: pageTitle(entry, unavailable, fallbackTitle),
    fullWidth: cardReadsTasks(entry?.card?.data ?? serverEntry?.pending?.target.data),
  };
}

function isPageUnavailable(
  snapshot: ChatCardSnapshot,
  activeWorkspaceId: string | null,
  activeAccountId: string,
): boolean {
  return (
    !activeWorkspaceId ||
    (snapshot.workspaceId !== null && snapshot.workspaceId !== activeWorkspaceId) ||
    (snapshot.accountId != null && snapshot.accountId !== activeAccountId)
  );
}

function canOpenPage(entry: ChatCardSnapshot | undefined, unavailable: boolean): boolean {
  return !unavailable && Boolean(entry?.page && entry.phase !== "removed");
}

function pageTitle(
  entry: ChatCardSnapshot | undefined,
  unavailable: boolean,
  fallbackTitle: string,
): string {
  if (unavailable) return fallbackTitle;
  return entry?.title ?? entry?.card?.title ?? fallbackTitle;
}

function PageFrameActions({
  id,
  model,
  isStartPage,
  touch,
}: {
  id: string;
  model: PageModel;
  isStartPage: boolean;
  touch: boolean;
}) {
  if (!model.isPage || !model.entry) return null;
  const entry = model.entry;
  return (
    <PageActions
      id={id}
      canUndo={entry.canUndo}
      disabled={entry.phase === "offline" || entry.removing || entry.undoing || entry.answering}
      refresh={entry.refresh}
      originChat={getCardOriginChat(entry)}
      touch={touch}
      isStartPage={isStartPage}
      homeHidden={Boolean(entry.homeHidden)}
    />
  );
}
