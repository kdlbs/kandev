"use client";

import { useTranslation } from "react-i18next";
import { useEffect, useRef, useState } from "react";
import type { RefObject } from "react";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kandev/ui/alert-dialog";
import { ActionConfirmPopover } from "@/components/confirmation/action-confirm-popover";
import { InlineConfirmActions } from "@/components/confirmation/inline-confirm-actions";
import { MobileActionConfirmation } from "@/components/confirmation/mobile-action-confirmation";
import { useAppStore } from "@/components/state-provider";
import type {
  AgentProfileDeleteConflict,
  DynamicProfileReference,
  UtilityAgentReference,
} from "@/lib/types/agent-profile-errors";
import type { AgentProfileDeleteArchiveProgress } from "@/hooks/domains/settings/use-agent-profile-delete";
import { settingsActionClassName } from "@/components/settings/settings-control";
import {
  AgentProfileDeleteArchiveOptions,
  AgentProfileDeleteStatus,
} from "@/components/settings/agent-profile-delete-tasks";
import { ProfileDeleteConflictDetails } from "@/components/settings/agent-profile-delete-conflict-details";

const DELETE_PROFILE_TITLE_KEY = "agents:deleteAgentProfileTitle";
const DELETE_PROFILE_DESCRIPTION_KEY = "agents:deleteAgentProfileDescription";
const CANCEL_LABEL_KEY = "common:cancel";

type AgentProfileDeleteConfirmationProps = {
  profileId: string;
  profileName: string;
  open: boolean;
  isFinePointer: boolean;
  anchorRef: RefObject<HTMLElement | null>;
  onOpenChange: (open: boolean) => void;
  onCancel: () => void;
  onConfirm: () => void | Promise<void>;
};

/**
 * Local confirmation for a simple profile deletion. Conflict handling stays in
 * AgentProfileDeleteConflictDialog because its dependency lists need a modal.
 */
export function AgentProfileDeleteConfirmation({
  profileId,
  profileName,
  open,
  isFinePointer,
  anchorRef,
  onOpenChange,
  onCancel,
  onConfirm,
}: AgentProfileDeleteConfirmationProps) {
  const { t } = useTranslation();
  const fallback = isFinePointer ? (
    <ActionConfirmPopover
      open={open}
      anchorRef={anchorRef}
      title={t(DELETE_PROFILE_TITLE_KEY)}
      description={t(DELETE_PROFILE_DESCRIPTION_KEY)}
      cancelLabel={t(CANCEL_LABEL_KEY)}
      confirmLabel={t("agents:delete")}
      confirmTestId="agent-profile-delete-confirm"
      testId="agent-profile-delete-confirm-popover"
      onOpenChange={onOpenChange}
      onCancel={onCancel}
      onConfirm={onConfirm}
    />
  ) : (
    <InlineConfirmActions
      density="touch"
      testId="agent-profile-delete-inline-confirmation"
      ariaLabel={t(DELETE_PROFILE_TITLE_KEY)}
      description={t(DELETE_PROFILE_DESCRIPTION_KEY)}
      cancelLabel={t(CANCEL_LABEL_KEY)}
      confirmLabel={t("agents:delete")}
      confirmTestId="agent-profile-delete-confirm"
      onCancel={onCancel}
      onClose={() => onOpenChange(false)}
      onConfirm={onConfirm}
    />
  );
  return (
    <MobileActionConfirmation
      open={open}
      targetKey={profileId}
      title={t(DELETE_PROFILE_TITLE_KEY)}
      subject={profileName}
      description={t(DELETE_PROFILE_DESCRIPTION_KEY)}
      cancelLabel={t(CANCEL_LABEL_KEY)}
      confirmLabel={t("agents:delete")}
      confirmTestId="agent-profile-delete-confirm"
      focusReturnRef={anchorRef}
      onOpenChange={onOpenChange}
      onCancel={onCancel}
      onConfirm={onConfirm}
      fallback={fallback}
    />
  );
}

