"use client";

import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type Dispatch,
  type MutableRefObject,
  type SetStateAction,
} from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { formatTime } from "@/lib/i18n/formats";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import {
  getWorkflowCompletion,
  retryWorkflowCompletion,
  selectWorkflowCompletionLink,
  type WorkflowCompletionRecoveryLink,
  type WorkflowCompletionRecoverySnapshot,
} from "@/lib/api/domains/workflow-completion-api";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import type { TaskStatusSummaryWorkflowCompletion } from "@/lib/types/task-status-summary";
import { cn } from "@/lib/utils";

type WorkflowCompletionStatusProps = {
  taskId: string | null;
  summary?: TaskStatusSummaryWorkflowCompletion | null;
};

type RefreshError = "offline" | "failed";

const conditionLabels: Record<string, string> = {
  check_registration_unknown: "workflows:workflowCompletionRegistration",
  workflow_approval_required: "workflows:workflowCompletionWorkflowApproval",
  deployment_approval_required: "workflows:workflowCompletionDeploymentApproval",
  approval_missing: "workflows:workflowCompletionReview",
  required_check_running: "workflows:workflowCompletionRunning",
  provider_read_failed: "workflows:workflowCompletionReadFailed",
  checks_access_denied: "workflows:workflowCompletionAccess",
  checks_unknown: "workflows:workflowCompletionLoadFailed",
  required_checks_unknown: "workflows:workflowCompletionNoChecks",
  approval_unknown: "workflows:workflowCompletionReviewUnknown",
  required_check_held: "workflows:workflowCompletionHeld",
  required_check_failed: "workflows:workflowCompletionFailed",
  required_check_not_current: "workflows:workflowCompletionOutdated",
  budget_exhausted: "workflows:workflowCompletionExhausted",
  required_check_pending: "workflows:workflowCompletionWaiting",
};

function destinationLabel(url: string) {
  let path = "";
  try {
    path = new URL(url).pathname;
  } catch {
    return "workflows:workflowCompletionDetails";
  }
  if (/^\/[^/]+\/[^/]+\/actions\/runs\/[1-9]\d*\/?$/.test(path))
    return "workflows:workflowCompletionViewRun";
  if (/^\/[^/]+\/[^/]+\/pull\/[1-9]\d*\/?$/.test(path)) return "workflows:workflowCompletionViewPR";
  return "workflows:workflowCompletionDetails";
}

function useRetryDelay(summary?: TaskStatusSummaryWorkflowCompletion | null) {
  const until =
    summary?.state === "exhausted" && summary.retry_at ? Date.parse(summary.retry_at) : 0;
  const [, tick] = useState(0);
  useEffect(() => {
    const delay = until - Date.now();
    if (!(delay > 0)) return;
    const timer = window.setTimeout(() => tick((n) => n + 1), delay + 1);
    return () => window.clearTimeout(timer);
  }, [until]);
  return until > Date.now() ? until : null;
}

function statusLabel(
  summary: TaskStatusSummaryWorkflowCompletion | null | undefined,
  t: (key: string) => string,
): string {
  if (!summary) return "";
  if (summary.state === "ready" || summary.state === "complete" || summary.state === "satisfied") {
    return t("workflows:workflowCompletionReady");
  }
  if (summary.state === "checking" || summary.state === "reserved") {
    return t("workflows:workflowCompletionChecking");
  }
  if (summary.kind === "wait") return t("workflows:workflowCompletionWaiting");
  if (summary.state === "exhausted") return t("workflows:workflowCompletionExhausted");
  const key = conditionLabels[summary.reason ?? ""];
  if (key) return t(key);
  return t("workflows:workflowCompletionBlocked");
}

function currentRefreshError(): RefreshError {
  return typeof navigator !== "undefined" && !navigator.onLine ? "offline" : "failed";
}

function refreshErrorLabel(error: RefreshError, t: (key: string) => string): string {
  return error === "offline"
    ? t("workflows:workflowCompletionOffline")
    : t("workflows:workflowCompletionRefreshFailed");
}

