"use client";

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
import { ChatCardErrorBoundary } from "./chat-card-error-boundary";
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
  if (unavailable || snapshot.accessRefused || (entry && entry.phase === "removed")) {
    return <PageUnavailable />;
  }
  if (!snapshot.state) return <InitialPageState id={id} failed={snapshot.loadFailed} />;
  if (entry?.pageRemoved) return <PageRemoved id={id} />;
  if (!entry || !hasVisiblePage(entry, serverEntry)) return <PageUnavailable />;
  return <CardBody entry={entry} id={id} isMobile={isMobile} />;
}

function hasVisiblePage(
  entry: NonNullable<ReturnType<typeof useChatCard>["cards"]>[number],
  serverEntry: ReturnType<typeof normalizeCardEntries>[number] | undefined,
): boolean {
  return entry.page === true && Boolean(entry.card || serverEntry?.pending);
}

function InitialPageState({ id, failed }: { id: string; failed: boolean }) {
  const { t } = useTranslation("plugins");
  const retry = () => retryChatCard(id);
  if (failed) {
    return <PageMessage text={t("chatCardOffline")} action={t("chatCardRetry")} onAction={retry} />;
  }
  return (
    <p role="status" className={TEXT}>
      {t("chatCardLoading")}
    </p>
  );
}

function CardBody({
  entry,
  id,
  isMobile,
}: {
  entry: NonNullable<ReturnType<typeof useChatCard>["cards"]>[number];
  id: string;
  isMobile: boolean;
}) {
  const { t } = useTranslation("plugins");
  const retry = () => retryChatCard(id);
  if (entry.pageRemoved) return <PageRemoved id={id} />;
  if (entry.phase === "live" && entry.component) {
    const Component = entry.component;
    return (
      <ChatCardErrorBoundary
        resetKey={entry.card?.digest ?? "card"}
        fallback={(reset) => (
          <PageFailed
            canUndo={entry.canUndo}
            onRetry={() => {
              reset();
              retry();
            }}
          />
        )}
      >
        <Component />
      </ChatCardErrorBoundary>
    );
  }
  if (entry.phase === "approval") {
    return (
      <div className="flex flex-col items-start gap-3">
        <p className={TEXT}>{t("chatCardApprovalText")}</p>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            className={isMobile ? "min-h-11" : "min-h-9"}
            disabled={entry.answering}
            onClick={() => void allowChatCard(id)}
          >
            {t("chatCardAllow")}
          </Button>
          <Button
            type="button"
            variant="outline"
            className={isMobile ? "min-h-11" : "min-h-9"}
            disabled={entry.answering}
            onClick={() => void declineChatCard(id)}
          >
            {t("chatCardNotNow")}
          </Button>
        </div>
      </div>
    );
  }
  if (entry.phase === "loading") {
    return (
      <p role="status" className={TEXT}>
        {t("chatCardLoading")}
      </p>
    );
  }
  if (entry.phase === "failed") {
    return <PageFailed canUndo={entry.canUndo} onRetry={retry} />;
  }
  const text = entry.phase === "applying" ? t("chatCardApplying") : t("chatCardOffline");
  return <PageMessage text={text} action={t("chatCardRetry")} onAction={retry} />;
}

function PageMessage({
  text,
  action,
  onAction,
}: {
  text: string;
  action: string;
  onAction: () => void;
}) {
  return (
    <div className="flex flex-col items-start gap-3">
      <p role="status" className={TEXT}>
        {text}
      </p>
      <Button type="button" variant="outline" className="min-h-11 md:min-h-9" onClick={onAction}>
        {action}
      </Button>
    </div>
  );
}

function PageFailed({ canUndo, onRetry }: { canUndo: boolean; onRetry: () => void }) {
  const { t } = useTranslation("plugins");
  return (
    <div className="flex flex-col items-start gap-3">
      <p role="alert" className={TEXT}>
        {t("chatCardFailed")}
      </p>
      {!canUndo ? (
        <Button type="button" variant="outline" className="min-h-11 md:min-h-9" onClick={onRetry}>
          {t("chatCardTryAgain")}
        </Button>
      ) : null}
    </div>
  );
}

function PageUnavailable() {
  const { t } = useTranslation("plugins");
  const { t: sidebarT } = useTranslation("sidebar");
  return (
    <div className="flex flex-col items-start gap-3">
      <p role="status" className={TEXT}>
        {t("chatCardPageUnavailable")}
      </p>
      <Button asChild variant="outline">
        <Link href="/">{t("chatCardBackHome", { defaultValue: sidebarT("home") })}</Link>
      </Button>
    </div>
  );
}

function PageRemoved({ id }: { id: string }) {
  const { t } = useTranslation("plugins");
  const { t: sidebarT } = useTranslation("sidebar");
  const entry = useChatCard().cards?.find((card) => card.id === id);
  return (
    <div className="flex flex-wrap items-center gap-2">
      <p role="status" className={`${TEXT} mr-2`}>
        {t("chatCardPageRemoved")}
      </p>
      <Button
        type="button"
        variant="outline"
        className="min-h-11 md:min-h-9"
        disabled={entry?.undoing || entry?.removing}
        onClick={() => void undoChatCard(id)}
      >
        {t("chatCardUndo")}
      </Button>
      <Button asChild variant="outline">
        <Link href="/">{t("chatCardBackHome", { defaultValue: sidebarT("home") })}</Link>
      </Button>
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
    t("chatCardLabel"),
  );
  return (
    <PageShell
      title={model.title}
      backHref="/"
      backLabel={t("chatCardBackHome")}
      actions={<PageFrameActions id={id} model={model} />}
      contentClassName="p-4"
    >
      <div
        className={[
          "mx-auto w-full [&_[data-testid='tasks-frame-scroll']]:max-h-none [&_[data-testid='tasks-frame-scroll']]:overflow-visible",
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
      disabled={entry.phase === "offline" || entry.removing || entry.undoing}
    />
  );
}
