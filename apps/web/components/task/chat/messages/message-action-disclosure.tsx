"use client";

import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useTranslation } from "react-i18next";

type MessageActionDisclosure = {
  sessionId: string | null;
  messageId: string | null;
  toggle: (messageId: string) => void;
};

const MessageActionDisclosureContext = createContext<MessageActionDisclosure | null>(null);

export function MessageActionDisclosureProvider({
  sessionId,
  children,
}: {
  sessionId: string | null;
  children: ReactNode;
}) {
  const [disclosure, setDisclosure] = useState({ sessionId, messageId: null as string | null });
  if (disclosure.sessionId !== sessionId) {
    setDisclosure({ sessionId, messageId: null });
  }
  const activeMessageId = disclosure.sessionId === sessionId ? disclosure.messageId : null;
  const toggle = useCallback(
    (messageId: string) => {
      setDisclosure((current) => ({
        sessionId,
        messageId:
          current.sessionId === sessionId && current.messageId === messageId ? null : messageId,
      }));
    },
    [sessionId],
  );

  useEffect(() => {
    const dismissOutside = (event: PointerEvent) => {
      if (
        event.target instanceof Element &&
        event.target.closest("[data-message-disclosure-surface]")
      ) {
        return;
      }
      setDisclosure((current) => (current.messageId ? { sessionId, messageId: null } : current));
    };
    document.addEventListener("pointerdown", dismissOutside, true);
    return () => document.removeEventListener("pointerdown", dismissOutside, true);
  }, [sessionId]);

  return (
    <MessageActionDisclosureContext.Provider
      value={{ sessionId, messageId: activeMessageId, toggle }}
    >
      {children}
    </MessageActionDisclosureContext.Provider>
  );
}

export function useMessageActionDisclosure(messageId: string) {
  const disclosure = useContext(MessageActionDisclosureContext);
  return {
    available: disclosure !== null,
    expanded: disclosure?.messageId === messageId,
    toggle: () => disclosure?.toggle(messageId),
  };
}

function isMessageDisclosureTarget(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false;
  return Boolean(
    target.closest(
      'a[href], button, input, textarea, select, [role="button"], [data-message-action-ignore]',
    ),
  );
}

/** Makes one message's action row available after a plain phone tap. */
export function MessageDisclosureSurface({
  messageId,
  children,
}: {
  messageId: string;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const disclosure = useContext(MessageActionDisclosureContext);
  if (!isMobile || !disclosure) return children;
  return (
    <div
      className="contents"
      data-message-disclosure-surface={messageId}
      onClick={(event) => {
        if (isMessageDisclosureTarget(event.target)) return;
        if (window.getSelection()?.toString()) return;
        disclosure.toggle(messageId);
      }}
    >
      {children}
      <button
        type="button"
        aria-label={t("task:moreActions")}
        aria-expanded={disclosure.messageId === messageId}
        aria-controls={`message-action-row-${messageId}`}
        className="sr-only focus:not-sr-only focus:inline-flex focus:min-h-11 focus:items-center focus:rounded-md focus:border focus:border-border focus:bg-background focus:px-3 focus:py-2 focus:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        data-testid={`message-action-disclosure-${messageId}`}
        onClick={(event) => {
          event.stopPropagation();
          disclosure.toggle(messageId);
        }}
      >
        {t("task:moreActions")}
      </button>
    </div>
  );
}
