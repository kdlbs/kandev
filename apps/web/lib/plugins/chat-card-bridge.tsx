"use client";

import { useEffect } from "react";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { useWebSocketClient } from "@/lib/ws/connection";
import { setChatCardConnected, startChatCard, stopChatCard, useChatCard } from "./chat-card";
import { updateChatCardPageNav } from "./chat-card-page-nav";

/** Connects the private chat card controller to the signed-in viewer's store. */
export function ChatCardBridge() {
  const store = useAppStoreApi();
  const client = useWebSocketClient();
  const authenticated = useAppStore(
    (state) => state.auth.mode === "disabled" || state.auth.authenticated,
  );
  const account = useAppStore((state) => state.auth.user?.id ?? "");
  const workspaceId = useAppStore((state) => state.workspaces.activeId ?? null);
  const connected = useAppStore((state) => state.connection.status === "connected");
  const snapshot = useChatCard();
  useEffect(() => {
    if (!authenticated || !workspaceId) {
      stopChatCard();
      return;
    }
    return startChatCard({ workspaceId, accountId: account, store, client });
  }, [store, client, authenticated, account, workspaceId]);
  useEffect(() => {
    setChatCardConnected(connected);
  }, [store, client, authenticated, account, workspaceId, connected]);
  useEffect(() => {
    updateChatCardPageNav(snapshot, { account, workspaceId });
  }, [account, snapshot, workspaceId]);
  return null;
}
