import { managedConversationBlocksQueueDelivery } from "@/lib/plugins/retained-managed-conversation";
import type { ChatPanelState } from "./use-chat-panel-state";

type QueueAutoDeliveryConditions = {
  needsRecovery: boolean;
  uncertainDelivery: boolean;
  executorUnavailable: boolean;
  isMoving: boolean;
  isRestarting: boolean;
};

export function blocksQueueAutoDelivery(
  panelState: ChatPanelState,
  conditions: QueueAutoDeliveryConditions,
): boolean {
  return (
    panelState.hasPendingClarification ||
    managedConversationBlocksQueueDelivery(panelState.task) ||
    Boolean(panelState.task?.queuedForStepId) ||
    panelState.session?.route_state === "action_required" ||
    conditions.needsRecovery ||
    conditions.uncertainDelivery ||
    conditions.executorUnavailable ||
    conditions.isMoving ||
    conditions.isRestarting
  );
}
