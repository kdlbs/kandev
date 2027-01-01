"use client";

import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import type { ActiveSessionRecovery } from "@/lib/active-session-recovery";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import type { WorkspaceRecoveryProjection } from "@/lib/types/http";
import { isDynamicRouteRecoveryPending } from "@/lib/dynamic-route-recovery";
import { resolveAuthenticationRecovery } from "@/lib/session-authentication-recovery";
import { ManagedCloneRelocationConfirmation } from "./managed-clone-relocation-confirmation";
import { useRecoveryChoices, useRecoveryPresentation } from "./session-recovery-model";
import { ProviderQuotaRecoveryBar, showsProviderQuotaBar } from "./provider-quota-recovery-bar";
import { recoveryAttemptOutcome } from "./provider-quota-outcome";
import { RecoveryHandoffDialog, useSessionTaskId } from "./recovery-handoff";
import { SessionRecoveryNotice, type RouteNotice } from "./session-recovery-notice";
import { useDynamicRouteActions } from "./use-dynamic-route-actions";
import { useRecoveryFocus } from "./use-recovery-focus";
import {
  automaticInspectionRetry,
  recoveryCardActions,
  useAutomaticRecoveryForSession,
  useRecoveryCardEffectiveActions,
  useRecoveryCardEnvironment,
  workspaceRecoveryMatchesModel,
} from "./session-recovery-card-state";

