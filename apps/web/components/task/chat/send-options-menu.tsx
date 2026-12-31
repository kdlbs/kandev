"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type KeyboardEvent as ReactKeyboardEvent,
  type ReactNode,
} from "react";
import { IconClock, IconSend } from "@tabler/icons-react";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";
import { useHoverPopover } from "@/components/integrations/use-hover-popover";
import { KeyboardShortcutKbd } from "@/components/keyboard-shortcut-tooltip";
import { useAppStore } from "@/components/state-provider";
import { useWorkflowMoveLongPress } from "@/components/task/workflow-move-proceed-button";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import type { KeyboardShortcut } from "@/lib/keyboard/constants";
import { getShortcut, isUnboundShortcut } from "@/lib/keyboard/shortcut-overrides";

export type SendNowOption = {
  onSendNow: () => void;
};

function sameShortcut(left: KeyboardShortcut, right: KeyboardShortcut): boolean {
  if (left.key.toLowerCase() !== right.key.toLowerCase()) return false;
  return ["ctrl", "cmd", "ctrlOrCmd", "alt", "shift"].every(
    (modifier) =>
      Boolean(left.modifiers?.[modifier as keyof NonNullable<KeyboardShortcut["modifiers"]>]) ===
      Boolean(right.modifiers?.[modifier as keyof NonNullable<KeyboardShortcut["modifiers"]>]),
  );
}

/** Keeps the draft focused while the menu only hovers above it, and gives focus back
 *  when the menu took it. */
function useMenuFocus() {
  const takesFocus = useRef(false);
  const returnTo = useRef<HTMLElement | null>(null);
  const restore = useCallback(() => returnTo.current?.focus({ preventScroll: true }), []);
  const onOpenAutoFocus = useCallback((event: Event) => {
    returnTo.current = document.activeElement as HTMLElement | null;
    if (!takesFocus.current) event.preventDefault();
    takesFocus.current = false;
  }, []);
  const onCloseAutoFocus = useCallback(
    (event: Event) => {
      event.preventDefault();
      // Focus that already moved elsewhere stays there.
      if (document.activeElement === document.body) restore();
    },
    [restore],
  );
  return { takesFocus, restore, onOpenAutoFocus, onCloseAutoFocus };
}

/**
 * Opens the send button's menu on hover, on a long press and with the arrow keys.
 * A plain click or tap never opens it, so the button keeps sending.
 */
export function useSendOptionsMenu(available: boolean) {
  const isTouch = useTouchDrawer();
  const hover = useHoverPopover({
    openDelayMs: 120,
    closeDelayMs: 200,
    disabled: isTouch || !available,
  });
  const { onOpenChange: setOpen, onTriggerEnter, onTriggerLeave, holdOpen, releaseOpen } = hover;
  const [hovered, setHovered] = useState(false);
  const held = useRef(false);
  const contentRef = useRef<HTMLDivElement | null>(null);
  const focus = useMenuFocus();
  const open = available && hover.open;

  const onOpenChange = useCallback(
    (next: boolean) => {
      if (!next && held.current) {
        held.current = false;
        releaseOpen();
      }
      setOpen(next);
    },
    [releaseOpen, setOpen],
  );
  /** Focus inside the menu keeps it open when the pointer leaves. */
  const enterMenu = () => {
    // A hold can outlast the turn. Its release then stays an ordinary click.
    if (!available) {
      consumePendingClick();
      return;
    }
    if (!held.current) {
      held.current = true;
      holdOpen();
    }
    if (open) {
      contentRef.current?.focus();
      return;
    }
    focus.takesFocus.current = true;
    setOpen(true);
  };
  const { pointerHandlers, consumePendingClick } = useWorkflowMoveLongPress(enterMenu);

  useEffect(() => {
    if (available) return;
    setHovered(false);
    onOpenChange(false);
  }, [available, onOpenChange]);

  // Movement, not entering: the button also appears under a resting pointer as soon
  // as there is something to send, and the menu would open over the draft.
  const pointAt = () => {
    setHovered(true);
    onTriggerEnter();
  };
  const leave = () => {
    setHovered(false);
    onTriggerLeave();
  };
  const onKeyDown = (event: ReactKeyboardEvent) => {
    if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
    event.preventDefault();
    enterMenu();
  };
  const gestures = isTouch ? pointerHandlers : { onPointerMove: pointAt, onPointerLeave: leave };
  // A hold that ended without a click must not swallow a tap after the turn ended.
  const idleProps = isTouch ? { onPointerDown: () => void consumePendingClick() } : {};

  return {
    open,
    isTouch,
    contentRef,
    focus,
    onOpenChange,
    onContentEnter: hover.onContentEnter,
    onContentLeave: hover.onContentLeave,
    /** The menu says the same as the button's tooltip and opens in its place. */
    replacesTooltip: available && (open || hovered),
    /** True once for the click that ends a long press. */
    consumePendingClick,
    triggerProps: available
      ? { ...gestures, onKeyDown, "aria-haspopup": "menu" as const, "aria-expanded": open }
      : idleProps,
  };
}

