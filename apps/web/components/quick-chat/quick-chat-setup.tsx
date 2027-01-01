"use client";

import { useCallback, useEffect, useId, useRef } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { QuickChatRepositoryInput } from "@/lib/api/domains/workspace-api";
import type { DeleteTaskParams } from "@/lib/api/domains/kanban-api";
import type { AgentProfileOption } from "@/lib/state/slices";
import { isSelectableAgentProfile } from "@/lib/state/slices/settings/types";
import type { QuickChatOpeningPayload, QuickChatSessionKind } from "@/lib/state/slices/ui/types";
import type { WorkspaceSourceRequest } from "@/lib/types/http-workspace-sources";
import type { TaskFormInputsHandle } from "@/components/task-create-dialog-types";
import type { FileAttachment } from "@/components/task/chat/file-attachment";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import {
  pendingCreationMatchesDraft,
  type PendingQuickChatCreation,
  type QuickChatDestination,
} from "./quick-chat-creation";
import { useQuickChatSources } from "./use-quick-chat-sources";
import { useQuickChatSetupEnvironment } from "./use-quick-chat-setup-environment";
import { QuickChatSetupLayout } from "./quick-chat-setup-layout";
import {
  buildOpeningPayload,
  hasUnavailableAttachment,
  isInvalidOpeningRequest,
} from "./quick-chat-setup-utils";

export type QuickChatSetupProps = {
  workspaceId: string;
  surface?: "home";
  kind: QuickChatSessionKind;
  canCreateConfigurationChat: boolean;
  defaultConfigProfileId?: string;
  pendingAgentId: string | null;
  configurationStarting: boolean;
  configurationError: string | null;
  quickChatError: string | null;
  pendingCreation: PendingQuickChatCreation | null;
  checkingCreation: boolean;
  onCheckCreation: () => Promise<void>;
  onRetryCreation: () => Promise<boolean>;
  onDeleteCreation: (options: DeleteTaskParams) => Promise<void>;
  draft: QuickChatSetupDraft;
  onDraftChange: (patch: Partial<QuickChatSetupDraft>) => boolean | void;
  onStartQuickChat: (
    agentId: string,
    repositories: QuickChatRepositoryInput[],
    payload: QuickChatOpeningPayload,
    capturedDraft: {
      destination?: QuickChatDestination;
      workspaceSources?: WorkspaceSourceRequest[];
      message: string;
      attachments: FileAttachment[];
    },
  ) => Promise<boolean>;
  onStartConfigChat: (agentId: string, payload: QuickChatOpeningPayload) => Promise<boolean>;
  onKindChange: (kind: QuickChatSessionKind) => void;
  onDiscardDraft: () => void;
  onRegisterDiscard: (discard: () => void) => () => void;
};

export type QuickChatSources = ReturnType<typeof useQuickChatSources>;

type QuickChatSetupProfileState = {
  profiles: AgentProfileOption[];
  hasAvailableAgent: boolean;
  selectedProfileId: string;
  selectedProfileEnabled: boolean;
  rememberedProfileInvalid: boolean;
};

function useQuickChatSetupProfile(
  { workspaceId, kind, defaultConfigProfileId, draft, surface }: QuickChatSetupProps,
  rememberedProfileId: string | null | undefined,
): QuickChatSetupProfileState {
  const dynamicRoutingEnabled = useFeature("dynamicAgentRouting");
  const profiles = useAppStore((state) => state.agentProfiles.items ?? []);
  const workspaceDefaultAgentId = useAppStore(
    (state) =>
      state.workspaces.items.find((workspace) => workspace.id === workspaceId)
        ?.default_agent_profile_id ?? "",
  );
  const isSelectable = (profileId: string | null | undefined) =>
    Boolean(
      profileId &&
      profiles.some(
        (profile) =>
          profile.id === profileId && isSelectableAgentProfile(profile, dynamicRoutingEnabled),
      ),
    );
  const rememberedProfileInvalid =
    kind === "chat" && Boolean(rememberedProfileId) && !isSelectable(rememberedProfileId);
  let fallbackProfileId = "";
  if (kind === "config") {
    fallbackProfileId = [defaultConfigProfileId, workspaceDefaultAgentId].find(isSelectable) ?? "";
  } else if (isSelectable(workspaceDefaultAgentId)) {
    fallbackProfileId = workspaceDefaultAgentId;
  } else if (surface === "home") {
    const choices = profiles.filter((profile) =>
      isSelectableAgentProfile(profile, dynamicRoutingEnabled),
    );
    if (choices.length === 1) fallbackProfileId = choices[0]!.id;
  }
  const preferredProfileId =
    kind === "chat" && isSelectable(rememberedProfileId) ? rememberedProfileId! : fallbackProfileId;
  const selectedProfileId = draft.agentProfileExplicit ? draft.agentProfileId : preferredProfileId;
  const selectedProfileEnabled = isSelectable(selectedProfileId);
  return {
    profiles,
    hasAvailableAgent: profiles.some((profile) =>
      isSelectableAgentProfile(profile, dynamicRoutingEnabled),
    ),
    selectedProfileId: surface === "home" && !selectedProfileEnabled ? "" : selectedProfileId,
    selectedProfileEnabled,
    rememberedProfileInvalid,
  };
}