export function SessionRecoveryCard({
  model,
  actions,
  onNewSession,
}: {
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  onNewSession: () => void;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const [relocationConfirmationOpen, setRelocationConfirmationOpen] = useState(false);
  const [handoffProfileId, setHandoffProfileId] = useState<string | null>(null);
  const state = useRecoveryCardState({
    model,
    actions,
    onNewSession,
    onRelocateRequested: () => setRelocationConfirmationOpen(true),
  });
  const markRecoveryInteraction = useRecoveryFocus(
    ref,
    state.presentation.busyAction !== null,
    model.sessionId,
  );
  if (state.hidden) return null;
  const { presentation, choices, profileExists, effectiveActions, route, quotaBar } = state;
  const { busy, busyAction } = presentation;

  return (
    <div
      ref={ref}
      id={`session-recovery-${model.sessionId}`}
      tabIndex={-1}
      data-testid="session-recovery-card"
      data-recovering={busyAction !== null}
      onClickCapture={(event) => markRecoveryInteraction(event.target)}
      className="max-h-[50dvh] min-h-0 min-w-0 overflow-y-auto overscroll-contain rounded-md border border-border bg-card"
    >
      {quotaBar ? (
        <ProviderQuotaRecoveryBar
          model={model}
          title={presentation.copy.title}
          choices={choices}
          busy={busy}
          busyAction={busyAction}
          profileExists={profileExists}
          prerequisite={presentation.copy.prerequisite}
          details={effectiveActions.guardDetails ? (model.details ?? "") : presentation.details}
          outcome={state.outcome}
          onSelectHandoffProfile={setHandoffProfileId}
        />
      ) : (
        <SessionRecoveryNotice
          model={model}
          actions={effectiveActions}
          choices={choices}
          presentation={presentation}
          profileExists={profileExists}
          authentication={state.authentication}
          environmentLabel={state.environmentLabel}
          taskId={state.contextTaskId}
          workspace={state.workspace}
          route={route}
          outcome={state.outcome}
          onSelectHandoffProfile={setHandoffProfileId}
        />
      )}
      <ManagedCloneRelocationConfirmation
        open={relocationConfirmationOpen}
        targetKey={`${model.sessionId}:${actions.managedCloneRecoveryStamp ?? model.stamp ?? ""}`}
        onOpenChange={setRelocationConfirmationOpen}
        onConfirm={() => actions.handleManagedCloneRelocation()}
        disabled={actions.busyAction !== null}
      />
      {state.handoffTaskId && (
        <RecoveryHandoffDialog
          taskId={state.handoffTaskId}
          sessionId={model.sessionId}
          targetProfileId={handoffProfileId}
          onClose={() => setHandoffProfileId(null)}
        />
      )}
    </div>
  );
}

/** Gathers the card's recovery state; the card renders nothing when the workspace is healthy and no route is pending. */
function useRecoveryCardState({
  model,
  actions,
  onNewSession,
  onRelocateRequested,
}: {
  model: ActiveSessionRecovery;
  actions: SessionRecoveryActions;
  onNewSession: () => void;
  onRelocateRequested: () => void;
}) {
  const { t } = useTranslation();
  const { profileExists, environmentLabel } = useRecoveryCardEnvironment(model.sessionId);
  const projectionMatchesModel = workspaceRecoveryMatchesModel(model, actions.workspaceRecovery);
  const { context, automaticRecovery } = useAutomaticRecoveryForSession(model.sessionId);
  const { effectiveActions } = useRecoveryCardEffectiveActions(model.sessionId, actions);
  const { recoveryActions, quotaActions } = recoveryCardActions(
    effectiveActions,
    projectionMatchesModel,
    automaticRecovery,
  );
  const choices = useRecoveryChoices({
    model,
    actions: recoveryActions,
    profileExists,
    onNewSession,
    onRelocateRequested,
    onInspectionRetry: automaticInspectionRetry(automaticRecovery, effectiveActions),
  });
  const presentation = useRecoveryPresentation(model, recoveryActions, context);
  const authentication = resolveAuthenticationRecovery(model.error?.causes, model.metadata);
  const workspace = recoveryCardWorkspaceState(
    model,
    effectiveActions,
    projectionMatchesModel,
    choices,
  );
  const route = useRouteNotice(model.sessionId);
  const quotaBar = showsRecoveryQuotaBar({
    model,
    recoveryActions,
    choices,
    authenticationRequired: authentication.required,
    route,
    workspace,
  });
  const contextTaskId = context?.taskId;
  const handoffTaskId = useSessionTaskId(model.sessionId) ?? contextTaskId;
  return {
    hidden: Boolean(projectionMatchesModel && actions.workspaceRecovery?.agent_ready && !route),
    presentation,
    choices,
    profileExists,
    environmentLabel,
    effectiveActions,
    authentication,
    workspace,
    route,
    quotaBar,
    outcome: recoveryAttemptOutcome(quotaActions, t),
    contextTaskId,
    handoffTaskId,
  };
}

/** The route notice while a dynamic route is pending for the session, otherwise null. */
function useRouteNotice(sessionId: string): RouteNotice | null {
  const routeSession = useAppStore((state) => state.taskSessions.items[sessionId]);
  const routePending = isDynamicRouteRecoveryPending(routeSession ?? null);
  const routeActions = useDynamicRouteActions(routePending ? routeSession : null);
  if (!routePending || !routeSession) return null;
  return {
    session: routeSession,
    pendingAction: routeActions.pendingAction,
    choices: routeActions.choices,
  };
}

/** The provider quota bar owns the card only when no other notice, route or workspace recovery does. */
function showsRecoveryQuotaBar(input: {
  model: ActiveSessionRecovery;
  recoveryActions: ReturnType<typeof recoveryCardActions>["recoveryActions"];
  choices: ReturnType<typeof useRecoveryChoices>;
  authenticationRequired: boolean;
  route: RouteNotice | null;
  workspace: ReturnType<typeof recoveryCardWorkspaceState>;
}) {
  return (
    !input.authenticationRequired &&
    !input.route &&
    !recoveryOwnsWorkspace(input.workspace) &&
    showsProviderQuotaBar(input.model, input.recoveryActions, input.choices)
  );
}

function recoveryCardWorkspaceState(
  model: ActiveSessionRecovery,
  actions: SessionRecoveryActions,
  projectionMatchesModel: boolean,
  choices: ReturnType<typeof useRecoveryChoices>,
) {
  return {
    projectionMatchesModel,
    relevant: isWorkspaceRecoveryRelevant(model, actions, projectionMatchesModel, choices),
    forActions: workspaceRecoveryForProgress(actions.workspaceRecovery, projectionMatchesModel),
  };
}

function recoveryOwnsWorkspace(workspace: ReturnType<typeof recoveryCardWorkspaceState>) {
  return workspace.relevant || Boolean(workspace.forActions);
}

function workspaceRecoveryForProgress(
  projection: SessionRecoveryActions["workspaceRecovery"],
  projectionMatchesModel: boolean,
): WorkspaceRecoveryProjection | null | undefined {
  return projectionMatchesModel || projection?.runner_live ? projection : null;
}

function isWorkspaceRecoveryRelevant(
  model: ActiveSessionRecovery,
  actions: SessionRecoveryActions,
  projectionMatchesModel: boolean,
  choices: ReturnType<typeof useRecoveryChoices>,
) {
  return (
    model.kind === "managed_clone_relocation_required" ||
    Boolean(actions.managedCloneRecoveryStamp) ||
    projectionMatchesModel ||
    choices.some((choice) => choice.kind === "relocate_and_resume")
  );
}
