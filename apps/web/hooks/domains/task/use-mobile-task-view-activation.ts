import { useEffect, useRef } from "react";
import { useOptionalPortForwardingVisibility } from "@/components/task/port-forwarding-visibility-provider";
import { consumeTaskPortForwardingActivation } from "@/lib/routing/client-router";
import type { CommittedTaskViewActivation } from "@/lib/routing/task-view-activation";
import type { MobileSessionPanel } from "@/lib/state/slices/ui/types";

export function useMobileTaskViewActivation({
  activation,
  taskId,
  sessionId,
  onSelect,
  focusContent,
}: {
  activation: CommittedTaskViewActivation | null | undefined;
  taskId: string | null;
  sessionId: string | null;
  onSelect: (panel: MobileSessionPanel) => void;
  focusContent: () => void;
}) {
  const applied = useRef<{ id: string; waitingForSession: boolean } | null>(null);
  const portForwarding = useOptionalPortForwardingVisibility();
  useEffect(() => {
    if (!activation?.destination || activation.taskId !== taskId) return;
    if (activation.id === applied.current?.id && !(sessionId && applied.current.waitingForSession))
      return;
    if (activation.destination === "port-forwarding") {
      if (portForwarding?.canToggle && consumeTaskPortForwardingActivation(activation.id)) {
        portForwarding.setDialogOpen(true);
      }
      return;
    }
    applied.current = { id: activation.id, waitingForSession: !sessionId };
    onSelect(activation.destination);
    focusContent();
  }, [activation, taskId, sessionId, onSelect, focusContent, portForwarding]);
}