function useQuickChatSetupActions(args: {
  kind: QuickChatSessionKind;
  draft: QuickChatSetupDraft;
  workspaceSources: WorkspaceSourceRequest[];
  destination?: QuickChatDestination;
  agentTriggerId?: string;
  profileEnabled: boolean;
  selectionInvalid: boolean;
  isStarting: boolean;
  pendingCreationBlocksSubmit: boolean;
  onStartQuickChat: QuickChatSetupProps["onStartQuickChat"];
  onStartConfigChat: QuickChatSetupProps["onStartConfigChat"];
}) {
  const formRef = useRef<TaskFormInputsHandle>(null);
  const submitLock = useRef(false);
  const chatSubmitKey = useAppStore((state) => state.userSettings.chatSubmitKey);
  const needsAgent = Boolean(args.agentTriggerId && !args.draft.agentProfileId);
  const composerSubmitDisabled =
    args.isStarting ||
    args.pendingCreationBlocksSubmit ||
    (!args.profileEnabled && !needsAgent) ||
    args.selectionInvalid ||
    hasUnavailableAttachment(args.draft.attachments);
  const promptReady = (formRef.current?.getValue() ?? args.draft.message).trim().length > 0;
  const canSubmit = promptReady && !composerSubmitDisabled;

  const handleSend = useCallback(async () => {
    if (submitLock.current || args.pendingCreationBlocksSubmit) return false;
    const message = formRef.current?.getValue() ?? args.draft.message;
    if (needsAgent && message.trim() && !args.isStarting) {
      document.getElementById(args.agentTriggerId!)?.click();
      return false;
    }
    const attachments = formRef.current?.getAttachments() ?? args.draft.attachments;
    if (
      isInvalidOpeningRequest({
        message,
        attachments,
        repositories: [],
        kind: args.kind,
        isStarting: args.isStarting,
        profileEnabled: args.profileEnabled,
        selectionInvalid: args.selectionInvalid,
      })
    )
      return false;

    const payload = buildOpeningPayload(message, attachments);
    submitLock.current = true;
    const accepted =
      args.kind === "config"
        ? await args.onStartConfigChat(args.draft.agentProfileId, payload)
        : await args.onStartQuickChat(args.draft.agentProfileId, [], payload, {
            message,
            attachments,
            destination: args.destination,
            workspaceSources: args.workspaceSources,
          });
    if (!accepted) submitLock.current = false;
    return accepted;
  }, [args, needsAgent]);

  const handlePromptKeyDown = useCallback(
    (event: React.KeyboardEvent) => {
      const hasSubmitModifier = event.metaKey || event.ctrlKey;
      if (
        event.key !== "Enter" ||
        event.shiftKey ||
        event.altKey ||
        event.repeat ||
        event.nativeEvent.isComposing ||
        event.keyCode === 229 ||
        (chatSubmitKey === "enter" ? hasSubmitModifier : !hasSubmitModifier)
      )
        return;
      event.preventDefault();
      void handleSend();
    },
    [chatSubmitKey, handleSend],
  );

  return { formRef, composerSubmitDisabled, canSubmit, handleSend, handlePromptKeyDown };
}

function useSetupAutoFocus(surface: QuickChatSetupProps["surface"]) {
  const usesTouchDrawer = useTouchDrawer();
  const { isMobile } = useResponsiveBreakpoint();
  return !usesTouchDrawer && (surface !== "home" || !isMobile);
}

function homePendingRetryMatches(args: {
  kind: QuickChatSessionKind;
  surface?: "home";
  pendingCreation: PendingQuickChatCreation | null;
  draft: QuickChatSetupDraft;
  workspaceSources: WorkspaceSourceRequest[];
  destination?: QuickChatDestination;
}) {
  const { kind, surface, pendingCreation, draft, workspaceSources, destination } = args;
  if (kind !== "chat" || surface !== "home" || pendingCreation?.state !== "unknown") {
    return false;
  }
  return pendingCreationMatchesDraft(pendingCreation, {
    agentProfileId: draft.agentProfileId,
    repositories: [],
    workspaceSources,
    destination,
    message: draft.message,
    attachments: draft.attachments,
  });
}

