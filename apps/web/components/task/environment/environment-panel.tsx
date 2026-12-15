"use client";

import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle } from "@tabler/icons-react";
import { useAppStore } from "@/components/state-provider";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { EnvironmentApplyNotice } from "./environment-apply-notice";
import { RepositoryBindingGroups } from "./environment-binding-group";
import { useEnvironmentEditors } from "./environment-editors";
import { EnvFileGroups } from "./environment-env-file-group";
import {
  activeFilter,
  countEnvironmentStates,
  nextFilter,
  type EnvironmentFilter,
  type EnvironmentStateCounts,
} from "./environment-filter";
import { EnvironmentSection } from "./environment-group";
import { markedPendingKeys, pendingSecretIds } from "./environment-pending";
import { ProfileGroup } from "./environment-profile-group";
import type { ProfileSource } from "./environment-profiles";
import { GlobalSecretsGroup, WorkspaceSecretsGroup } from "./environment-secret-groups";
import { EnvironmentFilterStatus, EnvironmentToolbar } from "./environment-toolbar";
import { EnvironmentViewContext, type EnvironmentView } from "./environment-view-context";
import {
  useTaskEnvironmentSources,
  type TaskEnvironmentSources,
} from "./use-task-environment-sources";

function PanelNotices({ sources }: { sources: TaskEnvironmentSources }) {
  const { t } = useTranslation();
  return (
    <>
      {sources.conflictsUnavailable && (
        <p className="px-3 py-2 text-xs text-muted-foreground" role="status">
          {t("task:envPanelConflictsUnavailable")}
        </p>
      )}
      {sources.pending.status === "unavailable" && (
        <p
          className="px-3 py-2 text-xs text-muted-foreground"
          role="status"
          data-testid="env-pending-unavailable"
        >
          {t("task:envPanelPendingUnavailable")}
        </p>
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
  const profileSecrets = [...sources.globalSecrets.items, ...sources.workspaceSecrets.items];
  const { bindingActions, secretActions, envFileActions, editor } = useEnvironmentEditors(sources);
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
        />
        <ProfileGroup
          kind="executor_profile"
          source={sources.profiles.executor}
          secrets={profileSecrets}
          conflicts={sources.conflicts}
        />
        <ProfileGroup
          kind="agent_profile"
          source={sources.profiles.agent}
          secrets={profileSecrets}
          conflicts={sources.conflicts}
        />
      </EnvironmentSection>
      <EnvironmentSection
        id="files"
        title={t("task:envPanelSectionFiles")}
        info={t("task:envPanelEnvFilesNote")}
      >
        <EnvFileGroups
          state={sources.envFiles}
          groups={sources.envFileGroups}
          actions={envFileActions}
        />
      </EnvironmentSection>
      <EnvironmentSection
        id="stores"
        title={t("task:envPanelSectionStores")}
        info={t("task:envPanelStoresInfo")}
      >
        <WorkspaceSecretsGroup
          state={sources.workspaceSecrets}
          workspaceId={sources.workspaceId}
          actions={secretActions}
        />
        <GlobalSecretsGroup state={sources.globalSecrets} />
      </EnvironmentSection>
      {editor}
    </>
  );
}

function profileReferences(source: ProfileSource) {
  if (source.status !== "ready") return [];
  return source.envVars.map((envVar) => ({ key: envVar.key, secretId: envVar.secret_id }));
}

function useStateCounts(sources: TaskEnvironmentSources): EnvironmentStateCounts {
  return useMemo(
    () =>
      countEnvironmentStates({
        pendingKeys:
          sources.pending.status === "ready" && sources.pending.recorded
            ? sources.pending.keys.length
            : 0,
        conflictKeys: sources.conflicts.length,
        missingReferences: sources.bindingGroups.reduce(
          (total, group) => total + group.rows.filter((row) => row.missing).length,
          0,
        ),
        files: sources.envFiles.files,
      }),
    [sources.pending, sources.conflicts, sources.bindingGroups, sources.envFiles.files],
  );
}

function useEnvironmentViewState(
  sources: TaskEnvironmentSources,
  filter: EnvironmentFilter | null,
): EnvironmentView {
  return useMemo(() => {
    const pendingKeys = markedPendingKeys(sources.pending);
    const references = [
      ...sources.bindingGroups.flatMap((group) => group.rows),
      ...profileReferences(sources.profiles.executor),
      ...profileReferences(sources.profiles.agent),
    ];
    return { filter, pendingKeys, pendingSecretIds: pendingSecretIds(pendingKeys, references) };
  }, [sources.pending, sources.bindingGroups, sources.profiles, filter]);
}

/** Reloads when the panel's dockview tab becomes active, so a revisit never shows stale sources. */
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
  return (
    <div className="flex h-full min-h-0 flex-col" data-testid="environment-panel">
      <EnvironmentToolbar
        counts={counts}
        filter={filter}
        onSelect={(key) => setSelected(nextFilter(filter, key))}
        onRefresh={sources.reload}
      />
      {filter && <EnvironmentFilterStatus filter={filter} onClear={() => setSelected(null)} />}
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        <EnvironmentApplyNotice
          sessionId={sessionId}
          taskId={sources.taskId}
          taskEnvironmentId={sources.taskEnvironmentId}
          pending={sources.pending}
          onReset={sources.reload}
        />
        <PanelNotices sources={sources} />
        <EnvironmentViewContext.Provider value={view}>
          <EnvironmentSections sources={sources} />
        </EnvironmentViewContext.Provider>
      </div>
    </div>
  );
}

/** Task Environment panel: every environment source of the active session. */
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
