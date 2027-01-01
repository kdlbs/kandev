"use client";

import { useCallback, useState, useLayoutEffect, useRef } from "react";
import { useTranslation } from "react-i18next";
import { IconPlus } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import type { FileAttachment } from "@/components/task/chat/file-attachment";
import type { AgentProfileOption } from "@/lib/state/slices";
import { TaskFormInputs } from "@/components/task-create-dialog-selectors";
import { useExecutorHint } from "@/components/task-create-dialog-options";
import { MixedRepositoryChips } from "@/components/task-create-dialog-mixed-repository-chips";
import type { TaskFormInputsHandle } from "@/components/task-create-dialog-types";
import type { QuickChatSessionKind } from "@/lib/state/slices/ui/types";
import { ConfigurationChatAction } from "./configuration-chat-action";
import { QuickChatEnvironmentAction } from "./quick-chat-environment-action";
import { QuickChatCreationStatus } from "./quick-chat-creation-status";
import { HomeQuickChatCreationStatus } from "./quick-chat-home-creation-status";
import { QuickChatHomeExamples } from "./quick-chat-home-examples";
import {
  QuickChatSetupError,
  QuickChatSendButton,
  QuickChatAgentField,
} from "./quick-chat-setup-fields";
import type { QuickChatSetupProps, QuickChatSources } from "./quick-chat-setup";
import type { QuickChatSetupDraft } from "./use-quick-chat-setup-draft";
import type { PendingQuickChatCreation } from "./quick-chat-creation";
import type { useQuickChatEnvironment } from "./use-quick-chat-environment";
import { focusHomeComposer } from "@/lib/plugins/chat-card-focus";

type QuickChatSetupLayoutProps = {
  agentTriggerId?: string;
  surface?: QuickChatSetupProps["surface"];
  environment: ReturnType<typeof useQuickChatEnvironment>;
  environmentNotice?: string;
  workspaceId: string;
  kind: QuickChatSessionKind;
  canCreateConfigurationChat: boolean;
  configurationError: string | null;
  quickChatError: string | null;
  pendingCreation: PendingQuickChatCreation | null;
  checkingCreation: boolean;
  onCheckCreation: QuickChatSetupProps["onCheckCreation"];
  onRetryCreation: QuickChatSetupProps["onRetryCreation"];
  onDeleteCreation: QuickChatSetupProps["onDeleteCreation"];
  draft: QuickChatSetupDraft;
  profiles: AgentProfileOption[];
  hasAvailableAgent: boolean;
  sources: QuickChatSources;
  rememberedSetupUnavailable: boolean;
  formRef: React.RefObject<TaskFormInputsHandle | null>;
  isStarting: boolean;
  autoFocus: boolean;
  composerSubmitDisabled: boolean;
  canSubmit: boolean;
  onDraftChange: QuickChatSetupProps["onDraftChange"];
  onKindChange: QuickChatSetupProps["onKindChange"];
  handleSend: () => Promise<boolean>;
  handlePromptKeyDown: (event: React.KeyboardEvent) => void;
};

function QuickChatConfigurationSourcesButton() {
  const { t } = useTranslation();
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      disabled
      aria-label={t("task:addToWorkspace")}
      data-testid="add-repository"
      className="h-7 w-7 shrink-0 [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:w-11"
    >
      <IconPlus className="h-4 w-4" aria-hidden />
    </Button>
  );
}

function QuickChatComposerContext({
  kind,
  sources,
  sourceActionTarget,
}: Pick<QuickChatSetupLayoutProps, "kind" | "sources"> & {
  sourceActionTarget: HTMLElement | null;
}) {
  const { t } = useTranslation();
  if (kind === "config") {
    return (
      <div role="status" className="text-xs font-medium text-muted-foreground">
        {t("chat:configurationChat")}
      </div>
    );
  }
  return (
    <div className="contents" data-testid="quick-chat-repository-chips">
      <MixedRepositoryChips
        {...sources.sourcePickerProps}
        sourceActionPlacement="toolbar"
        sourceActionTarget={sourceActionTarget}
      />
    </div>
  );
}

function QuickChatToolbarLeadingActions({
  kind,
  registerSourceActionTarget,
}: {
  kind: QuickChatSessionKind;
  registerSourceActionTarget: (element: HTMLDivElement | null) => void;
}) {
  if (kind === "config") return <QuickChatConfigurationSourcesButton />;
  return (
    <div
      ref={registerSourceActionTarget}
      className="contents"
      data-testid="quick-chat-source-toolbar-action"
    />
  );
}

