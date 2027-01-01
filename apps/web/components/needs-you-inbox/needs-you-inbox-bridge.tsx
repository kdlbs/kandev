"use client";

import { usePRAttentionController } from "@/hooks/domains/needs-you-inbox/use-pr-attention-controller";

import { useNeedsYouInboxController } from "@/hooks/domains/needs-you-inbox/use-needs-you-inbox-controller";

/**
 * Mounts the Needs-you Inbox count slice's refresh triggers and snooze timer
 * at the app shell, so they run regardless of route. Renders nothing; mirrors
 * WebSocketConnector and the other app-shell bridges.
 */
export function NeedsYouInboxBridge() {
  useNeedsYouInboxController();
  usePRAttentionController();
  return null;
}
