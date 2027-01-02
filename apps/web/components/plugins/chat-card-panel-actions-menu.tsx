"use client";

import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { IconDots } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import type { ChatCardSnapshot } from "@/lib/plugins/chat-card";
import { getCardOriginChat } from "@/lib/plugins/chat-card-origin";
import { OpenChatMenuItem } from "./chat-card-open-chat-menu-item";
import { ChatCardRefreshMenuItems } from "./chat-card-refresh-menu-items";

export function canShowMenu(snapshot: ChatCardSnapshot): boolean {
  return Boolean(snapshot.card || snapshot.pending);
}

function cardActionsDisabled(snapshot: ChatCardSnapshot): boolean {
  return (
    snapshot.phase === "offline" || snapshot.removing || snapshot.undoing || snapshot.answering
  );
}

function CardPageMenuItems({
  snapshot,
  touch,
  onSetPage,
  onSetHomeHidden,
}: {
  snapshot: ChatCardSnapshot;
  touch: boolean;
  onSetPage: (page: boolean) => void;
  onSetHomeHidden?: (hidden: boolean) => void;
}) {
  const { t } = useTranslation("plugins");
  const itemClass = touch ? "min-h-11" : "min-h-8";
  const pageId = snapshot.id ?? snapshot.card?.id;
  const disabled = cardActionsDisabled(snapshot);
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
  if (snapshot.page && snapshot.card && onSetHomeHidden) {
    items.push(
      <DropdownMenuItem
        key="hide-from-home"
        className={itemClass}
        disabled={disabled}
        onSelect={() => onSetHomeHidden(true)}
      >
        {t("chatCardHideFromHome")}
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

function CardMenuItems({
  snapshot,
  touch,
  onUndo,
  onRemove,
  onSetPage,
  onSetHomeHidden,
  canMoveUp,
  canMoveDown,
  onMoveUp,
  onMoveDown,
}: {
  snapshot: ChatCardSnapshot;
  touch: boolean;
  onUndo: () => void;
  onRemove: () => void;
  onSetPage: (page: boolean) => void;
  onSetHomeHidden?: (hidden: boolean) => void;
  canMoveUp?: boolean;
  canMoveDown?: boolean;
  onMoveUp?: () => void;
  onMoveDown?: () => void;
}) {
  const { t } = useTranslation("plugins");
  const itemClass = touch ? "min-h-11" : "min-h-8";
  const disabled = cardActionsDisabled(snapshot);
  const originChat = getCardOriginChat(snapshot);
  const showMove = Boolean(onMoveUp || onMoveDown);
  return (
    <>
      <OpenChatMenuItem originChat={originChat} disabled={disabled} className={itemClass} />
      {snapshot.canUndo ? (
        <DropdownMenuItem
          className={itemClass}
          disabled={snapshot.undoing || snapshot.removing || snapshot.answering}
          onSelect={() => onUndo()}
        >
          {t("chatCardUndo")}
        </DropdownMenuItem>
      ) : null}
      {showMove && onMoveUp ? (
        <DropdownMenuItem
          className={itemClass}
          disabled={disabled || !canMoveUp}
          onSelect={() => onMoveUp()}
        >
          {t("chatCardMoveUp")}
        </DropdownMenuItem>
      ) : null}
      {showMove && onMoveDown ? (
        <DropdownMenuItem
          className={itemClass}
          disabled={disabled || !canMoveDown}
          onSelect={() => onMoveDown()}
        >
          {t("chatCardMoveDown")}
        </DropdownMenuItem>
      ) : null}
      <CardPageMenuItems
        snapshot={snapshot}
        touch={touch}
        onSetPage={onSetPage}
        onSetHomeHidden={onSetHomeHidden}
      />
      <ChatCardRefreshMenuItems
        id={snapshot.id}
        refresh={snapshot.refresh}
        disabled={disabled}
        touch={touch}
      />
      {snapshot.page && !(snapshot.id && snapshot.refresh) ? <DropdownMenuSeparator /> : null}
      <DropdownMenuItem
        variant="destructive"
        className={itemClass}
        disabled={disabled}
        onSelect={() => onRemove()}
      >
        {t("chatCardRemove")}
      </DropdownMenuItem>
    </>
  );
}

export function CardActionsMenu({
  snapshot,
  touch,
  onUndo,
  onRemove,
  onSetPage,
  onSetHomeHidden,
  canMoveUp,
  canMoveDown,
  onMoveUp,
  onMoveDown,
}: {
  snapshot: ChatCardSnapshot;
  touch: boolean;
  onUndo: () => void;
  onRemove: () => void;
  onSetPage: (page: boolean) => void;
  onSetHomeHidden?: (hidden: boolean) => void;
  canMoveUp?: boolean;
  canMoveDown?: boolean;
  onMoveUp?: () => void;
  onMoveDown?: () => void;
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
        <CardMenuItems
          snapshot={snapshot}
          touch={touch}
          onUndo={onUndo}
          onRemove={onRemove}
          onSetPage={onSetPage}
          onSetHomeHidden={onSetHomeHidden}
          canMoveUp={canMoveUp}
          canMoveDown={canMoveDown}
          onMoveUp={onMoveUp}
          onMoveDown={onMoveDown}
        />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