function QuickChatToolbarAttachmentActions({
  kind,
  environment,
  isStarting,
  pendingCreation,
  canCreateConfigurationChat,
  onDraftChange,
  onKindChange,
}: Pick<
  QuickChatSetupLayoutProps,
  | "kind"
  | "environment"
  | "isStarting"
  | "pendingCreation"
  | "canCreateConfigurationChat"
  | "onDraftChange"
  | "onKindChange"
>) {
  const { t } = useTranslation();
  return (
    <>
      {kind === "chat" && environment.visible ? (
        <QuickChatEnvironmentAction
          options={environment.options}
          value={environment.profile?.id ?? ""}
          placeholder={t("chat:quickChatEnvironmentChoose")}
          disabled={isStarting || !!pendingCreation}
          onValueChange={(profileId) => {
            const selected = environment.profiles.find((profile) => profile.id === profileId);
            if (!selected) return;
            onDraftChange({
              destination: { executorId: selected.executor_id, profileId: selected.id },
              destinationExplicit: true,
              environmentNotice: undefined,
            });
          }}
        />
      ) : null}
      {canCreateConfigurationChat ? (
        <ConfigurationChatAction
          checked={kind === "config"}
          disabled={isStarting}
          onCheckedChange={(checked) => onKindChange(checked ? "config" : "chat")}
        />
      ) : null}
    </>
  );
}

function QuickChatToolbarActions({
  agentTriggerId,
  kind,
  profiles,
  draft,
  isStarting,
  canSubmit,
  onDraftChange,
  handleSend,
}: Pick<
  QuickChatSetupLayoutProps,
  | "agentTriggerId"
  | "kind"
  | "profiles"
  | "draft"
  | "isStarting"
  | "canSubmit"
  | "onDraftChange"
  | "handleSend"
>) {
  return (
    <div className="flex min-w-0 shrink items-center gap-1">
      <QuickChatAgentField
        triggerId={agentTriggerId}
        kind={kind}
        profiles={profiles}
        draft={draft}
        disabled={isStarting}
        onDraftChange={onDraftChange}
        compact
      />
      <QuickChatSendButton
        disabled={!canSubmit || isStarting}
        busy={isStarting}
        onClick={handleSend}
      />
    </div>
  );
}

function environmentProfileGuidance(
  environment: QuickChatSetupLayoutProps["environment"],
  t: ReturnType<typeof useTranslation>["t"],
) {
  if (!environment.profileSelectionRequired) return undefined;
  if (environment.failure === "missing-profile") {
    return t("chat:quickChatExecutorProfileMissing");
  }
  if (environment.failure === "unavailable") {
    return t("chat:quickChatExecutorUnavailable");
  }
  if (environment.failure === "ambiguous-profile" && !environment.visible) {
    return t("chat:quickChatExecutorProfileAmbiguous");
  }
  return environment.visible
    ? t("chat:quickChatEnvironmentProfileRequired")
    : t("chat:quickChatExecutorUnavailable");
}

function QuickChatSetupNotices({
  kind,
  environment,
  rememberedSourceUnavailable,
  environmentNotice,
  helperText,
  validationMessage,
}: {
  kind: QuickChatSessionKind;
  environment: QuickChatSetupLayoutProps["environment"];
  rememberedSourceUnavailable: boolean;
  environmentNotice?: string;
  helperText: string | null;
  validationMessage?: string;
}) {
  const { t } = useTranslation();
  if (!hasSetupNotice(kind, environment, environmentNotice, helperText, validationMessage))
    return null;
  const profileGuidance = environmentProfileGuidance(environment, t);
  return (
    <div className="space-y-1 px-2 pt-1 text-xs text-muted-foreground">
      {environmentNotice ? (
        <p role="status" data-testid="quick-chat-environment-notice">
          {environmentNotice}
        </p>
      ) : null}
      {profileGuidance ? (
        <p role="status" data-testid="quick-chat-environment-profile-required">
          {profileGuidance}
        </p>
      ) : null}
      {environment.failed && !environment.loading ? (
        <p role="status" data-testid="quick-chat-environment-unavailable">
          {t("chat:quickChatExecutorUnavailable")}
        </p>
      ) : null}
      {environment.selectedDisabledReason ? (
        <p role="status" data-testid="quick-chat-environment-incompatible">
          {environment.selectedDisabledReason}
        </p>
      ) : null}
      {validationMessage &&
      !(
        rememberedSourceUnavailable &&
        validationMessage === t("chat:quickChatRememberedSetupUnavailable")
      ) ? (
        <p role="status" data-testid="quick-chat-source-validation">
          {validationMessage}
        </p>
      ) : null}
      {helperText ? <p data-testid="quick-chat-environment-hint">{helperText}</p> : null}
    </div>
  );
}

