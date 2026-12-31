"use client";

import { SubscriptionsMobileContent } from "./subscriptions-panel";
import { SubscriptionsMobileHeader } from "./subscriptions-panel-primitives";

export function SubscriptionsMobileArea({
  taskId,
  onClose,
}: {
  taskId: string | null;
  onClose: () => void;
}) {
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col" data-testid="subscriptions-mobile-panel">
      <SubscriptionsMobileHeader onClose={onClose} />
      <SubscriptionsMobileContent taskId={taskId} onTargetNavigate={onClose} />
    </div>
  );
}