function setupEnvironmentNotice(
  draft: QuickChatSetupDraft,
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (draft.environmentNotice === "repository-worktree") {
    return t("chat:quickChatRepositoryUsesWorktree");
  }
  if (draft.environmentNotice === "folder-local") return t("task:folderOnlyExecutorSwitched");
  return undefined;
}

export function QuickChatSetup(props: QuickChatSetupProps) {
  const { workspaceId, kind, pendingAgentId, configurationStarting } = props;
  const autoFocus = useSetupAutoFocus(props.surface);
  const { t } = useTranslation();
  const isStarting =
    pendingAgentId !== null ||
    configurationStarting ||
    (props.surface === "home" && props.pendingCreation?.state === "submitting");
  const lastUsed = useAppStore(
    (state) => state.userSettings.quickChatLastUsedByWorkspace[workspaceId],
  );
  const profile = useQuickChatSetupProfile(props, lastUsed?.agentProfileId);
  const setup = useQuickChatSetupEnvironment({
    workspaceId,
    kind,
    agentProfileId: profile.selectedProfileId,
    draft: props.draft,
    lastUsed,
    isStarting,
    pendingCreation: Boolean(props.pendingCreation),
    onDraftChange: props.onDraftChange,
  });
  const resolvedDraft = {
    ...setup.resolvedDraft,
    agentProfileId: profile.selectedProfileId,
  };
  const triggerId = useId();
  const agentTriggerId = props.surface === "home" ? triggerId : undefined;
  const pendingCreation = props.pendingCreation;
  const retryMatchesDraft = homePendingRetryMatches({
    kind,
    surface: props.surface,
    pendingCreation,
    draft: resolvedDraft,
    workspaceSources: setup.workspaceSources,
    destination: setup.environment.destination,
  });
  const actions = useQuickChatSetupActions({
    agentTriggerId,
    kind,
    draft: resolvedDraft,
    workspaceSources: setup.workspaceSources,
    destination: setup.environment.destination,
    profileEnabled:
      profile.selectedProfileEnabled && (kind === "config" || setup.environment.ready),
    selectionInvalid: setup.selectionInvalid,
    isStarting,
    pendingCreationBlocksSubmit: kind === "chat" && Boolean(pendingCreation) && !retryMatchesDraft,
    onStartQuickChat: props.onStartQuickChat,
    onStartConfigChat: props.onStartConfigChat,
  });
  const handleDiscard = useCallback(() => {
    actions.formRef.current?.clearAttachments?.();
    props.onDiscardDraft();
  }, [actions.formRef, props.onDiscardDraft]);
  useEffect(() => props.onRegisterDiscard(handleDiscard), [handleDiscard, props.onRegisterDiscard]);

  const environmentNotice = setupEnvironmentNotice(props.draft, t);

  return (
    <QuickChatSetupLayout
      agentTriggerId={agentTriggerId}
      surface={props.surface}
      environment={setup.environment}
      environmentNotice={environmentNotice}
      workspaceId={workspaceId}
      kind={kind}
      canCreateConfigurationChat={props.canCreateConfigurationChat}
      configurationError={props.configurationError}
      quickChatError={props.quickChatError}
      pendingCreation={props.pendingCreation}
      checkingCreation={props.checkingCreation}
      onCheckCreation={props.onCheckCreation}
      onRetryCreation={props.onRetryCreation}
      onDeleteCreation={props.onDeleteCreation}
      draft={resolvedDraft}
      profiles={profile.profiles}
      hasAvailableAgent={profile.hasAvailableAgent}
      sources={setup.sources}
      formRef={actions.formRef}
      isStarting={isStarting}
      autoFocus={autoFocus}
      composerSubmitDisabled={actions.composerSubmitDisabled}
      canSubmit={actions.canSubmit}
      rememberedSetupUnavailable={Boolean(
        kind === "chat" &&
        (profile.rememberedProfileInvalid ||
          setup.sources.rememberedInvalid ||
          setup.environment.rememberedInvalid),
      )}
      onDraftChange={props.onDraftChange}
      onKindChange={props.onKindChange}
      handleSend={actions.handleSend}
      handlePromptKeyDown={actions.handlePromptKeyDown}
    />
  );
}
