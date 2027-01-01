"use client";

import { useCallback } from "react";
import type { ExecutorProfileSavePayload } from "./use-executor-profile-save-contributor";

type ProxyAckForm = {
  beginLLMProxySave: () => void;
  endLLMProxySave: () => void;
  acknowledgeLLMProxySave: (config?: Record<string, string>) => void;
};

/** Saves a profile and advances the proxy-binding baseline from the sent config. */
export function useProfileSaveWithProxyAck(
  form: ProxyAckForm,
  save: (payload: ExecutorProfileSavePayload) => Promise<void>,
) {
  return useCallback(
    async (payload: ExecutorProfileSavePayload) => {
      form.beginLLMProxySave();
      try {
        await save(payload);
        form.acknowledgeLLMProxySave(payload.config);
      } finally {
        form.endLLMProxySave();
      }
    },
    [form, save],
  );
}
