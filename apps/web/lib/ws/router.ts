import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import { registerAgentsHandlers } from "@/lib/ws/handlers/agents";
import { registerTaskSessionHandlers } from "@/lib/ws/handlers/agent-session";
import { registerAvailableCommandsHandlers } from "@/lib/ws/handlers/available-commands";
import { registerSessionModeHandlers } from "@/lib/ws/handlers/session-mode";
import { registerSessionPollModeHandlers } from "@/lib/ws/handlers/session-poll-mode";
import { registerAgentCapabilitiesHandlers } from "@/lib/ws/handlers/agent-capabilities";
import { registerSessionModelsHandlers } from "@/lib/ws/handlers/session-models";
import { registerSessionRouteHandlers } from "@/lib/ws/handlers/session-routes";
import { registerSessionMCPStatusHandlers } from "@/lib/ws/handlers/session-mcp-status";
import { registerCopilotManagedPluginsWarningHandlers } from "@/lib/ws/handlers/copilot-managed-plugins-warning";
import { registerSessionNoticeHandlers } from "@/lib/ws/handlers/session-notice";
import { registerSessionInfoHandlers } from "@/lib/ws/handlers/session-info";
import { registerPromptSuggestionHandlers } from "@/lib/ws/handlers/prompt-suggestions";
import { registerSessionPendingActionHandlers } from "@/lib/ws/handlers/session-pending-action";
import { registerSessionWorkspaceRecoveryHandlers } from "@/lib/ws/handlers/session-workspace-recovery";
import { registerSessionDeliveryStorageHandlers } from "@/lib/ws/handlers/session-delivery-storage";
import { registerSessionTodosHandlers } from "@/lib/ws/handlers/session-todos";
import { registerPromptUsageHandlers } from "@/lib/ws/handlers/prompt-usage";
import { registerBackgroundWorkHandlers } from "@/lib/ws/handlers/background-work";
import { registerSubagentsHandlers } from "@/lib/ws/handlers/subagents";
import { registerAgentSubscriptionHandlers } from "@/lib/ws/handlers/agent-subscriptions";
import { registerWorkflowsHandlers } from "@/lib/ws/handlers/workflows";

import { createMessagesHandlerRegistration } from "@/lib/ws/handlers/messages";
import { registerNotificationsHandlers } from "@/lib/ws/handlers/notifications";
import { registerDiffsHandlers } from "@/lib/ws/handlers/diffs";
import { registerExecutorsHandlers } from "@/lib/ws/handlers/executors";
import { registerExecutorProfileHandlers } from "@/lib/ws/handlers/executor-profiles";
import { registerExecutorPrepareHandlers } from "@/lib/ws/handlers/executor-prepare";
import { registerSSHLaunchWarningHandlers } from "@/lib/ws/handlers/ssh-launch-warning";
import { registerGitStatusHandlers } from "@/lib/ws/handlers/git-status";
import { registerKanbanHandlers } from "@/lib/ws/handlers/kanban";
import { registerSystemEventsHandlers } from "@/lib/ws/handlers/system-events";
import { registerTasksHandlers } from "@/lib/ws/handlers/tasks";
import { registerTaskPlansHandlers } from "@/lib/ws/handlers/task-plans";
import { registerTaskPlanCommentsHandlers } from "@/lib/ws/handlers/task-plan-comments";
import { registerPreviewFeedbackHandlers } from "@/lib/ws/handlers/preview-feedback";
import { registerWalkthroughsHandlers } from "@/lib/ws/handlers/walkthroughs";
import { registerReviewHandlers } from "@/lib/ws/handlers/review";
import { registerTerminalsHandlers } from "@/lib/ws/handlers/terminals";
import { registerTurnsHandlers } from "@/lib/ws/handlers/turns";
import { registerTurnChangesHandlers } from "@/lib/ws/handlers/turn-changes";
import { registerSecretsHandlers } from "@/lib/ws/handlers/secrets";
import { registerPromptsHandlers } from "@/lib/ws/handlers/prompts";
import { registerUsersHandlers } from "@/lib/ws/handlers/users";
import { registerSessionHostnamesHandlers } from "@/lib/ws/handlers/session-hostnames";
import { registerWorkspacesHandlers } from "@/lib/ws/handlers/workspaces";
import { registerRepositoriesHandlers } from "@/lib/ws/handlers/repositories";
import { registerRepositorySetsHandlers } from "@/lib/ws/handlers/repository-sets";
import { registerRepositoryBranchPoliciesHandlers } from "@/lib/ws/handlers/repository-branch-policies";
import { registerGitHubHandlers } from "@/lib/ws/handlers/github";
import { registerGitLabHandlers } from "@/lib/ws/handlers/gitlab";
import { registerOfficeHandlers } from "@/lib/ws/handlers/office";
import { registerRunHandlers } from "@/lib/ws/handlers/run";
import { registerCanvasesHandlers } from "@/lib/ws/handlers/canvases";
import { registerSidebarGroupingHandlers } from "@/lib/ws/handlers/sidebar-grouping";
import { registerAutomationRunHandlers } from "@/lib/ws/handlers/automation-runs";
import { publishAgentProjectChangedEvent } from "@/lib/ws/handlers/agent-project-events";
import type { BackendMessageMap } from "@/lib/types/backend";

