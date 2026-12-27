"use client";

import { useState } from "react";
import { revealSecret } from "@/lib/api/domains/secrets-api";

type RevealState = { value: string | null; failed: boolean; busy: boolean };

const HIDDEN: RevealState = { value: null, failed: false, busy: false };

/**
 * Shows or hides one secret value. The value is fetched on every reveal and
 * dropped on hide, so it is never cached beyond the visible row.
 */
export function useSecretReveal(secretId: string, workspaceId?: string | null) {
  const [state, setState] = useState<RevealState>(HIDDEN);
  const toggle = async () => {
    if (state.value !== null) {
      setState(HIDDEN);
      return;
    }
    setState((current) => ({ ...current, busy: true }));
    try {
      const response = await revealSecret(secretId, {
        cache: "no-store",
        ...(workspaceId ? { workspaceId } : {}),
      });
      setState({ value: response.value, failed: false, busy: false });
    } catch {
      setState({ value: null, failed: true, busy: false });
    }
  };
  return { ...state, revealed: state.value !== null, toggle };
}