export function AgentProfileDisableConflictDialog({
  agents,
  dynamicProfiles = [],
  onCancel,
  onConfirm,
}: {
  agents: UtilityAgentReference[];
  dynamicProfiles?: DynamicProfileReference[];
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const hasConflict = agents.length > 0 || dynamicProfiles.length > 0;
  const actionClassName = settingsActionClassName(
    "w-full cursor-pointer sm:w-auto max-md:min-h-12 " +
      "[@media(pointer:coarse)]:min-h-12 [@media(any-pointer:coarse)]:min-h-12",
  );
  return (
    <AlertDialog
      open={hasConflict}
      onOpenChange={(open) => {
        if (!open) onCancel();
      }}
    >
      <AlertDialogContent
        data-testid="agent-profile-disable-conflict-dialog"
        data-layout="contained"
        className="max-h-[calc(100dvh-2rem)] max-w-[calc(100vw-2rem)] grid-rows-[auto_minmax(0,1fr)_auto] overflow-hidden"
      >
        <AlertDialogHeader>
          <AlertDialogTitle>{t("agents:disableProfile")}</AlertDialogTitle>
        </AlertDialogHeader>
        <AlertDialogDescription
          asChild
          data-testid="disable-profile-conflict-body"
          className="min-h-0 min-w-0 space-y-2 overflow-x-hidden overflow-y-auto overscroll-contain text-left"
        >
          <div>
            <p>
              {[
                agents.length > 0 ? t("agents:disableProfileUtilityWarning") : "",
                dynamicProfiles.length > 0 ? t("agents:disableProfileDynamicWarning") : "",
              ]
                .filter(Boolean)
                .join(" ")}
            </p>
            {agents.length > 0 ? (
              <ul className="list-disc list-inside" data-testid="disable-conflict-utility-agents">
                {agents.map((agent) => (
                  <li key={agent.id}>{agent.name || agent.id}</li>
                ))}
              </ul>
            ) : null}
            {dynamicProfiles.length > 0 ? (
              <div className="space-y-1" data-testid="disable-conflict-dynamic-profiles">
                <p className="font-medium text-sm">{t("agents:conflictDynamicProfilesTitle")}</p>
                <ul className="list-disc list-inside">
                  {dynamicProfiles.map((profile) => (
                    <li key={profile.id}>{profile.name || profile.id}</li>
                  ))}
                </ul>
              </div>
            ) : null}
          </div>
        </AlertDialogDescription>
        <AlertDialogFooter data-testid="disable-profile-conflict-footer">
          <AlertDialogCancel className={actionClassName}>{t(CANCEL_LABEL_KEY)}</AlertDialogCancel>
          <AlertDialogAction onClick={onConfirm} className={actionClassName}>
            {t("agents:disableProfileAnyway")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

// Short landscape phones place the actions side by side to leave room for the task list.
const CONFLICT_ACTION_CLASS_NAME =
  "w-full cursor-pointer sm:w-auto [@media(max-height:500px)]:w-auto";

type AgentProfileDeleteConflictDialogProps = {
  conflict: AgentProfileDeleteConflict | null;
  profileName: string;
  onOpenChange: (open: boolean) => void;
  onConfirm: (archiveTasks: boolean) => void | Promise<void>;
  isBusy?: boolean;
  archiveProgress?: AgentProfileDeleteArchiveProgress | null;
  failedTaskIds?: string[];
};

export function AgentProfileDeleteConflictDialog({
  conflict,
  profileName,
  onOpenChange,
  onConfirm,
  isBusy = false,
  archiveProgress = null,
  failedTaskIds = [],
}: AgentProfileDeleteConflictDialogProps) {
  const { t } = useTranslation();
  const [shouldArchiveTasks, setShouldArchiveTasks] = useState(false);
  const isOpen = conflict !== null;
  const previousOpen = useRef(isOpen);
  const tasks = conflict?.activeSessions.filter((session) => !session.is_ephemeral) ?? [];
  const hasHardBlockers = (conflict?.routingTiers.length ?? 0) > 0;
  const runningTaskCount = tasks.filter(
    (session) => session.session_state === "RUNNING" || session.session_state === "STARTING",
  ).length;

  useEffect(() => {
    if (isOpen && !previousOpen.current) setShouldArchiveTasks(false);
    previousOpen.current = isOpen;
  }, [isOpen]);

  const workspaces = useAppStore((s) => s.workspaces.items);
  const providers = useAppStore((s) => s.settingsAgents.items);
  const workspaceLabels = new Map(workspaces.map((w) => [w.id, w.name]));
  const providerLabels = new Map(providers.map((provider) => [provider.id, provider.name]));
  const archiveOptionVisible = !hasHardBlockers && tasks.length > 0;
  const actionLabel = shouldArchiveTasks
    ? t("agents:profileArchiveConfirm", { count: tasks.length })
    : t("agents:deleteAnyway");

  return (
    <AlertDialog
      open={isOpen}
      onOpenChange={(open) => {
        if (!open && isBusy) return;
        onOpenChange(open);
      }}
    >
      <AlertDialogContent
        data-testid="agent-profile-delete-conflict-dialog"
        data-layout="contained"
        size="lg"
        className="max-h-[calc(100dvh-2rem)] grid-rows-[auto_minmax(0,1fr)_auto] overflow-hidden"
      >
        <AlertDialogHeader className="place-items-start text-left">
          <AlertDialogTitle className="min-w-0 max-w-full break-words">
            {hasHardBlockers
              ? t("agents:cannotDeleteNamedProfileTitle", { name: profileName })
              : t("agents:deleteNamedProfileTitle", { name: profileName })}
          </AlertDialogTitle>
        </AlertDialogHeader>
        <ProfileDeleteConflictBody
          conflict={conflict}
          workspaceLabels={workspaceLabels}
          providerLabels={providerLabels}
          failedTaskIds={failedTaskIds}
          disabled={isBusy}
          archiveOptionVisible={archiveOptionVisible}
          shouldArchiveTasks={shouldArchiveTasks}
          runningTaskCount={runningTaskCount}
          onArchiveTasksChange={setShouldArchiveTasks}
        />
        <div className="space-y-3">
          <AgentProfileDeleteStatus
            isBusy={isBusy}
            archiveProgress={archiveProgress}
            failedTaskCount={failedTaskIds.length}
          />
          <AlertDialogFooter
            data-testid="agent-profile-delete-conflict-footer"
            className="[@media(max-height:500px)]:flex-row [@media(max-height:500px)]:justify-end"
          >
            <AlertDialogCancel
              disabled={isBusy}
              className={settingsActionClassName(CONFLICT_ACTION_CLASS_NAME)}
            >
              {t(CANCEL_LABEL_KEY)}
            </AlertDialogCancel>
            {hasHardBlockers ? null : (
              <AlertDialogAction
                disabled={isBusy}
                onClick={(event) => {
                  event.preventDefault();
                  if (!isBusy) void onConfirm(shouldArchiveTasks);
                }}
                variant="destructive"
                className={settingsActionClassName(CONFLICT_ACTION_CLASS_NAME)}
              >
                {actionLabel}
              </AlertDialogAction>
            )}
          </AlertDialogFooter>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

function ProfileDeleteConflictBody({
  conflict,
  workspaceLabels,
  providerLabels,
  failedTaskIds,
  disabled,
  archiveOptionVisible,
  shouldArchiveTasks,
  runningTaskCount,
  onArchiveTasksChange,
}: {
  conflict: AgentProfileDeleteConflict | null;
  workspaceLabels: Map<string, string>;
  providerLabels: Map<string, string>;
  failedTaskIds: string[];
  disabled: boolean;
  archiveOptionVisible: boolean;
  shouldArchiveTasks: boolean;
  runningTaskCount: number;
  onArchiveTasksChange: (checked: boolean) => void;
}) {
  return (
    <AlertDialogDescription
      asChild
      data-testid="agent-profile-delete-conflict-body"
      className="-mx-1 min-h-0 min-w-0 space-y-2 overflow-x-hidden px-1 overflow-y-auto overscroll-contain text-left"
      aria-busy={disabled}
    >
      <div>
        <ProfileDeleteConflictDetails
          conflict={conflict}
          workspaceLabels={workspaceLabels}
          providerLabels={providerLabels}
          failedTaskIds={failedTaskIds}
          disabled={disabled}
        />
        {archiveOptionVisible ? (
          <AgentProfileDeleteArchiveOptions
            checked={shouldArchiveTasks}
            disabled={disabled}
            runningTaskCount={runningTaskCount}
            onCheckedChange={onArchiveTasksChange}
          />
        ) : null}
      </div>
    </AlertDialogDescription>
  );
}
