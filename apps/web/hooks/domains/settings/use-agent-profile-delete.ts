import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { deleteAgentProfileAction } from "@/app/actions/agents";
import type { useToast } from "@/components/toast-provider";
import { ApiError } from "@/lib/api/client";
import { archiveTask } from "@/lib/api/domains/kanban-api";
import type { AgentProfileDeleteConflict } from "@/lib/types/agent-profile-errors";

export type AgentProfileDeleteOutcome = "deleted" | "conflict" | "error";
export type AgentProfileDeleteArchiveProgress = { current: number; total: number };

export function useAgentProfileDelete({
  profileId,
  onDeleted,
  toast,
}: {
  profileId: string;
  onDeleted: () => void;
  toast: ReturnType<typeof useToast>["toast"];
}) {
  const { t } = useTranslation();
  const [showDeleteConfirm, setShowDeleteConfirm] = useState(false);
  const [conflict, setConflict] = useState<AgentProfileDeleteConflict | null>(null);
  const [isBusy, setIsBusy] = useState(false);
  const [archiveProgress, setArchiveProgress] = useState<AgentProfileDeleteArchiveProgress | null>(
    null,
  );
  const [failedTaskIds, setFailedTaskIds] = useState<string[]>([]);
  const inFlight = useRef(false);

  const requestDelete = () => setShowDeleteConfirm(true);
  const handleResult = (result: DeleteProfileActionResult) =>
    resolveProfileDelete(result, { onDeleted, setConflict, setFailedTaskIds, toast, t });

  const handleDeleteProfile = async (): Promise<AgentProfileDeleteOutcome> => {
    setShowDeleteConfirm(false);
    return handleResult(await deleteAgentProfileAction(profileId));
  };

  const forceDeleteProfile = async () => {
    const outcome = handleResult(await deleteAgentProfileAction(profileId, true));
    if (outcome !== "conflict") setConflict(null);
  };

  // Returns false when any task could not be archived; the profile must then stay.
  const archiveConflictTasks = async (): Promise<boolean> => {
    setFailedTaskIds([]);
    const { archivedTaskIds, failedTaskIds } = await archiveProfileTasks(
      profileDeleteTaskIds(conflict),
      setArchiveProgress,
    );
    if (failedTaskIds.length === 0) return true;
    setConflict((current) =>
      current
        ? {
            ...current,
            activeSessions: current.activeSessions.filter(
              (session) => session.is_ephemeral || !archivedTaskIds.has(session.task_id),
            ),
          }
        : current,
    );
    setFailedTaskIds(failedTaskIds);
    return false;
  };

  const handleConflictConfirm = async (shouldArchiveTasks: boolean): Promise<void> => {
    if (inFlight.current) return;
    inFlight.current = true;
    setIsBusy(true);
    try {
      if (shouldArchiveTasks && !(await archiveConflictTasks())) return;
      setArchiveProgress(null);
      await forceDeleteProfile();
    } finally {
      inFlight.current = false;
      setIsBusy(false);
      setArchiveProgress(null);
    }
  };

  const clearConflict = () => {
    setConflict(null);
    setFailedTaskIds([]);
  };

  return {
    requestDelete,
    showDeleteConfirm,
    setShowDeleteConfirm,
    handleDeleteProfile,
    conflict,
    clearConflict,
    handleConflictConfirm,
    isBusy,
    archiveProgress,
    failedTaskIds,
  };
}

function profileDeleteTaskIds(conflict: AgentProfileDeleteConflict | null): string[] {
  return [
    ...new Set(
      (conflict?.activeSessions ?? [])
        .filter((session) => !session.is_ephemeral)
        .map((session) => session.task_id),
    ),
  ];
}

type DeleteProfileActionResult = Awaited<ReturnType<typeof deleteAgentProfileAction>>;
type ProfileDeleteTranslator = ReturnType<typeof useTranslation>["t"];

function resolveProfileDelete(
  result: DeleteProfileActionResult,
  {
    onDeleted,
    setConflict,
    setFailedTaskIds,
    toast,
    t,
  }: {
    onDeleted: () => void;
    setConflict: (conflict: AgentProfileDeleteConflict) => void;
    setFailedTaskIds: (taskIds: string[]) => void;
    toast: ReturnType<typeof useToast>["toast"];
    t: ProfileDeleteTranslator;
  },
): AgentProfileDeleteOutcome {
  if (result.status === "ok") {
    onDeleted();
    return "deleted";
  }
  if (result.status === "conflict") {
    setConflict(result);
    setFailedTaskIds([]);
    return "conflict";
  }
  if (!result.handled) {
    toast({
      title: t("agents:failedToDeleteProfile"),
      description: result.message,
      variant: "error",
    });
  }
  return "error";
}

async function archiveProfileTasks(
  taskIds: string[],
  onProgress: (progress: AgentProfileDeleteArchiveProgress) => void,
): Promise<{ archivedTaskIds: Set<string>; failedTaskIds: string[] }> {
  const archivedTaskIds = new Set<string>();
  const failedTaskIds: string[] = [];
  for (const [index, taskId] of taskIds.entries()) {
    onProgress({ current: index + 1, total: taskIds.length });
    try {
      await archiveTask(taskId);
      archivedTaskIds.add(taskId);
    } catch (error) {
      if (isArchivePending(error)) archivedTaskIds.add(taskId);
      else failedTaskIds.push(taskId);
    }
  }
  return { archivedTaskIds, failedTaskIds };
}

function isArchivePending(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    error.status === 503 &&
    error.body !== null &&
    typeof error.body === "object" &&
    "pending" in error.body &&
    error.body.pending === true
  );
}