function WorkflowCompletionLinkChooser({
  links,
  pending,
  onSelect,
}: {
  links: WorkflowCompletionRecoveryLink[];
  pending: boolean;
  onSelect: (linkId: string) => void;
}) {
  const { t } = useTranslation();
  const touch = useTouchDrawer();
  const [open, setOpen] = useState(false);
  const label = t("workflows:workflowCompletionSelectLink");

  if (!touch) {
    return (
      <Select value="" onValueChange={onSelect} disabled={pending}>
        <SelectTrigger aria-label={label} className="h-9 w-auto min-w-40">
          <SelectValue placeholder={label} />
        </SelectTrigger>
        <SelectContent align="start">
          {links.map((link) => (
            <SelectItem key={link.id} value={link.id}>
              {link.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    );
  }

  return (
    <Drawer open={open} onOpenChange={setOpen}>
      <DrawerTrigger asChild>
        <Button type="button" variant="outline" className="h-11" disabled={pending}>
          {label}
        </Button>
      </DrawerTrigger>
      <DrawerContent className="pb-[max(1rem,env(safe-area-inset-bottom))]">
        <DrawerHeader>
          <DrawerTitle>{t("workflows:workflowCompletionLinkDialog")}</DrawerTitle>
        </DrawerHeader>
        <div className="space-y-2 px-4 pb-4">
          {links.map((link) => (
            <Button
              key={link.id}
              type="button"
              variant="outline"
              className="h-11 w-full justify-start whitespace-normal text-left"
              onClick={() => {
                setOpen(false);
                onSelect(link.id);
              }}
            >
              {link.label}
            </Button>
          ))}
          <DrawerClose asChild>
            <Button type="button" variant="ghost" className="h-11 w-full">
              {t("workflows:workflowCompletionClose")}
            </Button>
          </DrawerClose>
        </div>
      </DrawerContent>
    </Drawer>
  );
}

function CompletionEvidence({
  summary,
  t,
}: {
  summary: TaskStatusSummaryWorkflowCompletion;
  t: (key: string) => string;
}) {
  return (
    <div className="grid gap-x-2 gap-y-1 text-xs sm:grid-cols-[auto_1fr]">
      {summary.expected && (
        <>
          <span className="font-medium text-muted-foreground">
            {t("workflows:workflowCompletionExpected")}
          </span>
          <span>{summary.expected}</span>
        </>
      )}
      {summary.observed && (
        <>
          <span className="font-medium text-muted-foreground">
            {t("workflows:workflowCompletionObserved")}
          </span>
          <span>{summary.observed}</span>
        </>
      )}
    </div>
  );
}

type CompletionRecoveryActionContext = {
  taskId: string | null;
  currentSummary: TaskStatusSummaryWorkflowCompletion | null | undefined;
  currentVersion: string | undefined;
  canRetry: boolean;
  canSelect: boolean;
  requestSequence: MutableRefObject<number>;
  setSnapshot: Dispatch<SetStateAction<WorkflowCompletionRecoverySnapshot | null>>;
  setRefreshError: Dispatch<SetStateAction<RefreshError | null>>;
  setPending: Dispatch<SetStateAction<boolean>>;
  refresh: () => Promise<void>;
};

function useWorkflowCompletionActions({
  taskId,
  currentSummary,
  currentVersion,
  canRetry,
  canSelect,
  requestSequence,
  setSnapshot,
  setRefreshError,
  setPending,
  refresh,
}: CompletionRecoveryActionContext) {
  const submitRetry = useCallback(async () => {
    if (!taskId || !currentSummary || !canRetry) return;
    const requestId = ++requestSequence.current;
    setPending(true);
    setRefreshError(null);
    try {
      const result = await retryWorkflowCompletion(taskId, {
        version: currentVersion ?? currentSummary.version,
      });
      if (requestId !== requestSequence.current) return;
      setSnapshot((current) => ({
        summary: result.summary,
        version: result.version,
        actions: [],
        links: current?.links ?? [],
      }));
    } catch {
      if (requestId !== requestSequence.current) return;
      setRefreshError(currentRefreshError());
      void refresh();
    } finally {
      if (requestId === requestSequence.current) setPending(false);
    }
  }, [
    canRetry,
    currentSummary,
    currentVersion,
    refresh,
    requestSequence,
    setPending,
    setRefreshError,
    setSnapshot,
    taskId,
  ]);

  const submitSelection = useCallback(
    async (linkId: string) => {
      if (!taskId || !currentSummary || !canSelect) return;
      const requestId = ++requestSequence.current;
      setPending(true);
      setRefreshError(null);
      try {
        const result = await selectWorkflowCompletionLink(taskId, {
          version: currentVersion ?? currentSummary.version,
          linkId,
        });
        if (requestId !== requestSequence.current) return;
        setSnapshot((current) => ({
          summary: result.summary,
          version: result.version,
          actions: [],
          links: current?.links ?? [],
        }));
      } catch {
        if (requestId !== requestSequence.current) return;
        setRefreshError(currentRefreshError());
        void refresh();
      } finally {
        if (requestId === requestSequence.current) setPending(false);
      }
    },
    [
      canSelect,
      currentSummary,
      currentVersion,
      refresh,
      requestSequence,
      setPending,
      setRefreshError,
      setSnapshot,
      taskId,
    ],
  );

  return { submitRetry, submitSelection };
}

function workflowCompletionSummaryKey(
  summary: TaskStatusSummaryWorkflowCompletion | null | undefined,
) {
  return JSON.stringify(summary ?? null);
}

function useWorkflowCompletionRecovery(
  taskId: string | null,
  summary: TaskStatusSummaryWorkflowCompletion | null | undefined,
) {
  const summaryKey = workflowCompletionSummaryKey(summary);
  const requestSequence = useRef(0);
  const [snapshot, setSnapshot] = useState<WorkflowCompletionRecoverySnapshot | null>(null);
  const [refreshError, setRefreshError] = useState<RefreshError | null>(null);
  const [pending, setPending] = useState(false);
  const [isLoading, setIsLoading] = useState(false);

  const refresh = useCallback(async () => {
    if (!taskId) return;
    const requestId = ++requestSequence.current;
    setPending(false);
    setIsLoading(true);
    try {
      const next = await getWorkflowCompletion(taskId);
      if (requestId !== requestSequence.current) return;
      setSnapshot(next);
      setRefreshError(null);
    } catch {
      if (requestId !== requestSequence.current) return;
      setRefreshError(currentRefreshError());
    } finally {
      if (requestId === requestSequence.current) setIsLoading(false);
    }
  }, [taskId]);

  useEffect(() => {
    setSnapshot(null);
    setRefreshError(null);
    setPending(false);
    if (taskId && summaryKey !== "null") void refresh();
    return () => {
      requestSequence.current += 1;
    };
  }, [refresh, summaryKey, taskId]);

  useEffect(() => {
    const reconnect = () => {
      if (summary) void refresh();
    };
    window.addEventListener("online", reconnect);
    return () => window.removeEventListener("online", reconnect);
  }, [refresh, summary]);

  const currentSummary = snapshot && summary?.kind === "condition" ? snapshot.summary : summary;
  const currentVersion = snapshot?.version || currentSummary?.version;
  const actions = snapshot?.actions ?? [];
  const links = snapshot?.links ?? [];
  const hasRetry = actions.includes("retry");
  const canRetry = hasRetry && !isLoading;
  const canSelect = !isLoading && !pending && actions.includes("selection") && links.length > 0;
  const { submitRetry, submitSelection } = useWorkflowCompletionActions({
    taskId,
    currentSummary,
    currentVersion,
    canRetry,
    canSelect,
    requestSequence,
    setSnapshot,
    setRefreshError,
    setPending,
    refresh,
  });

  return {
    currentSummary,
    currentVersion,
    hasRetry,
    links,
    canSelect,
    pending,
    isLoading,
    refreshError,
    submitRetry,
    submitSelection,
  };
}

export function WorkflowCompletionStatus({ taskId, summary }: WorkflowCompletionStatusProps) {
  const { t } = useTranslation();
  const recovery = useWorkflowCompletionRecovery(taskId, summary);

  const currentSummary = recovery.currentSummary;
  const retryAt = useRetryDelay(currentSummary);
  if (!taskId || !currentSummary) return null;
  const currentVersion = recovery.currentVersion ?? currentSummary.version;

  return (
    <section
      className={cn(
        "shrink-0 border-b border-border bg-muted/20 px-3 py-2",
        recovery.pending && "opacity-80",
      )}
      data-testid="task-workflow-completion-status"
      data-completion-version={currentVersion}
    >
      <div className="flex min-w-0 flex-col gap-y-2 sm:flex-row sm:flex-wrap sm:items-center sm:gap-x-3">
        <p
          className="min-w-0 text-sm font-medium sm:flex-1"
          role="status"
          aria-live="polite"
          data-testid="task-workflow-completion-live-status"
        >
          {statusLabel(currentSummary, t)}
        </p>
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          {currentSummary.url && (
            <a
              className="text-xs text-primary underline-offset-4 hover:underline"
              href={currentSummary.url}
              rel="noreferrer"
              target="_blank"
            >
              {t(destinationLabel(currentSummary.url))}
            </a>
          )}
          {recovery.canSelect && (
            <WorkflowCompletionLinkChooser
              links={recovery.links}
              pending={recovery.pending}
              onSelect={recovery.submitSelection}
            />
          )}
          {recovery.hasRetry && (
            <Button
              type="button"
              variant="outline"
              className="h-9"
              disabled={recovery.pending || recovery.isLoading || !!retryAt}
              onClick={() => void recovery.submitRetry()}
            >
              {t("workflows:workflowCompletionRetry")}
              {retryAt && " (" + formatTime(retryAt) + ")"}
            </Button>
          )}
        </div>
      </div>
      {(currentSummary.expected || currentSummary.observed) && (
        <div className="mt-2">
          <CompletionEvidence summary={currentSummary} t={t} />
        </div>
      )}
      {recovery.refreshError && (
        <p className="mt-2 text-xs text-destructive" role="alert">
          {refreshErrorLabel(recovery.refreshError, t)}
        </p>
      )}
    </section>
  );
}
