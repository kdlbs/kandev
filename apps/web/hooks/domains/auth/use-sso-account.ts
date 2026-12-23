"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import {
  cancelSsoConnection,
  fetchSsoAccountStatus,
  type SsoAccountStatus,
} from "@/lib/api/domains/auth-api";

const EMPTY_STATUS: SsoAccountStatus = {
  available: false,
  eligible: false,
  connected: false,
  cancellable: false,
  status: "unavailable",
};

export function useSsoAccountStatus() {
  const [status, setStatus] = useState<SsoAccountStatus>(EMPTY_STATUS);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);

  const reload = useCallback(async () => {
    try {
      const next = await fetchSsoAccountStatus();
      setStatus(next);
    } catch {
      setStatus(EMPTY_STATUS);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void reload();
    const onFocus = () => void reload();
    const onVisible = () => {
      if (document.visibilityState === "visible") void reload();
    };
    window.addEventListener("focus", onFocus);
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      window.removeEventListener("focus", onFocus);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [reload]);

  const cancel = useCallback(async () => {
    if (!status.cancel_path || !status.cancel_attempt_id) return false;
    setBusy(true);
    try {
      const result = await cancelSsoConnection(status.cancel_path, status.cancel_attempt_id);
      await reload();
      return result.cancelled;
    } catch {
      await reload();
      return false;
    } finally {
      setBusy(false);
    }
  }, [reload, status.cancel_path, status.cancel_attempt_id]);

  return useMemo(
    () => ({ status, loading, busy, reload, cancel }),
    [status, loading, busy, reload, cancel],
  );
}
