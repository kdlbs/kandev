"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { cn } from "@kandev/ui/utils";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { PluginActionSurfaceProvider } from "./plugin-action-surface";
import { ChatCardErrorBoundary } from "./chat-card-error-boundary";

export type ChatCardPanelVariant = "desktop" | "phone" | "phone-full";

export type ChatCardPanelProps = {
  snapshot: ChatCardSnapshot;
  onUndo: () => void;
  onRetry: () => void;
  onBackToChat?: () => void;
  onBack?: () => void;
  variant?: ChatCardPanelVariant;
};

const TOUCH_BUTTON = "min-h-11 md:min-h-6 shrink-0";
const TEXT = "text-sm text-muted-foreground";

function UndoButton({
  snapshot,
  onUndo,
  touch = false,
}: {
  snapshot: ChatCardSnapshot;
  onUndo: () => void;
  touch?: boolean;
}) {
  const { t } = useTranslation("plugins");
  if (!snapshot.canUndo) return null;
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      disabled={snapshot.undoing}
      onClick={onUndo}
      className={cn("shrink-0", touch && TOUCH_BUTTON)}
    >
      {t("chatCardUndo")}
    </Button>
  );
}

function FailedText({
  canUndo,
  onRetry,
  touch,
}: {
  canUndo: boolean;
  onRetry: () => void;
  touch: boolean;
}) {
  const { t } = useTranslation("plugins");
  return (
    <div className="flex flex-col items-start gap-3">
      <p role="alert" className={TEXT}>
        {t("chatCardFailed")}
      </p>
      {!canUndo ? (
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={onRetry}
          className={cn(touch && TOUCH_BUTTON)}
        >
          {t("chatCardTryAgain")}
        </Button>
      ) : null}
    </div>
  );
}

function ActionRow({
  label,
  onClick,
  touch,
}: {
  label: string;
  onClick: () => void;
  touch: boolean;
}) {
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      onClick={onClick}
      className={cn(touch && TOUCH_BUTTON)}
    >
      {label}
    </Button>
  );
}

function ShortState({
  text,
  action,
  touch,
  role,
}: {
  text: string;
  action?: { label: string; onClick: () => void };
  touch: boolean;
  role?: "status" | "alert";
}) {
  return (
    <div className="flex flex-col items-start gap-3">
      <p role={role} className={TEXT}>
        {text}
      </p>
      {action ? <ActionRow label={action.label} onClick={action.onClick} touch={touch} /> : null}
    </div>
  );
}

function PanelBody({
  snapshot,
  onRetry,
  onBackToChat,
  touch,
}: {
  snapshot: ChatCardSnapshot;
  onRetry: () => void;
  onBackToChat?: () => void;
  touch: boolean;
}): ReactNode {
  const { t } = useTranslation("plugins");
  switch (snapshot.phase) {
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
                touch={touch}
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
          touch={touch}
          action={{ label: t("chatCardRetry"), onClick: onRetry }}
        />
      );
    case "offline":
      return (
        <ShortState
          text={t("chatCardOffline")}
          role="status"
          touch={touch}
          action={{ label: t("chatCardRetry"), onClick: onRetry }}
        />
      );
    case "removed":
      return (
        <ShortState
          text={t("chatCardRemoved")}
          role="status"
          touch={touch}
          action={{ label: t("chatCardBackToChat"), onClick: onBackToChat ?? onRetry }}
        />
      );
    case "failed":
      return <FailedText canUndo={snapshot.canUndo} touch={touch} onRetry={onRetry} />;
    default:
      return null;
  }
}

function panelTitle(snapshot: ChatCardSnapshot): string | null {
  return snapshot.title;
}

export function ChatCardPanel({
  snapshot,
  onUndo,
  onRetry,
  onBackToChat,
  onBack,
  variant = "desktop",
}: ChatCardPanelProps) {
  const { t } = useTranslation("plugins");
  const touch = variant !== "desktop";
  const title = panelTitle(snapshot);
  const showUndo = snapshot.canUndo && (snapshot.phase === "live" || snapshot.phase === "failed");
  const header = title || (variant === "phone-full" && onBack);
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
            {variant === "phone-full" && onBack ? (
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={onBack}
                className={cn("shrink-0 px-2", TOUCH_BUTTON)}
              >
                {t("chatCardBack")}
              </Button>
            ) : null}
            {title ? (
              <CardTitle
                className={cn(
                  "min-w-0 truncate font-medium",
                  variant === "phone-full" ? "text-base" : "text-sm",
                )}
              >
                {title}
              </CardTitle>
            ) : null}
          </div>
          {showUndo ? <UndoButton snapshot={snapshot} onUndo={onUndo} touch={touch} /> : null}
        </CardHeader>
      ) : null}
      <CardContent className={cn("flex min-w-0 flex-col gap-3", !header && "pt-0")}>
        <PluginActionSurfaceProvider
          value={{ surface: "composer", presentation: touch ? "mobile" : "desktop" }}
        >
          <PanelBody
            snapshot={snapshot}
            onRetry={onRetry}
            onBackToChat={onBackToChat}
            touch={touch}
          />
        </PluginActionSurfaceProvider>
      </CardContent>
    </Card>
  );
}
