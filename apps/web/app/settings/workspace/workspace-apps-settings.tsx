"use client";

import { useEffect, useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { useFeature } from "@/hooks/domains/features/use-feature";
import {
  resolveWorkspaceApps,
  WORKSPACE_APPS_SETTINGS_TARGET,
} from "@/lib/navigation/workspace-apps";
import type { WorkspaceItem } from "@/lib/state/slices/workspace/selectors";
import { Switch } from "@kandev/ui/switch";
import { SettingsGroup, SettingsRow } from "@/components/settings/settings-group";

export function WorkspaceAppsSettings({
  workspace,
  enabled,
  canConfigure,
  isDirty,
  onChange,
}: {
  workspace: WorkspaceItem;
  enabled: boolean;
  canConfigure: boolean;
  isDirty: boolean;
  onChange: (enabled: boolean) => void;
}) {
  const { t } = useTranslation();
  const id = useId();
  const officeEnabled = useFeature("office");
  const [app] = resolveWorkspaceApps(workspace, officeEnabled);
  if (!app.eligible) return null;
  const Icon = app.icon;

  return (
    <SettingsGroup
      title={t("settings:workspaceAppsTitle")}
      description={
        <>
          <span className="block">{t("settings:workspaceAppsDescription")}</span>
          {!canConfigure && <span className="block">{t("settings:workspaceAppsReadOnly")}</span>}
        </>
      }
      data-testid="workspace-apps-settings"
      discoveryTargetId={WORKSPACE_APPS_SETTINGS_TARGET}
    >
      <div className="pl-6">
        <SettingsRow
          label={
            <span className="relative inline-block text-sm font-medium">
              <Icon
                className="absolute -left-6 top-1/2 size-4 -translate-y-1/2"
                data-testid="workspace-kanban-icon"
                aria-hidden
              />
              {t("kanban:kanban")}
            </span>
          }
          controlId={id}
          className="flex-row items-center justify-between"
          data-settings-dirty-level="container"
          controlWrapperClassName="max-md:w-auto"
          touchTarget="switch"
          description={
            <>
              <span className="block">{t("settings:workspaceAppKanbanDescription")}</span>
              {!enabled && <span className="block">{t("settings:workspaceAppKanbanOff")}</span>}
            </>
          }
          isDirty={isDirty}
          control={
            <Switch
              id={id}
              data-testid="workspace-kanban-switch"
              checked={enabled}
              disabled={!canConfigure}
              onCheckedChange={onChange}
            />
          }
        />
      </div>
    </SettingsGroup>
  );
}

export function useWorkspaceKanbanDraft({
  workspace,
  saved,
  onBegin,
}: {
  workspace: WorkspaceItem;
  saved?: boolean;
  onBegin: (confirmed: boolean, version: string) => void;
}) {
  const [draft, setDraft] = useState<boolean>();
  const confirmed = workspace.app_preferences?.enabled?.kanban ?? true;
  useEffect(() => {
    if (draft === saved) setDraft(undefined);
  }, [draft, saved]);

  return {
    draft,
    enabled: draft ?? confirmed,
    dirty: draft !== undefined && draft !== saved,
    change(enabled: boolean) {
      if (draft === undefined) onBegin(confirmed, workspace.updated_at);
      setDraft(enabled);
    },
    discard() {
      setDraft(undefined);
    },
  };
}
