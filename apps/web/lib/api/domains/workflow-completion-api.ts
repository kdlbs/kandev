import { generateUUID } from "@/lib/utils";
import type { TaskStatusSummaryWorkflowCompletion } from "@/lib/types/task-status-summary";
import { fetchJson, type ApiRequestOptions } from "../client";

export type WorkflowCompletionRecoveryLink = {
  id: string;
  label: string;
};

export type WorkflowCompletionRecoverySnapshot = {
  summary?: TaskStatusSummaryWorkflowCompletion | null;
  version: string;
  actions: string[];
  links: WorkflowCompletionRecoveryLink[];
};

export type WorkflowCompletionRecoveryResult = {
  operation_id: string;
  already_applied?: boolean;
  version: string;
  summary?: TaskStatusSummaryWorkflowCompletion | null;
};

type WorkflowCompletionRecoveryRequest = {
  version: string;
  operationId?: string;
};

function taskPath(taskId: string): string {
  return `/api/v1/tasks/${encodeURIComponent(taskId)}/workflow-completion`;
}

function operationId(value?: string): string {
  return value ?? generateUUID();
}

export function getWorkflowCompletion(
  taskId: string,
  options?: ApiRequestOptions,
): Promise<WorkflowCompletionRecoverySnapshot> {
  return fetchJson<WorkflowCompletionRecoverySnapshot>(taskPath(taskId), options);
}

export function retryWorkflowCompletion(
  taskId: string,
  request: WorkflowCompletionRecoveryRequest,
): Promise<WorkflowCompletionRecoveryResult> {
  return fetchJson<WorkflowCompletionRecoveryResult>(`${taskPath(taskId)}/retry`, {
    init: {
      method: "POST",
      body: JSON.stringify({
        version: request.version,
        operation_id: operationId(request.operationId),
      }),
    },
  });
}

export function selectWorkflowCompletionLink(
  taskId: string,
  request: WorkflowCompletionRecoveryRequest & { linkId: string },
): Promise<WorkflowCompletionRecoveryResult> {
  return fetchJson<WorkflowCompletionRecoveryResult>(`${taskPath(taskId)}/selection`, {
    init: {
      method: "POST",
      body: JSON.stringify({
        version: request.version,
        operation_id: operationId(request.operationId),
        link_id: request.linkId,
      }),
    },
  });
}