function hasSetupNotice(
  kind: QuickChatSessionKind,
  environment: QuickChatSetupLayoutProps["environment"],
  environmentNotice: string | undefined,
  helperText: string | null,
  validationMessage: string | undefined,
) {
  if (kind !== "chat") return false;
  return Boolean(
    environmentNotice ||
    helperText ||
    validationMessage ||
    environment.profileSelectionRequired ||
    environment.selectedDisabledReason ||
    (environment.failed && !environment.loading),
  );
}

function useQuickChatSourceHelperText(
  environment: QuickChatSetupLayoutProps["environment"],
  sources: QuickChatSources,
) {
  const resolvedHint = useExecutorHint(
    environment.executors,
    environment.profile?.executor_id ?? "",
    sources.repositoryCount,
    sources.sourceCount,
    sources.folderCount,
  );
  return sources.sourceCount > 0 ? resolvedHint : null;
}

function QuickChatHomeExamplesRow({
  workspaceId,
  message,
  hasAvailableAgent,
  formRef,
}: {
  workspaceId: string;
  message: string;
  hasAvailableAgent: boolean;
  formRef: React.RefObject<TaskFormInputsHandle | null>;
}) {
  return (
    <QuickChatHomeExamples
      workspaceId={workspaceId}
      message={message}
      hasAvailableAgent={hasAvailableAgent}
      onSelect={(nextMessage) => {
        formRef.current?.setValue(nextMessage);
        focusHomeComposer();
      }}
    />
  );
}

function QuickChatSetupComposer(props: QuickChatSetupLayoutProps) {
  const {
    workspaceId,
    surface,
    kind,
    canCreateConfigurationChat,
    draft,
    hasAvailableAgent,
    sources,
    environment,
    environmentNotice,
    pendingCreation,
    formRef,
    isStarting,
    autoFocus,
    composerSubmitDisabled,
    onDraftChange,
    onKindChange,
    handleSend,
    handlePromptKeyDown,
  } = props;
  const { t } = useTranslation();
  const [sourceActionTarget, setSourceActionTarget] = useState<HTMLElement | null>(null);
  const handleDescriptionValueChange = useCallback(
    (message: string) => onDraftChange({ message }),
    [onDraftChange],
  );
  const handleAttachmentsChange = useCallback(
    (attachments: FileAttachment[]) => onDraftChange({ attachments }),
    [onDraftChange],
  );
  const helperText = useQuickChatSourceHelperText(environment, sources);

  return (
    <>
      <TaskFormInputs
        workspaceId={workspaceId}
        isSessionMode
        quickChatComposer
        autoFocus={autoFocus}
        initialDescription={draft.message}
        initialAttachments={draft.attachments}
        onDescriptionChange={() => {}}
        onDescriptionValueChange={handleDescriptionValueChange}
        onAttachmentsChange={handleAttachmentsChange}
        onKeyDown={handlePromptKeyDown}
        descriptionValueRef={formRef}
        disabled={isStarting}
        composerSubmitDisabled={composerSubmitDisabled}
        placeholder={t(
          surface === "home" ? "settings:workspaceHomePrompt" : "task:writeAPromptForTheAgent",
        )}
        onComposerSubmit={handleSend}
        toolbarLeadingActions={
          <QuickChatToolbarLeadingActions
            kind={kind}
            registerSourceActionTarget={setSourceActionTarget}
          />
        }
        toolbarAttachmentActions={
          <QuickChatToolbarAttachmentActions
            kind={kind}
            environment={environment}
            isStarting={isStarting}
            pendingCreation={pendingCreation}
            canCreateConfigurationChat={canCreateConfigurationChat}
            onDraftChange={onDraftChange}
            onKindChange={onKindChange}
          />
        }
        contextLeadingContent={
          <QuickChatComposerContext
            kind={kind}
            sources={sources}
            sourceActionTarget={sourceActionTarget}
          />
        }
        hideEmptyContextRow={kind === "chat" && sources.sourceCount === 0}
        toolbarActions={<QuickChatToolbarActions {...props} />}
      />
      {surface === "home" ? (
        <QuickChatHomeExamplesRow
          workspaceId={workspaceId}
          message={draft.message}
          hasAvailableAgent={hasAvailableAgent}
          formRef={formRef}
        />
      ) : null}
      <QuickChatSetupNotices
        kind={kind}
        environment={environment}
        rememberedSourceUnavailable={sources.rememberedInvalid}
        environmentNotice={environmentNotice}
        helperText={helperText}
        validationMessage={sources.validationMessage}
      />
    </>
  );
}

