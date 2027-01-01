"use client";

import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconArrowLeft, IconDots } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { cn } from "@kandev/ui/utils";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import Link from "@/components/routing/app-link";
import { PluginActionSurfaceProvider } from "./plugin-action-surface";
import { ChatCardErrorBoundary } from "./chat-card-error-boundary";
import { ChatCardExpand } from "./chat-card-expand";
import { ChatCardRefreshFooter } from "./chat-card-refresh-footer";
import { useTouchTargets } from "./use-touch-targets";

export type ChatCardPanelVariant = "desktop" | "phone" | "phone-full";

export type ChatCardPanelProps = {
  snapshot: ChatCardSnapshot;
  onUndo: () => void;
  onRemove: () => void;
  onSetPage: (page: boolean) => void;
  onRetry: () => void;
  onAllow: () => void;
  onDecline: () => void;
  onBackToChat?: () => void;
  onBack?: () => void;
  variant?: ChatCardPanelVariant;
};

const TEXT = "text-sm text-muted-foreground";

function canShowMenu(snapshot: ChatCardSnapshot): boolean {
  return Boolean(snapshot.card || snapshot.pending);
}

function CardPageMenuItems({
  snapshot,
  touch,
  onSetPage,
}: Pick<ChatCardPanelProps, "snapshot" | "onSetPage"> & { touch: boolean }) {
  const { t } = useTranslation("plugins");
  const itemClass = touch ? "min-h-11" : "min-h-8";
  const pageId = snapshot.id ?? snapshot.card?.id;
  const disabled =
    snapshot.phase === "offline" || snapshot.removing || snapshot.undoing || snapshot.answering;
  const items: ReactNode[] = [];

  if (snapshot.page && pageId) {
    if (disabled) {
      items.push(
        <DropdownMenuItem key="open-page" className={itemClass} disabled>
          {t("chatCardOpenPage")}
        </DropdownMenuItem>,
      );
    } else {
      items.push(
        <DropdownMenuItem key="open-page" asChild className={itemClass}>
          <Link href={`/pages/${encodeURIComponent(pageId)}`}>{t("chatCardOpenPage")}</Link>
        </DropdownMenuItem>,
      );
    }
  }
  if (!snapshot.page && snapshot.card) {
    items.push(
      <DropdownMenuItem
        key="open-as-page"
        className={itemClass}
        disabled={disabled}
        onSelect={() => onSetPage(true)}
      >
        {t("chatCardOpenAsPage")}
      </DropdownMenuItem>,
    );
  }
  if (snapshot.page) {
    items.push(
      <DropdownMenuItem
        key="remove-page"
        variant="destructive"
        className={itemClass}
        disabled={disabled}
        onSelect={() => onSetPage(false)}
      >
        {t("chatCardRemovePage")}
      </DropdownMenuItem>,
    );
  }
  return items;
}

