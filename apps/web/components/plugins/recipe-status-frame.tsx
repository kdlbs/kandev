"use client";

import { useSyncExternalStore, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@kandev/ui/empty";
import { Skeleton } from "@kandev/ui/skeleton";
import { cn } from "@kandev/ui/utils";
import type { PluginDataResource, PluginDataStatus } from "@kdlbs/plugin-sdk";
import { RecipeErrorAlert } from "./recipe-error-alert";
import { useTouchTargets } from "./use-touch-targets";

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
  return (
    <RecipeErrorAlert
      title={t("statusFrameErrorTitle")}
      description={t("statusFrameErrorDescription")}
      retryLabel={t("statusFrameRetry")}
      onRetry={() => void resource.refetch()}
    />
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
