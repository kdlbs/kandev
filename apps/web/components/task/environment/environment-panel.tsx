"use client";

import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { useAppStore } from "@/components/state-provider";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { useEnvironmentReload } from "@/hooks/domains/session/use-environment-reload";
import { EnvironmentApplyNotice } from "./environment-apply-notice";
import { EnvironmentReloadPanelFooter } from "./environment-reload-action";
import { RepositoryBindingGroups } from "./environment-binding-group";
import { useEnvironmentEditors } from "./environment-editors";
import {
  activeFilter,
  countEnvironmentStates,
  type EnvironmentFilter,
  type EnvironmentStateCounts,
} from "./environment-filter";
import { EnvironmentRetryAction, EnvironmentSection } from "./environment-group";
import { hasRecord, markedPendingKeys, pendingPanelStatus } from "./environment-pending";
import { ProfileGroup } from "./environment-profile-group";
import { buildProfileRows } from "./environment-sources-model";
import { EnvironmentFilterStatus, EnvironmentToolbar } from "./environment-toolbar";
import { EnvironmentViewContext } from "./environment-view-context";
import {
  useTaskEnvironmentSources,
  type TaskEnvironmentSources,
} from "./use-task-environment-sources";

function PanelNotices({ sources }: { sources: TaskEnvironmentSources }) {
  const { t } = useTranslation();
  const pendingStatus = pendingPanelStatus(sources.pending);
  return (
    <>
      <div
        className="flex items-center justify-between gap-2 px-3 py-2 text-xs text-muted-foreground"
        role="status"
        data-testid="env-pending-status"
        data-status={pendingStatus}
      >
        <span>
          {pendingStatus === "checking" && t("task:envPanelPendingChecking")}
          {pendingStatus === "pending" && t("task:envPanelPendingStatus")}
          {pendingStatus === "current" && (
            <span data-testid="env-current-environment">{t("task:envPanelCurrent")}</span>
          )}
          {pendingStatus === "no_environment" && (
            <span data-testid="env-fresh-environment">{t("task:envPanelNoEnvironment")}</span>
          )}
          {pendingStatus === "unknown" && (
            <span data-testid="env-pending-unavailable">
              {t("task:envPanelPendingUnavailable")}
            </span>
          )}
        </span>
        {pendingStatus === "unknown" && (
          <EnvironmentRetryAction onRetry={sources.retryPending} testId="env-retry-pending" />
        )}
      </div>
      {sources.conflictsUnavailable && (
        <div
          className="flex items-center justify-between gap-2 px-3 py-2 text-xs text-muted-foreground"
          role="status"
        >
          <span>{t("task:envPanelConflictsUnavailable")}</span>
          <EnvironmentRetryAction onRetry={sources.retryConflicts} testId="env-retry-conflicts" />
        </div>
      )}
      {sources.conflicts.length > 0 && (
        <div
          className="mx-2 my-2 flex items-start gap-2 rounded-md bg-destructive/10 px-2 py-1.5 text-xs text-destructive"
          role="alert"
          data-testid="env-conflict-notice"
        >
          <IconAlertTriangle className="mt-0.5 size-3.5 shrink-0" aria-hidden />
          <span>
            {t("task:envPanelConflictNoticeKeys", {
              keys: sources.conflicts.map((conflict) => conflict.key).join(", "),
            })}
          </span>
        </div>
      )}
    </>
  );
}

function EnvironmentSections({ sources }: { sources: TaskEnvironmentSources }) {
  const { t } = useTranslation();
  const { bindingActions, editor } = useEnvironmentEditors(sources);
  return (
    <>
      <EnvironmentSection
        id="launch"
        title={t("task:envPanelSectionLaunch")}
        info={t("task:envPanelPrecedenceInfo")}
      >
        <RepositoryBindingGroups
          groups={sources.bindingGroups}
          activeSessionCounts={sources.activeSessionCounts}
          actions={bindingActions}
          retryRepositories={sources.retryRepositories}
          retrySecretMetadata={sources.retrySecretMetadata}
        />
        <ProfileGroup
          kind="executor_profile"
          source={sources.profiles.executor}
          secrets={sources.secretMetadata.items}
          secretStatus={sources.secretMetadata.status}
          conflicts={sources.conflicts}
          sources={sources.sources}
          retry={sources.retryExecutorProfile}
          retrySecretMetadata={sources.retrySecretMetadata}
        />
        <ProfileGroup
          kind="agent_profile"
          source={sources.profiles.agent}
          secrets={sources.secretMetadata.items}
          secretStatus={sources.secretMetadata.status}
          conflicts={sources.conflicts}
          sources={sources.sources}
          retry={sources.retryAgentProfile}
          retrySecretMetadata={sources.retrySecretMetadata}
        />
      </EnvironmentSection>
      {editor}
    </>
  );
}

