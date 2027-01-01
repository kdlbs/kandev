"use client";

import { useEffect, useState } from "react";
import { ApiError } from "@/lib/api/client";
import {
  fetchRestoreRecovery,
  type RestoreAcceptance,
  type RestoreRecoveryStatus,
} from "@/lib/api/domains/system-api";

interface RecoveryObservation {
  id: string;
  status?: RestoreRecoveryStatus;
  expired?: boolean;
}

const POLL_INTERVAL_MS = 800;

export function useRestoreRecovery(
  submission: RestoreAcceptance | null,
): Pick<RecoveryObservation, "status" | "expired"> {
  const [observation, setObservation] = useState<RecoveryObservation>();
  const id = submission?.job_id;
  const proof = submission?.recovery_proof;

  useEffect(() => {
    if (!id || !proof) return;
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const status = await fetchRestoreRecovery(id, proof);
        if (cancelled) return;
        setObservation({ id, status });
        if (status.job.state === "succeeded" || status.job.state === "failed") return;
      } catch (error) {
        if (cancelled) return;
        if (error instanceof ApiError && error.status === 404) {
          setObservation({ id, expired: true });
          return;
        }
      }
      timer = setTimeout(() => void poll(), POLL_INTERVAL_MS);
    };
    void poll();
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [id, proof]);

  return observation?.id === id && observation ? observation : {};
}
