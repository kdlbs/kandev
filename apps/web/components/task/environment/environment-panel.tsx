"use client";

import { useEffect } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle, IconRefresh } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { EnvironmentApplyNotice } from "./environment-apply-notice";
import { RepositoryBindingsGroup } from "./environment-binding-group";
import { useEnvironmentEditors } from "./environment-editors";
import { EnvFilesGroup } from "./environment-env-file-group";
import { ProfileGroup } from "./environment-profile-group";
import { GlobalSecretsGroup, WorkspaceSecretsGroup } from "./environment-secret-groups";
import {
  useTaskEnvironmentSources,
  type TaskEnvironmentSources,
} from "./use-task-environment-sources";

function ConflictNotice({ sources }: { sources: TaskEnvironmentSources }) {
  const { t } = useTranslation();
  if (sources.conflictsUnavailable) {
    return (
      <p className="px-3 py-2 text-xs text-muted-foreground" role="status">
        {t("task:envPanelConflictsUnavailable")}
      </p>
    );
  }
  if (sources.conflicts.length === 0) return null;
  return (
    <div
      className="mx-3 my-2 flex items-start gap-2 rounded-md border border-destructive/40 bg-destructive/10 px-2 py-1.5 text-xs text-destructive"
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
  );
}

function EnvironmentGroups({ sources }: { sources: TaskEnvironmentSources }) {
  const profileSecrets = [...sources.globalSecrets.items, ...sources.workspaceSecrets.items];
  const { bindingActions, secretActions, envFileActions, editor } = useEnvironmentEditors(sources);
  return (
    <>
      <RepositoryBindingsGroup
        groups={sources.bindingGroups}
        activeSessionCounts={sources.activeSessionCounts}
        actions={bindingActions}
      />
      <WorkspaceSecretsGroup
        state={sources.workspaceSecrets}
        workspaceId={sources.workspaceId}
        actions={secretActions}
      />
      <EnvFilesGroup
        state={sources.envFiles}
        groups={sources.envFileGroups}
        actions={envFileActions}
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
      <GlobalSecretsGroup state={sources.globalSecrets} />
      {editor}
    </>
  );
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
  const { t } = useTranslation();
  const sources = useTaskEnvironmentSources(sessionId);
  useReloadOnPanelActive(panelId, sources.reload);
  return (
    <div className="flex h-full min-h-0 flex-col" data-testid="environment-panel">
      <div className="flex items-center justify-end border-b border-border/70 px-2 py-1">
        <Button
          type="button"
          variant="ghost"
          size="icon"
          onClick={sources.reload}
          aria-label={t("task:envPanelRefresh")}
          title={t("task:envPanelRefresh")}
          data-testid="environment-panel-refresh"
        >
          <IconRefresh aria-hidden />
        </Button>
      </div>
      <EnvironmentApplyNotice
        sessionId={sessionId}
        taskId={sources.taskId}
        taskEnvironmentId={sources.taskEnvironmentId}
      />
      <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        <ConflictNotice sources={sources} />
        <EnvironmentGroups sources={sources} />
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