function CardActionsMenu({
  snapshot,
  touch,
  onUndo,
  onRemove,
  onSetPage,
}: {
  snapshot: ChatCardSnapshot;
  touch: boolean;
  onUndo: () => void;
  onRemove: () => void;
  onSetPage: (page: boolean) => void;
}) {
  const { t } = useTranslation("plugins");
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const contentRef = useRef<HTMLDivElement | null>(null);
  const focusIsInsideRef = useRef(false);
  const previousPhase = useRef(snapshot.phase);
  const wasOpen = useRef(false);
  const [menu, setMenu] = useState({ phase: snapshot.phase, open: false });
  if (menu.phase !== snapshot.phase) setMenu({ phase: snapshot.phase, open: false });
  const open = menu.phase === snapshot.phase && menu.open;

  const updateFocusOwnership = (target: EventTarget | null) => {
    const node = target instanceof Node ? target : null;
    focusIsInsideRef.current = Boolean(
      node && (triggerRef.current?.contains(node) || contentRef.current?.contains(node)),
    );
  };

  useLayoutEffect(() => {
    if (previousPhase.current !== snapshot.phase && wasOpen.current && focusIsInsideRef.current) {
      triggerRef.current?.focus({ preventScroll: true });
    }
    previousPhase.current = snapshot.phase;
    wasOpen.current = open;
  }, [open, snapshot.phase]);
  if (!canShowMenu(snapshot)) return null;
  const itemClass = touch ? "min-h-11" : "min-h-8";
  return (
    <DropdownMenu
      open={open}
      onOpenChange={(nextOpen) => setMenu({ phase: snapshot.phase, open: nextOpen })}
      modal={touch ? undefined : false}
    >
      <DropdownMenuTrigger asChild>
        <Button
          ref={triggerRef}
          type="button"
          variant="ghost"
          size="icon"
          aria-label={t("chatCardMenu")}
          className="size-8 shrink-0 text-muted-foreground"
          onFocus={() => {
            focusIsInsideRef.current = true;
          }}
          onBlur={(event) => updateFocusOwnership(event.relatedTarget)}
        >
          <IconDots className="h-4 w-4" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        ref={contentRef}
        align="end"
        className="w-40"
        onFocusCapture={() => {
          focusIsInsideRef.current = true;
        }}
        onBlurCapture={(event) => updateFocusOwnership(event.relatedTarget)}
      >
        {snapshot.canUndo ? (
          <DropdownMenuItem
            className={itemClass}
            disabled={snapshot.undoing || snapshot.removing || snapshot.answering}
            onSelect={() => onUndo()}
          >
            {t("chatCardUndo")}
          </DropdownMenuItem>
        ) : null}
        <CardPageMenuItems snapshot={snapshot} touch={touch} onSetPage={onSetPage} />
        <DropdownMenuItem
          variant="destructive"
          className={itemClass}
          disabled={
            snapshot.phase === "offline" ||
            snapshot.removing ||
            snapshot.undoing ||
            snapshot.answering
          }
          onSelect={() => onRemove()}
        >
          {t("chatCardRemove")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function FailedText({ onRetry }: { onRetry: () => void }) {
  const { t } = useTranslation("plugins");
  return (
    <div className="flex flex-col items-start gap-3">
      <p role="alert" className={TEXT}>
        {t("chatCardFailed")}
      </p>
      <Button type="button" variant="outline" onClick={onRetry}>
        {t("chatCardTryAgain")}
      </Button>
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
}: {
  snapshot: Pick<ChatCardSnapshot, "answering" | "undoing" | "removing" | "pending">;
  onAllow: () => void;
  onDecline: () => void;
}) {
  const { t } = useTranslation("plugins");
  const touchTargets = useTouchTargets();
  const abilities = new Set(snapshot.pending?.target.data?.split(/\s+/).filter(Boolean) ?? []);
  const permissions = [
    abilities.has("tasks") ? t("chatCardPermissionTasks") : null,
    abilities.has("tasks.write") ? t("chatCardPermissionTasksWrite") : null,
  ].filter((permission): permission is string => permission !== null);
  return (
    <div className="flex flex-col items-start gap-3">
      {permissions.length > 0 ? (
        <div className="flex flex-col gap-1">
          <p className={TEXT}>{t("chatCardCanDoTitle")}</p>
          <ul className="list-disc space-y-1 pl-5 text-sm text-muted-foreground">
            {permissions.map((permission) => (
              <li key={permission}>{permission}</li>
            ))}
          </ul>
        </div>
      ) : (
        <p className={TEXT}>{t("chatCardApprovalText")}</p>
      )}
      <div className="flex flex-wrap items-center gap-2">
        <Button
          type="button"
          disabled={snapshot.answering || snapshot.undoing || snapshot.removing}
          className={touchTargets ? "min-h-11" : undefined}
          onClick={onAllow}
        >
          {t("chatCardAllow")}
        </Button>
        <Button
          type="button"
          variant="outline"
          disabled={snapshot.answering || snapshot.undoing || snapshot.removing}
          className={touchTargets ? "min-h-11" : undefined}
          onClick={onDecline}
        >
          {t("chatCardNotNow")}
        </Button>
      </div>
    </div>
  );
}

export type ChatCardPanelBodyProps = {
  snapshot: ChatCardSnapshot;
  onRetry: () => void;
  onAllow: () => void;
  onDecline: () => void;
};

export function PanelBody({
  snapshot,
  onRetry,
  onAllow,
  onDecline,
}: ChatCardPanelBodyProps): ReactNode {
  const { t } = useTranslation("plugins");
  switch (snapshot.phase) {
    case "approval":
      return <ApprovalState snapshot={snapshot} onAllow={onAllow} onDecline={onDecline} />;
    case "live": {
      const Component = snapshot.component;
      if (!Component) return null;
      return (
        <div className="min-w-0 [&_[data-slot='surface-action']]:px-0">
          <ChatCardErrorBoundary
            resetKey={snapshot.card?.digest ?? "card"}
            fallback={(reset) => (
              <FailedText
                onRetry={() => {
                  reset();
                  onRetry();
                }}
              />
            )}
          >
            <Component />
          </ChatCardErrorBoundary>
          <ChatCardRefreshFooter id={snapshot.id} refresh={snapshot.refresh} offline={false} />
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
        <>
          <ShortState
            text={t("chatCardOffline")}
            role="status"
            action={{ label: t("chatCardRetry"), onClick: onRetry }}
          />
          <ChatCardRefreshFooter id={snapshot.id} refresh={snapshot.refresh} offline />
        </>
      );
    case "failed":
      return <FailedText onRetry={onRetry} />;
    default:
      return null;
  }
}

function panelTitle(snapshot: ChatCardSnapshot): string | null {
  return snapshot.title;
}

function PanelHeaderActions({
  snapshot,
  variant,
  onUndo,
  onRemove,
  onSetPage,
  onRetry,
}: {
  snapshot: ChatCardSnapshot;
  variant: ChatCardPanelVariant;
  onUndo: () => void;
  onRemove: () => void;
  onSetPage: (page: boolean) => void;
  onRetry: () => void;
}) {
  return (
    <div className="flex shrink-0 items-center gap-1">
      {variant === "desktop" ? <ChatCardExpand snapshot={snapshot} onRetry={onRetry} /> : null}
      <CardActionsMenu
        snapshot={snapshot}
        touch={variant !== "desktop"}
        onUndo={onUndo}
        onRemove={onRemove}
        onSetPage={onSetPage}
      />
    </div>
  );
}

function RemovedRow({
  snapshot,
  onUndo,
  onBackToChat,
  onRetry,
  onFocusChange,
}: {
  snapshot: ChatCardSnapshot;
  onUndo: () => void;
  onBackToChat?: () => void;
  onRetry: () => void;
  onFocusChange: (focused: boolean) => void;
}) {
  const { t } = useTranslation("plugins");
  return (
    <Card
      data-testid="chat-card-panel"
      data-variant="removed"
      role="region"
      aria-label={t("chatCardLabel")}
      className="w-full min-w-0"
    >
      <CardContent className="flex min-h-8 flex-row items-center justify-between gap-3">
        <p role="status" className={TEXT}>
          {t("chatCardRemoved")}
        </p>
        {snapshot.canUndo ? (
          <Button
            type="button"
            variant="outline"
            disabled={snapshot.undoing || snapshot.removing || snapshot.answering}
            onFocus={() => onFocusChange(true)}
            onBlur={(event) => {
              const target = event.relatedTarget;
              if (target instanceof Node && !event.currentTarget.contains(target)) {
                onFocusChange(false);
              }
            }}
            onClick={onUndo}
          >
            {t("chatCardUndo")}
          </Button>
        ) : (
          <Button type="button" variant="outline" onClick={onBackToChat ?? onRetry}>
            {t("chatCardBackToChat")}
          </Button>
        )}
      </CardContent>
    </Card>
  );
}

function PhoneFullPanel({
  snapshot,
  title,
  onUndo,
  onRemove,
  onSetPage,
  onRetry,
  onAllow,
  onDecline,
  onBack,
}: Omit<ChatCardPanelProps, "variant" | "onBackToChat"> & { title: string | null }) {
  const { t } = useTranslation("plugins");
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
        <CardActionsMenu
          snapshot={snapshot}
          touch
          onUndo={onUndo}
          onRemove={onRemove}
          onSetPage={onSetPage}
        />
      </div>
      <div className="flex min-w-0 flex-col gap-3">
        <PluginActionSurfaceProvider value={{ surface: "composer", presentation: "mobile" }}>
          <PanelBody
            snapshot={snapshot}
            onRetry={onRetry}
            onAllow={onAllow}
            onDecline={onDecline}
          />
        </PluginActionSurfaceProvider>
      </div>
    </div>
  );
}

function useRemovedRowFocus(snapshot: ChatCardSnapshot) {
  const panelRef = useRef<HTMLDivElement | null>(null);
  const removedRowHadFocus = useRef(false);
  const previousPhase = useRef(snapshot.phase);
  useLayoutEffect(() => {
    if (previousPhase.current === "removed" && snapshot.phase !== "removed") {
      const panel = panelRef.current;
      const activeElement = document.activeElement;
      const focusIsAvailable =
        activeElement === null ||
        activeElement === document.body ||
        Boolean(panel?.contains(activeElement));
      if (removedRowHadFocus.current && focusIsAvailable) {
        panel?.focus({ preventScroll: true });
      }
      removedRowHadFocus.current = false;
    }
    previousPhase.current = snapshot.phase;
  }, [snapshot.phase]);
  return {
    panelRef,
    onRemovedRowFocusChange: (focused: boolean) => {
      removedRowHadFocus.current = focused;
    },
  };
}

export function ChatCardPanel({
  snapshot,
  onUndo,
  onRemove,
  onSetPage,
  onRetry,
  onAllow,
  onDecline,
  onBackToChat,
  onBack,
  variant = "desktop",
}: ChatCardPanelProps) {
  const { t } = useTranslation("plugins");
  const { panelRef, onRemovedRowFocusChange } = useRemovedRowFocus(snapshot);
  const touch = variant !== "desktop";
  const title = panelTitle(snapshot);
  if (snapshot.phase === "removed") {
    return (
      <RemovedRow
        snapshot={snapshot}
        onUndo={onUndo}
        onBackToChat={onBackToChat}
        onRetry={onRetry}
        onFocusChange={onRemovedRowFocusChange}
      />
    );
  }
  if (variant === "phone-full") {
    return (
      <PhoneFullPanel
        snapshot={snapshot}
        title={title}
        onUndo={onUndo}
        onRemove={onRemove}
        onSetPage={onSetPage}
        onRetry={onRetry}
        onAllow={onAllow}
        onDecline={onDecline}
        onBack={onBack}
      />
    );
  }
  const showMenu = canShowMenu(snapshot);
  const showHeader = Boolean(title) || showMenu;
  return (
    <Card
      ref={panelRef}
      data-testid="chat-card-panel"
      data-variant={variant}
      role="region"
      aria-label={t("chatCardLabel")}
      tabIndex={-1}
      className="w-full min-w-0 outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      {showHeader ? (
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
            onRemove={onRemove}
            onSetPage={onSetPage}
            onRetry={onRetry}
          />
        </CardHeader>
      ) : null}
      <CardContent className={cn("flex min-w-0 flex-col gap-3", !showHeader && "pt-0")}>
        <PluginActionSurfaceProvider
          value={{ surface: "composer", presentation: touch ? "mobile" : "desktop" }}
        >
          <PanelBody
            snapshot={snapshot}
            onRetry={onRetry}
            onAllow={onAllow}
            onDecline={onDecline}
          />
        </PluginActionSurfaceProvider>
      </CardContent>
    </Card>
  );
}
