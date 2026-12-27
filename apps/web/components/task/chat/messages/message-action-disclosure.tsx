"use client";

import { createContext, useCallback, useContext, useState, type ReactNode } from "react";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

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
    </div>
  );
}