function profileMissingCount(
  source: TaskEnvironmentSources["profiles"]["executor"],
  kind: "executor_profile" | "agent_profile",
  sources: TaskEnvironmentSources,
) {
  if (source.status !== "ready") return 0;
  return buildProfileRows(source.envVars, sources.secretMetadata.items, sources.conflicts, kind, {
    secretStatus: sources.secretMetadata.status,
    sources: sources.sources,
  }).filter((row) => row.secretStatus === "missing").length;
}

function useStateCounts(sources: TaskEnvironmentSources): EnvironmentStateCounts {
  return useMemo(() => {
    const missingBindings = sources.bindingGroups.reduce(
      (total, group) => total + group.rows.filter((row) => row.missing).length,
      0,
    );
    const missingProfiles =
      profileMissingCount(sources.profiles.executor, "executor_profile", sources) +
      profileMissingCount(sources.profiles.agent, "agent_profile", sources);
    return countEnvironmentStates({
      pendingKeys: hasRecord(sources.pending) ? sources.pending.keys.length : 0,
      conflictKeys: sources.conflicts.length,
      missingReferences: missingBindings + missingProfiles,
    });
  }, [
    sources.bindingGroups,
    sources.conflicts,
    sources.pending,
    sources.profiles,
    sources.secretMetadata,
  ]);
}

function useEnvironmentViewState(
  sources: TaskEnvironmentSources,
  filter: EnvironmentFilter | null,
) {
  return useMemo(() => {
    const pendingKeys = markedPendingKeys(sources.pending);
    return {
      filter,
      pendingKeys,
    };
  }, [sources.pending, filter]);
}

/** Reloads when the panel's dockview tab becomes active, so a revisit refreshes its sources. */
function useReloadOnPanelActive(panelId: string | undefined, reload: () => void) {
  const dockviewApi = useDockviewStore((state) => state.api);
  useEffect(() => {
    const panel = panelId ? dockviewApi?.getPanel(panelId) : undefined;
    if (!panel) return;
    const disposable = panel.api.onDidActiveChange((event) => {
      if (event.isActive) reload();
    });
    return () => disposable.dispose();
  }, [dockviewApi, panelId, reload]);
}

function EnvironmentPanelBody({ sessionId, panelId }: { sessionId: string; panelId?: string }) {
  const sources = useTaskEnvironmentSources(sessionId);
  useReloadOnPanelActive(panelId, sources.reload);
  const [selected, setSelected] = useState<EnvironmentFilter | null>(null);
  const counts = useStateCounts(sources);
  const filter = activeFilter(selected, counts);
  useEffect(() => {
    if (selected && !filter) setSelected(null);
  }, [selected, filter]);
  const view = useEnvironmentViewState(sources, filter);
  const reloadControl = useEnvironmentReload(sessionId);
  return (
    <div className="flex h-full min-h-0 flex-col" data-testid="environment-panel">
      <EnvironmentToolbar
        counts={counts}
        filter={filter}
        onSelect={(key) => setSelected(filter === key ? null : key)}
        workspaceId={sources.workspaceId}
      />
      {filter && <EnvironmentFilterStatus filter={filter} onClear={() => setSelected(null)} />}
      <div
        className="min-h-0 flex-1 overflow-y-auto overscroll-contain"
        data-testid="env-panel-scroll"
      >
        <EnvironmentApplyNotice pending={sources.pending}>
          <EnvironmentReloadPanelFooter control={reloadControl} sessionId={sessionId} />
        </EnvironmentApplyNotice>
        <PanelNotices sources={sources} />
        <EnvironmentViewContext.Provider value={view}>
          <EnvironmentSections sources={sources} />
        </EnvironmentViewContext.Provider>
      </div>
    </div>
  );
}

/** Task Environment panel: only sources attached to the active session. */
export function EnvironmentPanel({ panelId }: { panelId?: string }) {
  const { t } = useTranslation();
  const sessionId = useAppStore((state) => state.tasks.activeSessionId);
  if (!sessionId) {
    return (
      <div
        className="flex h-full min-h-0 flex-col p-4 text-sm text-muted-foreground"
        data-testid="environment-panel-empty"
      >
        {t("task:envPanelNoSession")}
      </div>
    );
  }
  return <EnvironmentPanelBody key={sessionId} sessionId={sessionId} panelId={panelId} />;
}

/** Phone composition: the panel fills the area above the bottom navigation. */
export function EnvironmentMobileArea() {
  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col" data-testid="environment-mobile-panel">
      <EnvironmentPanel />
    </div>
  );
}
