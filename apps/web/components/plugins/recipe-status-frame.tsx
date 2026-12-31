"use client";

import { useSyncExternalStore, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Alert, AlertDescription, AlertTitle } from "@kandev/ui/alert";
import { Button } from "@kandev/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@kandev/ui/empty";
import { Skeleton } from "@kandev/ui/skeleton";
import { cn } from "@kandev/ui/utils";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { PluginDataResource, PluginDataStatus } from "@kdlbs/plugin-sdk";

export type RecipeAgentStatus = PluginDataStatus & { stateLabel: string };

export type RecipeStatusFrameProps = {
  resource: PluginDataResource<PluginDataStatus | null>;
  onStart: () => void;
  children: (status: RecipeAgentStatus) => ReactNode;
};

const STATE_LABEL_KEYS: Record<PluginDataStatus["state"], string> = {
  CREATED: "statusFrameStateCreated",
  STARTING: "statusFrameStateStarting",
  RUNNING: "statusFrameStateRunning",
  IDLE: "statusFrameStateIdle",
  WAITING_FOR_INPUT: "statusFrameStateWaitingForInput",
  COMPLETED: "statusFrameStateCompleted",
  FAILED: "statusFrameStateFailed",
  CANCELLED: "statusFrameStateCancelled",
  UNKNOWN: "statusFrameStateUnknown",
};

function useTouchTargets() {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  return isMobile || !isFinePointer;
}

function StatusLoading() {
  return (
    <div className="flex flex-col gap-2" aria-busy="true">
      <Skeleton className="h-5 w-36" />
      <Skeleton className="h-20 w-full" />
    </div>
  );
}

function StatusEmpty({ onStart }: { onStart: () => void }) {
  const { t } = useTranslation("plugins");
  const touchTargets = useTouchTargets();
  return (
    <Empty>
      <EmptyHeader>
        <EmptyTitle>{t("statusFrameEmptyTitle")}</EmptyTitle>
        <EmptyDescription>{t("statusFrameEmptyDescription")}</EmptyDescription>
      </EmptyHeader>
      <EmptyContent>
        <Button onClick={onStart} className={cn(touchTargets && "min-h-11")}>
          {t("statusFrameStartChat")}
        </Button>
      </EmptyContent>
    </Empty>
  );
}

function StatusError({ resource }: { resource: PluginDataResource<PluginDataStatus | null> }) {
  const { t } = useTranslation("plugins");
  const touchTargets = useTouchTargets();
  return (
    <Alert variant="destructive">
      <AlertTitle>{t("statusFrameErrorTitle")}</AlertTitle>
      <AlertDescription className="flex flex-col items-start gap-2">
        <span>{t("statusFrameErrorDescription")}</span>
        <Button
          variant="outline"
          size="sm"
          className={cn(touchTargets && "min-h-11")}
          onClick={() => void resource.refetch()}
        >
          {t("statusFrameRetry")}
        </Button>
      </AlertDescription>
    </Alert>
  );
}

export function RecipeStatusFrame({ resource, onStart, children }: RecipeStatusFrameProps) {
  const { t } = useTranslation("plugins");
  const snapshot = useSyncExternalStore(
    resource.subscribe,
    resource.getSnapshot,
    resource.getSnapshot,
  );
  const status = snapshot.kind === "ready" ? snapshot.value : null;
  const agent = status ? status.agentLabel.trim() || t("statusFrameDefaultAgent") : "";
  const stateLabel = status ? t(STATE_LABEL_KEYS[status.state] ?? "statusFrameStateUnknown") : "";
  const childStatus = status ? { ...status, stateLabel } : null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("statusFrameLabel")}>
      <span className="sr-only" role="status" aria-live="polite" aria-atomic="true">
        {status ? t("statusFrameAnnouncement", { agent, state: stateLabel }) : ""}
      </span>
      {snapshot.kind === "loading" ? <StatusLoading /> : null}
      {snapshot.kind === "error" ? <StatusError resource={resource} /> : null}
      {snapshot.kind === "ready" && !snapshot.value ? <StatusEmpty onStart={onStart} /> : null}
      {childStatus ? children(childStatus) : null}
    </section>
  );
}
