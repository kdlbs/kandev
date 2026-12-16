"use client";

import { createContext, useContext } from "react";
import type { ChatSubmitPayload, ChatSubmitResult } from "./chat/chat-input-container";

/**
 * Office Advanced mode submits follow-ups through the Office task-comment
 * pipeline (which owns wakeups and pause/permission gates) while keeping the
 * shared Dockview transcript and composer. Non-Office hosts leave this null
 * and keep the default session message path.
 */
export type OfficeAdvancedSendHandler = (payload: ChatSubmitPayload) => ChatSubmitResult;

const OfficeAdvancedSendContext = createContext<OfficeAdvancedSendHandler | null>(null);

export const OfficeAdvancedSendProvider = OfficeAdvancedSendContext.Provider;

export function useOfficeAdvancedSend(): OfficeAdvancedSendHandler | null {
  return useContext(OfficeAdvancedSendContext);
}
