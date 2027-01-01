"use client";

import { useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { useSessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import type { Message, TaskSession } from "@/lib/types/http";
import type { useSessionResumption } from "@/hooks/domains/session/use-session-resumption";
import { getSessionRecoveryRetry, SessionRecoveryFeedback } from "./ensure-session-error";
import { NewSessionDialog } from "./new-session-dialog";
import { isDynamicRouteRecoveryPending } from "@/lib/dynamic-route-recovery";
import { DynamicRouteRecovery } from "./chat/dynamic-route-recovery";
import { SessionRecoveryCard } from "./chat/session-recovery-card";
import {
  SessionRecoveryProvider,
  useSessionComposerRecovery,
} from "./chat/session-recovery-context";

const EMPTY_MESSAGES: Message[] = [];

export function PreviewRecoveryRegion({
  viewMode,
  session,
  archived,
  ownedByChat,
  taskId,
  workspaceId,
  resumption,
}: {
  viewMode: "session" | "plan";
  session: TaskSession | null;
  archived?: boolean;
  ownedByChat: boolean;
  taskId: string;
  workspaceId?: string | null;
  resumption: ReturnType<typeof useSessionResumption>;
}) {
  if (viewMode === "plan" && session && !archived && !session.is_passthrough)
    return (
      <PreviewPlanRecovery
        session={session}
        taskId={taskId}
        workspaceId={workspaceId}
        resumption={resumption}
      />
    );
  return (
    <PreviewRecoveryFeedback
      resumption={resumption}
      ownedByChat={ownedByChat}
      sessionId={session?.id ?? null}
      workspaceId={workspaceId}
    />
  );
}

function PreviewRecoveryFeedback({
  resumption,
  ownedByChat,
  sessionId,
  workspaceId,
}: {
  resumption: ReturnType<typeof useSessionResumption>;
  ownedByChat: boolean;
  sessionId?: string | null;
  workspaceId?: string | null;
}) {
  return (
    <SessionRecoveryFeedback
      {...resumption}
      ownedByChat={ownedByChat}
      sessionId={sessionId}
      workspaceId={workspaceId ?? null}
      onRetry={getSessionRecoveryRetry(resumption)}
      retryDisabled={
        resumption.resumptionState === "checking" || resumption.resumptionState === "resuming"
      }
    />
  );
}

/** Plan replaces the transcript, but retains the session's lower recovery region. */
export function PreviewPlanRecovery({
  session,
  taskId,
  workspaceId,
  resumption,
}: {
  session: TaskSession;
  taskId: string;
  workspaceId?: string | null;
  resumption: ReturnType<typeof useSessionResumption>;
}) {
  const messages = useAppStore(
    (state) =>
      state.messages.timelineBySession?.[session.id]?.readerMessages ??
      state.messages.bySession[session.id] ??
      EMPTY_MESSAGES,
  );
  return (
    <SessionRecoveryProvider session={session} messages={messages} taskId={taskId} enabled>
      <PlanRecoveryCard
        session={session}
        taskId={taskId}
        workspaceId={workspaceId}
        resumption={resumption}
      />
    </SessionRecoveryProvider>
  );
}

function PlanRecoveryCard({
  session,
  taskId,
  workspaceId,
  resumption,
}: {
  session: TaskSession;
  taskId: string;
  workspaceId?: string | null;
  resumption: ReturnType<typeof useSessionResumption>;
}) {
  const sessionId = session.id;
  const recovery = useSessionComposerRecovery(sessionId);
  const actions = useSessionRecoveryActions({
    taskId,
    sessionId,
    errorStamp: recovery?.model?.stamp,
  });
  const [newSessionOpen, setNewSessionOpen] = useState(false);
  const hasFeedback = resumption.error || resumption.notice || resumption.recoveryFailure;
  if (!recovery?.model && !hasFeedback && !isDynamicRouteRecoveryPending(session)) return null;
  return (
    <div className="shrink-0 min-h-0 min-w-0 p-2" data-testid="preview-plan-recovery">
      <DynamicRouteRecovery session={session} ownedByCard={Boolean(recovery?.model)} />
      {recovery?.model && (
        <SessionRecoveryCard
          model={recovery.model}
          actions={{ ...actions, busyAction: actions.busyAction ?? recovery.pending }}
          onNewSession={() => setNewSessionOpen(true)}
        />
      )}
      <PreviewRecoveryFeedback
        resumption={resumption}
        ownedByChat={Boolean(recovery?.model)}
        sessionId={sessionId}
        workspaceId={workspaceId}
      />
      <NewSessionDialog
        open={newSessionOpen}
        onOpenChange={setNewSessionOpen}
        taskId={taskId}
        workspaceId={workspaceId}
      />
    </div>
  );
}
