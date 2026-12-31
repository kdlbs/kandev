"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconArrowLeft } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { cn } from "@kandev/ui/utils";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { PluginActionSurfaceProvider } from "./plugin-action-surface";
import { ChatCardErrorBoundary } from "./chat-card-error-boundary";
import { ChatCardExpand } from "./chat-card-expand";

export type ChatCardPanelVariant = "desktop" | "phone" | "phone-full";

export type ChatCardPanelProps = {
  snapshot: ChatCardSnapshot;
  onUndo: () => void;
  onRetry: () => void;
  onAllow: () => void;
  onDecline: () => void;
  onBackToChat?: () => void;
  onBack?: () => void;
  variant?: ChatCardPanelVariant;
};

const TEXT = "text-sm text-muted-foreground";

function UndoButton({ snapshot, onUndo }: { snapshot: ChatCardSnapshot; onUndo: () => void }) {
  const { t } = useTranslation("plugins");
  if (!snapshot.canUndo) return null;
  return (
    <Button
      type="button"
      variant="outline"
      disabled={snapshot.undoing}
      onClick={onUndo}
      className="shrink-0"
    >
      {t("chatCardUndo")}
    </Button>
  );
}

function FailedText({ canUndo, onRetry }: { canUndo: boolean; onRetry: () => void }) {
  const { t } = useTranslation("plugins");
  return (
    <div className="flex flex-col items-start gap-3">
      <p role="alert" className={TEXT}>
        {t("chatCardFailed")}
      </p>
      {!canUndo ? (
        <Button type="button" variant="outline" onClick={onRetry}>
          {t("chatCardTryAgain")}
        </Button>
      ) : null}
    </div>
  );
}

function ActionRow({ label, onClick }: { label: string; onClick: () => void }) {
  return (
    <Button type="button" variant="outline" onClick={onClick}>
      {label}
    </Button>
  );
}

function ShortState({
  text,
  action,
  role,
}: {
  text: string;
  action?: { label: string; onClick: () => void };
  role?: "status" | "alert";
}) {
  return (
    <div className="flex flex-col items-start gap-3">
      <p role={role} className={TEXT}>
        {text}
      </p>
      {action ? <ActionRow label={action.label} onClick={action.onClick} /> : null}
    </div>
  );
}

function ApprovalState({
  snapshot,
  onAllow,
  onDecline,
  touch,
}: {
  snapshot: ChatCardSnapshot;
  onAllow: () => void;
  onDecline: () => void;
  touch: boolean;
}) {
  const { t } = useTranslation("plugins");
  const touchClass = cn(touch && "min-h-11");
  return (
    <div className="flex flex-col items-start gap-3">
      <p className={TEXT}>{t("chatCardApprovalText")}</p>
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          className={touchClass}
          disabled={snapshot.answering}
          onClick={onAllow}
        >
          {t("chatCardAllow")}
        </Button>
        <Button
          type="button"
          variant="outline"
          className={touchClass}
          disabled={snapshot.answering}
          onClick={onDecline}
        >
          {t("chatCardNotNow")}
        </Button>
      </div>
    </div>
  );
}

function PanelBody({
  snapshot,
  onRetry,
  onAllow,
  onDecline,
  onBackToChat,
  touch,
}: {
  snapshot: ChatCardSnapshot;
  onRetry: () => void;
  onAllow: () => void;
  onDecline: () => void;
  onBackToChat?: () => void;
  touch: boolean;
}): ReactNode {
  const { t } = useTranslation("plugins");
  switch (snapshot.phase) {
    case "approval":
      return (
        <ApprovalState snapshot={snapshot} onAllow={onAllow} onDecline={onDecline} touch={touch} />
      );
    case "live": {
      const Component = snapshot.component;
      if (!Component) return null;
      return (
        <div className="min-w-0 [&_[data-slot='surface-action']]:px-0">
          <ChatCardErrorBoundary
            resetKey={snapshot.card?.digest ?? "card"}
            fallback={(reset) => (
              <FailedText
                canUndo={snapshot.canUndo}
                onRetry={() => {
                  reset();
                  onRetry();
                }}
              />
            )}
          >
            <Component />
          </ChatCardErrorBoundary>
        </div>
      );
    }
    case "loading":
      return (
        <p role="status" className={TEXT}>
          {t("chatCardLoading")}
        </p>
      );
    case "applying":
      return (
        <ShortState
          text={t("chatCardApplying")}
          role="status"
          action={{ label: t("chatCardRetry"), onClick: onRetry }}
        />
      );
    case "offline":
      return (
        <ShortState
          text={t("chatCardOffline")}
          role="status"
          action={{ label: t("chatCardRetry"), onClick: onRetry }}
        />
      );
    case "removed":
      return (
        <ShortState
          text={t("chatCardRemoved")}
          role="status"
          action={{ label: t("chatCardBackToChat"), onClick: onBackToChat ?? onRetry }}
        />
      );
    case "failed":
      return <FailedText canUndo={snapshot.canUndo} onRetry={onRetry} />;
    default:
      return null;
  }
}