export function registerWsHandlers(store: StoreApi<AppState>) {
  const messages = createMessagesHandlerRegistration(store);
  const handlers = {
    ...registerKanbanHandlers(store),
    ...registerTasksHandlers(store),
    "agent_project.changed": (message: BackendMessageMap["agent_project.changed"]) =>
      publishAgentProjectChangedEvent(message.payload),
    ...registerTaskPlansHandlers(store),
    ...registerTaskPlanCommentsHandlers(store),
    ...registerPreviewFeedbackHandlers(store),
    ...registerWalkthroughsHandlers(store),
    ...registerReviewHandlers(store),
    ...registerWorkflowsHandlers(store),

    ...registerWorkspacesHandlers(store),
    ...registerRepositoriesHandlers(store),
    ...registerRepositorySetsHandlers(store),
    ...registerRepositoryBranchPoliciesHandlers(store),
    ...registerExecutorsHandlers(store),
    ...registerExecutorProfileHandlers(store),
    ...registerExecutorPrepareHandlers(store),
    ...registerSSHLaunchWarningHandlers(store),
    ...registerAgentsHandlers(store),
    ...registerTaskSessionHandlers(store),
    ...registerAvailableCommandsHandlers(store),
    ...registerSessionModeHandlers(store),
    ...registerSessionPollModeHandlers(store),
    ...registerAgentCapabilitiesHandlers(store),
    ...registerSessionModelsHandlers(store),
    ...registerSessionRouteHandlers(store),
    ...registerSessionMCPStatusHandlers(store),
    ...registerCopilotManagedPluginsWarningHandlers(store),
    ...registerSessionNoticeHandlers(store),
    ...registerSessionInfoHandlers(store),
    ...registerPromptSuggestionHandlers(store),
    ...registerSessionPendingActionHandlers(store),
    ...registerSessionWorkspaceRecoveryHandlers(store),
    ...registerSessionDeliveryStorageHandlers(store),
    ...registerSessionTodosHandlers(store),
    ...registerPromptUsageHandlers(store),
    ...registerBackgroundWorkHandlers(store),
    ...registerSubagentsHandlers(store),
    ...registerAgentSubscriptionHandlers(store),
    ...registerUsersHandlers(store),
    ...registerPromptsHandlers(store),
    ...registerSessionHostnamesHandlers(store),
    ...registerTerminalsHandlers(store),
    ...registerDiffsHandlers(store),
    ...messages.handlers,
    ...registerNotificationsHandlers(store),
    ...registerSecretsHandlers(store),
    ...registerGitStatusHandlers(store),
    ...registerSystemEventsHandlers(store),
    ...registerTurnsHandlers(store, messages.scheduler),
    ...registerTurnChangesHandlers(store),
    ...registerGitHubHandlers(store),
    ...registerGitLabHandlers(store),
    ...registerOfficeHandlers(store),
    ...registerRunHandlers(),
    ...registerCanvasesHandlers(store),
    ...registerSidebarGroupingHandlers(store),
    ...registerAutomationRunHandlers(store),
  };
  return { handlers, dispose: messages.dispose };
}
