"use client";

import type { ReactNode } from "react";
import { IconDots } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { PageShell } from "@/components/page-shell";
import Link from "@/components/routing/app-link";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  allowChatCard,
  declineChatCard,
  retryChatCard,
  setChatCardPage,
  type ChatCardSnapshot,
  undoChatCard,
  useChatCard,
} from "@/lib/plugins/chat-card";
import { normalizeCardEntries } from "@/lib/plugins/chat-card-types";
import { PanelBody } from "./chat-card-panel";
import { PluginActionSurfaceProvider } from "./plugin-action-surface";

const TEXT = "text-sm text-muted-foreground";

function PageActions({
  id,
  canUndo,
  disabled,
}: {
  id: string;
  canUndo: boolean;
  disabled: boolean;
}) {
  const { t } = useTranslation("plugins");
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
  isMobile,
}: {
  id: string;
  unavailable: boolean;
  isMobile: boolean;
}) {
  const snapshot = useChatCard();
  const entry = snapshot.cards?.find((card) => card.id === id);
  const serverEntry = normalizeCardEntries(snapshot.state).find((card) => card.id === id);
  if (pageNotAvailable(snapshot, entry, unavailable)) return <PageUnavailable />;
  if (!snapshot.state) {
    return (
      <PanelBody
        snapshot={{ ...snapshot, phase: snapshot.loadFailed ? "offline" : "loading" }}
        onRetry={() => retryChatCard(id)}
        onAllow={() => void allowChatCard(id)}
        onDecline={() => void declineChatCard(id)}
        touch={isMobile}
      />
    );
  }
  if (entry?.pageRemoved) {
    return (
      <PageRemoved
        id={id}
        canUndo={serverEntry?.canUndo === true}
        disabled={entry.phase === "offline" || entry.removing || entry.undoing || entry.answering}
      />
    );
  }
  if (!entry || !hasVisiblePage(entry, serverEntry)) return <PageUnavailable />;
  return (
    <PanelBody
      snapshot={entry}
      onRetry={() => retryChatCard(id)}
      onAllow={() => void allowChatCard(id)}
      onDecline={() => void declineChatCard(id)}
      touch={isMobile}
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

function PageUnavailable() {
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
          <Link href="/">{t("chatCardBackHome")}</Link>
        </Button>
      }
    />
  );
}

function PageRemoved({
  id,
  canUndo,
  disabled,
}: {
  id: string;
  canUndo: boolean;
  disabled: boolean;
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
            <Link href="/">{t("chatCardBackHome")}</Link>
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
  const { isMobile } = useResponsiveBreakpoint();
  const snapshot = useChatCard();
  const activeWorkspaceId = useAppStore((state) => state.workspaces.activeId ?? null);
  const activeAccountId = useAppStore((state) => state.auth.user?.id ?? "");
  const model = buildPageModel(
    snapshot,
    id,
    activeWorkspaceId,
    activeAccountId,
    t("chatCardPageTitle"),
  );
  return (
    <PageShell
      title={model.title}
      backHref="/"
      backLabel={t("chatCardBackHome")}
      actions={<PageFrameActions id={id} model={model} />}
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
          <PageBody id={id} unavailable={model.unavailable} isMobile={isMobile} />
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
    fullWidth: (entry?.card?.data ?? serverEntry?.pending?.target.data) === "tasks",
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

function PageFrameActions({ id, model }: { id: string; model: PageModel }) {
  if (!model.isPage || !model.entry) return null;
  const entry = model.entry;
  return (
    <PageActions
      id={id}
      canUndo={entry.canUndo}
      disabled={entry.phase === "offline" || entry.removing || entry.undoing || entry.answering}
    />
  );
}