function panelTitle(snapshot: ChatCardSnapshot): string | null {
  return snapshot.title;
}

function canShowUndo(snapshot: ChatCardSnapshot): boolean {
  return (
    snapshot.phase !== "approval" &&
    snapshot.canUndo &&
    (snapshot.phase === "live" || snapshot.phase === "failed")
  );
}

function PanelHeaderActions({
  snapshot,
  variant,
  onUndo,
  onRetry,
}: {
  snapshot: ChatCardSnapshot;
  variant: ChatCardPanelVariant;
  onUndo: () => void;
  onRetry: () => void;
}) {
  return (
    <div className="flex shrink-0 items-center gap-1">
      {variant === "desktop" ? <ChatCardExpand snapshot={snapshot} onRetry={onRetry} /> : null}
      {canShowUndo(snapshot) ? <UndoButton snapshot={snapshot} onUndo={onUndo} /> : null}
    </div>
  );
}

export function ChatCardPanel({
  snapshot,
  onUndo,
  onRetry,
  onAllow,
  onDecline,
  onBackToChat,
  onBack,
  variant = "desktop",
}: ChatCardPanelProps) {
  const { t } = useTranslation("plugins");
  const touch = variant !== "desktop";
  const title = panelTitle(snapshot);
  const showUndo = canShowUndo(snapshot);
  if (variant === "phone-full") {
    return (
      <div
        data-testid="chat-card-panel"
        data-variant="phone-full"
        role="region"
        aria-label={t("chatCardLabel")}
        className="flex w-full min-w-0 flex-col gap-3 px-4 [&_[data-testid='tasks-frame-scroll']]:max-h-none [&_[data-testid='tasks-frame-scroll']]:overflow-visible"
      >
        <div className="flex min-h-8 items-center gap-2">
          {onBack ? (
            <Button
              type="button"
              variant="ghost"
              size="icon"
              aria-label={t("chatCardBack")}
              onClick={onBack}
              className="shrink-0"
            >
              <IconArrowLeft className="h-4 w-4" aria-hidden="true" />
            </Button>
          ) : null}
          {title ? (
            <CardTitle className="min-w-0 flex-1 truncate text-sm font-medium">{title}</CardTitle>
          ) : (
            <span className="flex-1" />
          )}
          {showUndo ? <UndoButton snapshot={snapshot} onUndo={onUndo} /> : null}
        </div>
        <div className="flex min-w-0 flex-col gap-3">
          <PluginActionSurfaceProvider value={{ surface: "composer", presentation: "mobile" }}>
            <PanelBody
              snapshot={snapshot}
              onRetry={onRetry}
              onAllow={onAllow}
              onDecline={onDecline}
              onBackToChat={onBackToChat}
              touch={touch}
            />
          </PluginActionSurfaceProvider>
        </div>
      </div>
    );
  }
  const header = title;
  return (
    <Card
      data-testid="chat-card-panel"
      data-variant={variant}
      role="region"
      aria-label={t("chatCardLabel")}
      className="w-full min-w-0"
    >
      {header ? (
        <CardHeader className="flex flex-row items-center justify-between gap-3 space-y-0">
          <div className="flex min-w-0 flex-1 items-center gap-2">
            {title ? (
              <CardTitle className="min-w-0 truncate text-sm font-medium">{title}</CardTitle>
            ) : null}
          </div>
          <PanelHeaderActions
            snapshot={snapshot}
            variant={variant}
            onUndo={onUndo}
            onRetry={onRetry}
          />
        </CardHeader>
      ) : null}
      <CardContent className={cn("flex min-w-0 flex-col gap-3", !header && "pt-0")}>
        <PluginActionSurfaceProvider
          value={{ surface: "composer", presentation: touch ? "mobile" : "desktop" }}
        >
          <PanelBody
            snapshot={snapshot}
            onRetry={onRetry}
            onAllow={onAllow}
            onDecline={onDecline}
            onBackToChat={onBackToChat}
            touch={touch}
          />
        </PluginActionSurfaceProvider>
      </CardContent>
    </Card>
  );
}
