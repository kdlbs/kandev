import { useCallback, type Dispatch, type SetStateAction } from "react";
import { getWorkspaceRecoveryStatus } from "@/lib/services/session-recovery-service";
import type { WorkspaceRecoveryProjection } from "@/lib/types/http";
import {
  isOlderWorkspaceRecoveryProjection,
  type RecoveryOperation,
  type WorkspaceRecoveryStatusCheck,
} from "./session-recovery-operation-fence";

export type WorkspaceRecoveryStatusRead = {
  resolved: boolean;
  projection: WorkspaceRecoveryProjection | null;
};

export function useWorkspaceRecoveryStatus(options: {
  taskId: string;
  sessionId: string;
  taskEnvironmentId?: string;
  workspaceRecovery: WorkspaceRecoveryProjection | null;
  setProjection: (sessionIds: string[], projection: WorkspaceRecoveryProjection) => void;
  setStatus: Dispatch<SetStateAction<WorkspaceRecoveryStatusCheck>>;
  isCurrentOperation: (operation: RecoveryOperation) => boolean;
  unavailableMessage: string;
}) {
  const {
    taskId,
    sessionId,
    taskEnvironmentId,
    workspaceRecovery,
    setProjection,
    setStatus,
    isCurrentOperation,
    unavailableMessage,
  } = options;

  return useCallback(
    async (operation: RecoveryOperation): Promise<WorkspaceRecoveryStatusRead> => {
      setStatus("checking");
      try {
        const projection = await getWorkspaceRecoveryStatus(taskId, sessionId, unavailableMessage);
        if (!isCurrentOperation(operation)) return { resolved: false, projection: null };
        const matchesBinding =
          projection?.task_id === taskId &&
          Boolean(projection.session_id) &&
          Boolean(taskEnvironmentId) &&
          projection.environment_id === taskEnvironmentId;
        if (
          projection &&
          (!matchesBinding || isOlderWorkspaceRecoveryProjection(projection, workspaceRecovery))
        ) {
          setStatus("unresolved");
          return { resolved: false, projection: null };
        }
        const current = matchesBinding ? projection : null;
        if (current) setProjection([sessionId], current);
        setStatus("idle");
        return { resolved: true, projection: current };
      } catch {
        if (isCurrentOperation(operation)) setStatus("unresolved");
        return { resolved: false, projection: null };
      }
    },
    [
      isCurrentOperation,
      sessionId,
      setProjection,
      setStatus,
      taskEnvironmentId,
      taskId,
      unavailableMessage,
      workspaceRecovery,
    ],
  );
}
