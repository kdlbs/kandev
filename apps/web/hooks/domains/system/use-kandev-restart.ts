"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { fetchSystemInfo, requestRestart } from "@/lib/api/domains/system-api";
import { registerBackendReloadOwner } from "@/lib/platform/backend-reload-coordinator";
// The module-level `t` (not the hook) so these resolve when the callback fires
// and stay out of the callbacks' dependency arrays. This file has no JSX, so
// `mode: "jsx-only"` can never see the strings below.
import { t } from "@/lib/i18n";

export type KandevRestartPhase = "idle" | "starting" | "restarting" | "done" | "error";

const POLL_INTERVAL_MS = 2000;
const UNCONFIRMED_RESTART_TIMEOUT_MS = 180_000;

type UseKandevRestartArgs = {
  onComplete?: () => void;
  recovery?: { bootID: string; restart: () => Promise<unknown> };
};

export type KandevRestartController = {
  phase: KandevRestartPhase;
  errorMessage: string | null;
  isRestarting: boolean;
  start: () => Promise<void>;
  dismiss: () => void;
};

export function useKandevRestart({
  onComplete,
  recovery,
}: UseKandevRestartArgs = {}): KandevRestartController {
  const [phase, setPhase] = useState<KandevRestartPhase>("idle");
  const [errorMessage, setErrorMessage] = useState<string | null>(null);
  const [previousBootID, setPreviousBootID] = useState<string | null>(null);
  const [unconfirmed, setUnconfirmed] = useState(false);
  const activeRef = useRef(false);
  const ownerReleaseRef = useRef<(() => void) | null>(null);

  const claimReloadOwnership = useCallback(() => {
    if (!ownerReleaseRef.current) ownerReleaseRef.current = registerBackendReloadOwner();
  }, []);

  const releaseReloadOwnership = useCallback(() => {
    ownerReleaseRef.current?.();
    ownerReleaseRef.current = null;
  }, []);

  const fail = useCallback(
    (message: string) => {
      activeRef.current = false;
      releaseReloadOwnership();
      setErrorMessage(message);
      setPhase("error");
    },
    [releaseReloadOwnership],
  );

  const start = useCallback(async () => {
    if (activeRef.current) return;
    claimReloadOwnership();
    activeRef.current = true;
    setErrorMessage(null);
    setUnconfirmed(false);
    setPhase("starting");
    try {
      if (recovery) {
        setPreviousBootID(recovery.bootID);
        await recovery.restart();
      } else {
        const before = await fetchSystemInfo({ cache: "no-store" });
        setPreviousBootID(before.boot_id);
        await requestRestart();
      }
      setPhase("restarting");
    } catch (e) {
      if (recovery && e instanceof TypeError) {
        setUnconfirmed(true);
        setPhase("restarting");
        return;
      }
      fail(e instanceof Error ? e.message : t("system:restartStartFailed"));
    }
  }, [claimReloadOwnership, fail, recovery]);

  const dismiss = useCallback(() => {
    activeRef.current = false;
    releaseReloadOwnership();
    setPhase("idle");
    setErrorMessage(null);
    setPreviousBootID(null);
  }, [releaseReloadOwnership]);

  useEffect(() => releaseReloadOwnership, [releaseReloadOwnership]);

  useEffect(() => {
    if (phase !== "restarting") return;
    if (!previousBootID) return;
    let cancelled = false;

    const tick = async () => {
      try {
        const info = await fetchSystemInfo({ cache: "no-store" });
        if (cancelled) return;
        if (info.boot_id && info.boot_id !== previousBootID) {
          activeRef.current = false;
          setPhase("done");
          onComplete?.();
        }
      } catch {
        // Backend unreachable is expected while the supervised process exits
        // and starts again. Keep polling until the boot ID changes.
      }
    };

    void tick();
    const interval = setInterval(() => void tick(), POLL_INTERVAL_MS);
    const deadline = unconfirmed
      ? setTimeout(() => fail(t("system:restartStartFailed")), UNCONFIRMED_RESTART_TIMEOUT_MS)
      : undefined;
    return () => {
      cancelled = true;
      clearInterval(interval);
      clearTimeout(deadline);
    };
  }, [phase, previousBootID, onComplete, fail, unconfirmed]);

  return {
    phase,
    errorMessage,
    isRestarting: phase === "starting" || phase === "restarting",
    start,
    dismiss,
  };
}