function SendOption({
  icon,
  label,
  hint,
  shortcut,
  testId,
  onSelect,
}: {
  icon: ReactNode;
  label: string;
  hint: string;
  shortcut?: KeyboardShortcut;
  testId: string;
  onSelect: () => void;
}) {
  return (
    <DropdownMenuItem
      data-testid={testId}
      onSelect={onSelect}
      className="cursor-pointer items-start gap-2 [@media(pointer:coarse)]:min-h-11"
    >
      <span className="mt-0.5 shrink-0">{icon}</span>
      <span className="min-w-0 flex-1">
        <span className="block">{label}</span>
        <span className="block text-[11px] font-normal text-muted-foreground">{hint}</span>
      </span>
      {shortcut && !isUnboundShortcut(shortcut) && <KeyboardShortcutKbd shortcut={shortcut} />}
    </DropdownMenuItem>
  );
}

/** The choices behind the send button. The first one repeats what a plain click does. */
export function SendOptionsMenu({
  menu,
  sendNow,
  submitShortcut,
  onSubmit,
}: {
  menu: ReturnType<typeof useSendOptionsMenu>;
  sendNow: SendNowOption;
  submitShortcut: KeyboardShortcut;
  onSubmit: () => void;
}) {
  const { t } = useTranslation();
  const keyboardShortcuts = useAppStore((s) => s.userSettings.keyboardShortcuts);
  const sendNowShortcut = getShortcut("SEND_NOW", keyboardShortcuts);
  const { focus, isTouch } = menu;
  const choose = (send: () => void) => () => {
    // The editor remembers its focus only when it has it as the send starts.
    focus.restore();
    send();
  };
  return (
    <DropdownMenu open={menu.open} onOpenChange={menu.onOpenChange} modal={isTouch}>
      {/* Only the anchor. The button itself must not open the menu on a click. */}
      <DropdownMenuTrigger asChild>
        <span aria-hidden="true" className="pointer-events-none absolute inset-0" />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        ref={menu.contentRef}
        side="top"
        align="end"
        aria-label={t("chat:sendMenuLabel")}
        aria-labelledby={undefined}
        className="w-72"
        data-testid="send-options-menu"
        // The sheet of narrow windows would open under a mouse pointer, over the button.
        data-anchored-menu={isTouch ? undefined : ""}
        onOpenAutoFocus={focus.onOpenAutoFocus}
        onCloseAutoFocus={focus.onCloseAutoFocus}
        onPointerEnter={() => menu.onContentEnter()}
        onPointerLeave={() => menu.onContentLeave()}
      >
        <SendOption
          icon={<IconClock className="h-4 w-4" />}
          label={t("chat:sendMenuQueue")}
          hint={t("chat:sendMenuQueueHint")}
          shortcut={isTouch ? undefined : submitShortcut}
          testId="send-option-default"
          onSelect={choose(onSubmit)}
        />
        <SendOption
          icon={<IconSend className="h-4 w-4" />}
          label={t("chat:sendMenuSendNow")}
          hint={t("chat:sendMenuSendNowHint")}
          shortcut={
            isTouch || sameShortcut(sendNowShortcut, submitShortcut) ? undefined : sendNowShortcut
          }
          testId="send-option-now"
          onSelect={choose(sendNow.onSendNow)}
        />
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