export function QuickChatSetupLayout(props: QuickChatSetupLayoutProps) {
  const {
    kind,
    configurationError,
    quickChatError,
    pendingCreation,
    checkingCreation,
    onCheckCreation,
    onRetryCreation,
    onDeleteCreation,
  } = props;
  const { t } = useTranslation();
  let resolvedEnvironmentNotice: string | undefined;
  if (props.draft.environmentNotice === "repository-worktree") {
    resolvedEnvironmentNotice = t("chat:quickChatRepositoryUsesWorktree");
  } else if (props.draft.environmentNotice === "folder-local") {
    resolvedEnvironmentNotice = t("task:folderOnlyExecutorSwitched");
  }
  if (props.surface === "home") return <QuickChatInlineLayout {...props} />;

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-popover" data-testid="quick-chat-setup">
      <div
        className="min-h-0 flex-1 overflow-y-auto px-4 py-5 sm:px-8 sm:py-8"
        data-testid="quick-chat-setup-scroll"
      >
        <div className="mx-auto flex min-h-full w-full max-w-2xl flex-col justify-center gap-5">
          <h2 className="text-lg font-semibold" data-testid="quick-chat-introduction">
            {t("chat:quickChatIntro")}
          </h2>
          {kind === "chat" && props.rememberedSetupUnavailable ? (
            <p
              role="status"
              className="rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm"
              data-testid="quick-chat-remembered-setup-notice"
            >
              {t("chat:quickChatRememberedSetupUnavailable")}
            </p>
          ) : null}
          <QuickChatSetupComposer {...props} environmentNotice={resolvedEnvironmentNotice} />
          <QuickChatSetupError error={kind === "config" ? configurationError : quickChatError} />
          {kind === "chat" ? (
            <QuickChatCreationStatus
              pending={pendingCreation}
              checking={checkingCreation}
              onCheck={() => void onCheckCreation()}
              onRetry={() => void onRetryCreation()}
              onDelete={(options) => void onDeleteCreation(options)}
            />
          ) : null}
        </div>
      </div>
    </div>
  );
}

function HomeCreationStatus(props: QuickChatSetupLayoutProps) {
  const { pendingCreation, checkingCreation, onCheckCreation, onRetryCreation, onDeleteCreation } =
    props;
  if (!pendingCreation || pendingCreation.state === "submitting") return null;
  if (pendingCreation.state === "unknown") {
    return (
      <HomeQuickChatCreationStatus
        checking={checkingCreation}
        onRetry={() => void onRetryCreation()}
      />
    );
  }
  return (
    <QuickChatCreationStatus
      pending={pendingCreation}
      checking={checkingCreation}
      onCheck={() => void onCheckCreation()}
      onRetry={() => void onRetryCreation()}
      onDelete={(options) => void onDeleteCreation(options)}
    />
  );
}

function QuickChatInlineLayout(props: QuickChatSetupLayoutProps) {
  const { pendingCreation, quickChatError, isStarting } = props;
  const feedback = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (props.autoFocus && quickChatError && !isStarting && !pendingCreation) {
      feedback.current?.parentElement?.querySelector("textarea")?.focus({ preventScroll: true });
    }
  }, [isStarting, pendingCreation, props.autoFocus, quickChatError]);
  useLayoutEffect(() => {
    const element = feedback.current;
    if (!element || !quickChatError) return;
    const column = element.closest<HTMLElement>("[data-home-column]");
    if (!column) return;
    const place = () => column.style.setProperty("--home-error", `${element.offsetHeight}px`);
    place();
    const observer = new ResizeObserver(place);
    observer.observe(element);
    return () => {
      observer.disconnect();
      column.style.removeProperty("--home-error");
    };
  }, [quickChatError]);
  return (
    <div className="relative min-w-0" data-testid="quick-chat-setup">
      <div ref={feedback} className="pb-2 empty:hidden">
        <QuickChatSetupError error={quickChatError} />
        <HomeCreationStatus {...props} />
      </div>
      <fieldset
        disabled={isStarting}
        inert={isStarting}
        className="min-w-0 bg-background disabled:opacity-50 [&_button:disabled]:opacity-100 [&_textarea]:min-h-20 [&_textarea]:max-h-[var(--workspace-home-prompt-height)] [&_textarea]:bg-transparent! [&_textarea:disabled]:opacity-100"
      >
        <QuickChatSetupComposer
          {...props}
          sources={
            isStarting
              ? {
                  ...props.sources,
                  sourcePickerProps: {
                    ...props.sources.sourcePickerProps,
                    repositoryLocked: false,
                  },
                }
              : props.sources
          }
        />
      </fieldset>
    </div>
  );
}
