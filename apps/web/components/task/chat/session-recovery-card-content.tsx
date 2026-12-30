"use client";

import type { ReactNode, RefObject } from "react";
import Link from "@/components/routing/app-link";
import { useTranslation } from "react-i18next";
import { ActionButtons } from "./messages/action-message-actions";
import { ActionMessageDetails } from "./messages/action-message-details";
import { RecoveryActions, type RecoveryChoice } from "../recovery-actions";
import { SessionErrorDetails } from "../session-error-details";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { sessionRecoveryAction } from "./messages/action-message-recovery";
import { ManagedCloneRelocationConfirmation } from "./managed-clone-relocation-confirmation";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { isLocalStorageCause } from "@/lib/session-delivery-storage";
import { SessionThinkingRecovery } from "./session-thinking-recovery";
import { storageCauseFromError } from "@/lib/session-delivery-storage";
import type { SessionErrorDetailsField } from "@/lib/session-error-details";

type Props = {
  header: ReactNode;
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  choices: RecoveryChoice[];
  busy: boolean;
  busyAction: SessionRecoveryActions["busyAction"];
  preferred?: RecoveryChoice["kind"];
  blocked: boolean;
  workspaceRecovery: SessionRecoveryActions["workspaceRecovery"];
  workspaceRecoveryReadyApplies: boolean;
  workspaceRecoveryRelevant: boolean;
  workspaceRecoveryStatusCheck: SessionRecoveryActions["workspaceRecoveryStatusCheck"];
  authenticationRequired: boolean;
  authenticationGuidance: ReactNode;
  storageCause: ReturnType<typeof storageCauseFromError>;
  detailFields: readonly SessionErrorDetailsField[];
  details: string;
  taskId?: string;
  onCheckWorkspaceRecoveryStatus: () => void;
};

export function SessionRecoveryCardFrame({
  sessionId,
  recovering,
  cardRef,
  onRecoveryInteraction,
  children,
}: {
  sessionId: string;
  recovering: boolean;
  cardRef: RefObject<HTMLDivElement | null>;
  onRecoveryInteraction: (target: EventTarget | null) => void;
  children: ReactNode;
}) {
  return (
    <div
      ref={cardRef}
      id={`session-recovery-${sessionId}`}
      tabIndex={-1}
      data-testid="session-recovery-card"
      data-recovering={recovering}
      onClickCapture={(event) => onRecoveryInteraction(event.target)}
      className="max-h-[50dvh] min-h-0 min-w-0 overflow-y-auto overscroll-contain rounded-md border border-amber-500/35 bg-card"
    >
      {children}
    </div>
  );
}

export function SessionRecoveryCardContent({
  header,
  model,
  actions,
  choices,
  busy,
  busyAction,
  preferred,
  blocked,
  workspaceRecovery,
  workspaceRecoveryReadyApplies,
  workspaceRecoveryRelevant,
  workspaceRecoveryStatusCheck,
  authenticationRequired,
  authenticationGuidance,
  storageCause,
  detailFields,
  details,
  taskId,
  onCheckWorkspaceRecoveryStatus,
}: Props) {
  return (
    <>
      {header}
      <div className="min-w-0 bg-card px-3 pb-3 md:px-4 md:pb-4">
        <StorageSettingsLink cause={storageCause} />
        <SessionThinkingRecovery sessionId={model.sessionId} error={model.error} />
        {authenticationGuidance}
        <RecoveryActions
          actions={choices}
          busy={busy}
          busyAction={busyAction}
          preferred={preferred}
          blocked={blocked}
          workspaceRecovery={workspaceRecovery}
          workspaceRecoveryReadyApplies={workspaceRecoveryReadyApplies}
          workspaceRecoveryRepositoryName={actions.workspaceRecoveryRepositoryName}
          workspaceRecoveryStatusCheck={
            workspaceRecoveryRelevant ? workspaceRecoveryStatusCheck : "idle"
          }
          onCheckWorkspaceRecoveryStatus={onCheckWorkspaceRecoveryStatus}
        />
        <RecoveryCardDiagnosticDetails
          model={model}
          taskId={taskId}
          detailFields={detailFields}
          details={details}
          authenticationRequired={authenticationRequired}
        />
      </div>
    </>
  );
}

export function RecoveryCardRelocationDialog({
  model,
  actions,
  open,
  onOpenChange,
}: {
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  return (
    <ManagedCloneRelocationConfirmation
      open={open}
      targetKey={`${model.sessionId}:${actions.managedCloneRecoveryStamp ?? model.stamp ?? ""}`}
      onOpenChange={onOpenChange}
      onConfirm={() => actions.handleManagedCloneRelocation()}
      disabled={actions.busyAction !== null}
    />
  );
}

function RecoveryCardDiagnosticDetails({
  model,
  taskId,
  detailFields,
  details,
  authenticationRequired,
}: {
  model: ActiveSessionRecovery;
  taskId?: string;
  detailFields: readonly SessionErrorDetailsField[];
  details: string;
  authenticationRequired: boolean;
}) {
  return (
    <>
      <AdditionalActions model={model} taskId={taskId} />
      <div className="mt-3 min-w-0 border-t border-border pt-1 [&_pre]:bg-muted">
        <SessionErrorDetails structuredFields={detailFields}>{details}</SessionErrorDetails>
      </div>
      <RecoveryTranscriptDetails required={authenticationRequired} metadata={model.metadata} />
    </>
  );
}

function StorageSettingsLink({ cause }: { cause: ReturnType<typeof storageCauseFromError> }) {
  const { t } = useTranslation();
  if (!cause || !isLocalStorageCause(cause)) return null;
  return (
    <Link
      href="/settings/system/storage"
      data-testid="recovery-storage-settings-link"
      className={controlSizingClassName(
        "standard",
        "mt-2 inline-flex w-full cursor-pointer items-center justify-center rounded border border-border px-3 text-sm font-medium hover:bg-muted hover:underline focus-visible:ring-2 focus-visible:ring-ring md:w-auto",
      )}
    >
      {t("task:storageOpenSettings")}
    </Link>
  );
}

function AdditionalActions({ model, taskId }: { model: ActiveSessionRecovery; taskId?: string }) {
  if (model.kind !== "missing_pr_branch") return null;
  const actions =
    model.metadata?.actions?.filter(
      (action) =>
        !sessionRecoveryAction(action) &&
        action.type !== "archive_task" &&
        action.type !== "delete_task",
    ) ?? [];
  return <ActionButtons taskId={taskId} actions={actions} />;
}

function RecoveryTranscriptDetails({
  required,
  metadata,
}: {
  required: boolean;
  metadata: ActiveSessionRecovery["metadata"];
}) {
  if (required) return null;
  return (
    <ActionMessageDetails
      metadata={metadata ? { ...metadata, error_output: undefined } : undefined}
    />
  );
}
