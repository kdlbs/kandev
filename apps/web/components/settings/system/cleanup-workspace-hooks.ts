"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { ApiError } from "@/lib/api/client";
import { useDatabaseSizeWarning } from "@/hooks/domains/system/use-database-size-warning";
import { useDismissedCleanupRun } from "@/hooks/domains/system/use-dismissed-cleanup-run";
import {
  trackedCleanupSettled,
  type DatabaseCleanupController,
} from "@/hooks/domains/system/use-database-cleanup";
import type { DatabaseStatsQueryResult } from "@/hooks/domains/system/use-database-stats";
import type { CleanupRunRequest, DatabaseCleanupStatus } from "@/lib/types/database-cleanup";
import {
  cleanupAnalysisOutcome,
  createCleanupDraft,
  normalizeDraft,
  toSelectionPayload,
  type CleanupAnalysisOutcome,
  type CleanupDraft,
} from "./cleanup-model";

function useOnlineStatus(): boolean {
  const [online, setOnline] = useState(() =>
    typeof navigator === "undefined" ? true : navigator.onLine,
  );
  useEffect(() => {
    const update = () => setOnline(navigator.onLine);
    window.addEventListener("online", update);
    window.addEventListener("offline", update);
    return () => {
      window.removeEventListener("online", update);
      window.removeEventListener("offline", update);
    };
  }, []);
  return online;
}

export function cleanupErrorText(error: unknown, t: (key: string) => string): string {
  if (error instanceof ApiError) {
    const body = error.body as { code?: string } | null;
    const code = body?.code ?? "";
    if (error.status === 403) return t("system:databaseCleanup.memberOnly");
    if (error.status === 501 || code === "unsupported") {
      return t("system:databaseCleanup.unsupported");
    }
    if (
      code === "preview_required" ||
      code === "preview_incomplete" ||
      code === "preview_expired" ||
      code === "stale_preview" ||
      code === "preview_consumed" ||
      code === "cleanup_required"
    ) {
      return t("system:databaseCleanup.estimateStale");
    }
    if (error.status === 409) return t("system:databaseCleanup.conflict");
    if (error.status === 400) return t("system:databaseCleanup.invalidSelection");
  }
  return t("system:databaseCleanup.actionError");
}

export function cleanupCancelId(
  outcome: CleanupAnalysisOutcome,
  status: DatabaseCleanupStatus | null,
  acceptedKind: "analysis" | "run" | "shrink" | null,
  acceptedId: string | null,
): string | null {
  if (outcome.kind === "running") return status?.active?.id ?? status?.operation_id ?? null;
  if (outcome.kind === "awaiting" && acceptedKind === "analysis") return acceptedId;
  return null;
}

function useReviewFocus(
  reviewOpen: boolean,
  reviewButtonRef: { current: HTMLButtonElement | null },
  runSectionRef: { current: HTMLDivElement | null },
  runSubmitted: boolean,
) {
  const wasOpen = useRef(false);
  useEffect(() => {
    if (wasOpen.current && !reviewOpen) {
      const timer = window.setTimeout(() => {
        if (runSubmitted) {
          runSectionRef.current?.focus();
          return;
        }
        const reviewButton = reviewButtonRef.current;
        if (reviewButton && !reviewButton.disabled) {
          reviewButton.focus();
          return;
        }
        const analyzeButton = document.querySelector<HTMLButtonElement>(
          '[data-testid="database-cleanup-analyze"]:not([disabled])',
        );
        analyzeButton?.focus();
      }, 0);
      wasOpen.current = reviewOpen;
      return () => window.clearTimeout(timer);
    }
    wasOpen.current = reviewOpen;
  }, [reviewButtonRef, reviewOpen, runSectionRef, runSubmitted]);
}

function useTrackedRunRefresh(
  cleanup: DatabaseCleanupController,
  status: DatabaseCleanupStatus | null,
  stats: DatabaseStatsQueryResult,
) {
  const trackedRunId =
    cleanup.acceptedKind === "run" || cleanup.acceptedKind === "shrink"
      ? cleanup.acceptedOperationId
      : null;
  const trackedRunSettled =
    trackedRunId !== null &&
    trackedCleanupSettled(status ?? undefined, trackedRunId, cleanup.acceptedKind);
  useEffect(() => {
    if (!trackedRunSettled) return;
    void stats.reload();
  }, [cleanup.acceptedKind, stats.reload, trackedRunId, trackedRunSettled]);
}

export function useCleanupWorkspace(
  cleanup: DatabaseCleanupController,
  stats: DatabaseStatsQueryResult,
) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<CleanupDraft>(() => createCleanupDraft());
  const [draftEdited, setDraftEdited] = useState(false);
  const [reviewOpen, setReviewOpen] = useState(false);
  const [detailsOpen, setDetailsOpen] = useState(false);
  const online = useOnlineStatus();
  const offline = !online;
  const status = cleanup.status;
  const runSectionRef = useRef<HTMLDivElement | null>(null);
  const identity =
    status?.storage.database?.path ??
    stats.database?.path ??
    (status ? `generation:${status.generation ?? 0}` : null);
  const warning = useDatabaseSizeWarning(identity);
  const dismissedRun = useDismissedCleanupRun(identity);
  const reviewButtonRef = useRef<HTMLButtonElement | null>(null);
  const outcome = cleanupAnalysisOutcome(
    status,
    draft,
    cleanup.acceptedOperationId,
    cleanup.acceptedKind,
    draftEdited,
  );
  useTrackedRunRefresh(cleanup, status, stats);
  useReviewFocus(
    reviewOpen,
    reviewButtonRef,
    runSectionRef,
    cleanup.acceptedKind === "run" && cleanup.acceptedOperationId !== null,
  );
  useEffect(() => {
    if (reviewOpen && outcome.kind !== "ready") setReviewOpen(false);
  }, [outcome.kind, reviewOpen]);
  const refresh = useCallback(async () => {
    cleanup.clearActionError();
    await Promise.all([cleanup.refresh(), stats.reload()]);
  }, [cleanup, stats]);
  const changeDraft = useCallback(
    (next: CleanupDraft) => {
      setDraft(normalizeDraft(next));
      setDraftEdited(true);
      setReviewOpen(false);
      cleanup.clearActionError();
    },
    [cleanup],
  );
  const analyze = useCallback(() => {
    cleanup.clearActionError();
    setReviewOpen(false);
    void cleanup.analyze(toSelectionPayload(draft)).catch(() => undefined);
  }, [cleanup, draft]);
  const cancelAnalysis = useCallback(() => {
    const id = cleanupCancelId(outcome, status, cleanup.acceptedKind, cleanup.acceptedOperationId);
    if (id) void cleanup.cancel(id).catch(() => undefined);
  }, [cleanup, outcome, status]);
  const confirmReview = useCallback(
    async (request: CleanupRunRequest) => {
      try {
        await cleanup.run(request);
        setReviewOpen(false);
      } catch {
        // The hook stores the action error for the inline alert.
      }
    },
    [cleanup],
  );
  const actionError = cleanup.actionError ? cleanupErrorText(cleanup.actionError, t) : null;
  return {
    status,
    draft,
    outcome,
    offline,
    warning,
    dismissedRun,
    reviewButtonRef,
    runSectionRef,
    reviewOpen,
    setReviewOpen,
    detailsOpen,
    setDetailsOpen,
    actionError,
    refresh,
    changeDraft,
    analyze,
    cancelAnalysis,
    confirmReview,
  };
}

export type CleanupWorkspace = ReturnType<typeof useCleanupWorkspace>;
