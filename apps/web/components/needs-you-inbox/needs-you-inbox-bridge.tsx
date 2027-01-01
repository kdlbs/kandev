"use client";

import { usePRAttentionController } from "@/hooks/domains/needs-you-inbox/use-pr-attention-controller";
import { useInboxController } from "@/hooks/domains/inbox/use-inbox-controller";

/**
 * Mounts the unified Inbox count's refresh triggers and snooze timer
 * at the app shell, so they run regardless of route. Renders nothing; mirrors
 * WebSocketConnector and the other app-shell bridges.
 */
export function NeedsYouInboxBridge() {
  useInboxController();
  usePRAttentionController();
  return null;
}
