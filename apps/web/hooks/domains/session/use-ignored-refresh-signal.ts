"use client";

import { useEffect, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";

/**
 * Counts the moments when ignored files may have changed without a workspace
 * event: the connection recovered, or the session's turn ended.
 */
export function useIgnoredRefreshSignal(sessionId: string | null | undefined): number {
  const connected = useAppStore((state) => state.connection?.status === "connected");
  const activeTurn = useAppStore((state) =>
    sessionId ? (state.turns?.activeBySession[sessionId] ?? null) : null,
  );
  const [signal, setSignal] = useState(0);
  const previous = useRef({ sessionId, connected, activeTurn });

  useEffect(() => {
    const before = previous.current;
    previous.current = { sessionId, connected, activeTurn };
    if (before.sessionId !== sessionId) return;
    const reconnected = connected && !before.connected;
    const turnEnded = before.activeTurn !== null && activeTurn === null;
    if (reconnected || turnEnded) setSignal((value) => value + 1);
  }, [sessionId, connected, activeTurn]);

  return signal;
}
