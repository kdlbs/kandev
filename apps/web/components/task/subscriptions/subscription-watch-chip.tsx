"use client";

import { forwardRef, useLayoutEffect, useRef, useState } from "react";
import { IconAlertCircle, IconBell } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useTaskSubscriptions } from "@/hooks/domains/task/use-task-subscriptions";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { AgentSubscription } from "@/lib/api/domains/agent-subscriptions-api";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { generateUUID } from "@/lib/uuid";
import { selectAgentSubscriptionWatching } from "@/lib/state/slices/agent-subscriptions/agent-subscriptions-slice";
import { cn } from "@/lib/utils";
import { COMPOSER_STATUS_ACTION_CLASS } from "../chat/composer-status-item";
import { RemoveSubscriptionDialog } from "./subscriptions-panel-primitives";
import { SubscriptionWatchSummary } from "./subscription-watch-summary";
import { WatchInspectionDrawer, WatchSummarySurface } from "./subscription-watch-surfaces";

type WatchChipProps = {
  taskId: string | null;
  sessionId: string | null;
  onRequestComposerFocus?: () => void;
};

export function SubscriptionWatchChip(props: WatchChipProps) {
  if (!props.taskId || !props.sessionId) return null;
  return (
    <SessionWatchChip
      key={`${props.taskId}:${props.sessionId}`}
      {...props}
      taskId={props.taskId}
      sessionId={props.sessionId}
    />
  );
}

function SessionWatchChip({
  taskId,
  sessionId,
  onRequestComposerFocus,
}: WatchChipProps & { taskId: string; sessionId: string }) {
  const work = useTaskSubscriptions(taskId);
  const rows = selectAgentSubscriptionWatching(work.data, sessionId);
  const activeTaskId = useAppStore((state) => state.tasks.activeTaskId);
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touch = isMobile || !isFinePointer;
  const [open, setOpen] = useState(false);
  const [inspection, setInspection] = useState(false);
  const [selected, setSelected] = useState<AgentSubscription | null>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const navigating = useRef(false);
  const ownsFocus = useRef(false);
  const visible = rows.length > 0 || (work.error && !work.hasSnapshot);
  useLayoutEffect(() => {
    if (!visible && !open && !inspection && ownsFocus.current) {
      ownsFocus.current = false;
      onRequestComposerFocus?.();
    }
  }, [visible, open, inspection, onRequestComposerFocus]);
  const restoreFocus = (event: Event) => {
    event.preventDefault();
    if (navigating.current) {
      navigating.current = false;
      return;
    }
    if (trigger.current && visible) trigger.current.focus();
    else onRequestComposerFocus?.();
  };
  const viewAll = () => {
    navigating.current = true;
    setOpen(false);
    const dock = useDockviewStore.getState();
    if (!touch && dock.api && activeTaskId === taskId) {
      dock.addSubscriptionsPanel({ inCenter: true });
      dock.api.getPanel("subscriptions")?.api.updateParameters({ watchingRequest: generateUUID() });
    } else setInspection(true);
  };
  if (!visible && !open && !inspection) return null;
  return (
    <>
      <WatchSummarySurface
        touch={touch}
        open={open}
        onOpenChange={(value) => {
          if (!selected) setOpen(value);
        }}
        trigger={
          <WatchTrigger
            ref={trigger}
            onFocus={() => {
              ownsFocus.current = true;
            }}
            onBlur={() => {
              ownsFocus.current = false;
            }}
            visible={visible}
            open={open}
            error={work.error}
            count={rows.length}
          />
        }
        onCloseAutoFocus={restoreFocus}
      >
        <SubscriptionWatchSummary
          rows={rows}
          work={work}
          touch={touch}
          onViewAll={viewAll}
          onClose={() => setOpen(false)}
          onRemove={setSelected}
        />
      </WatchSummarySurface>
      <RemoveSubscriptionDialog
        subscription={selected}
        onOpenChange={(value) => {
          if (!value) setSelected(null);
        }}
        onConfirm={() => {
          if (selected) void work.remove(selected.id);
          setSelected(null);
        }}
      />
      <WatchInspectionDrawer
        taskId={taskId}
        open={inspection}
        onOpenChange={setInspection}
        onCloseAutoFocus={restoreFocus}
      />
    </>
  );
}

const WatchTrigger = forwardRef<
  HTMLButtonElement,
  {
    visible: boolean;
    open: boolean;
    error: boolean;
    count: number;
  } & React.ComponentPropsWithoutRef<"button">
>(function WatchTrigger({ visible, open, error, count, ...props }, ref) {
  const { t } = useTranslation();
  const countLabel = count
    ? t("task:subscriptions.watchCount", { count })
    : t("task:subscriptions.title");
  const label = error ? `${countLabel}. ${t("task:subscriptions.loadError")}` : countLabel;
  return (
    <button
      {...props}
      ref={ref}
      type="button"
      aria-hidden={!visible || undefined}
      tabIndex={visible ? undefined : -1}
      data-testid="subscription-watch-chip"
      aria-expanded={open}
      aria-label={label}
      className={cn(
        COMPOSER_STATUS_ACTION_CLASS,
        "min-w-0 max-w-full",
        !visible && "invisible pointer-events-none",
        open && "bg-muted text-foreground ring-1 ring-foreground/10",
      )}
    >
      {error ? <IconAlertCircle aria-hidden /> : <IconBell aria-hidden />}
      <span aria-live="polite" className="truncate">
        {count
          ? t("task:subscriptions.watchingCount", { count: count })
          : t("task:subscriptions.title")}
      </span>
    </button>
  );
});
