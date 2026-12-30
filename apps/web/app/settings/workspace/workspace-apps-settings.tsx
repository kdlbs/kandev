"use client";

import { useId } from "react";
import { useTranslation } from "react-i18next";
import { IconLayoutKanban } from "@tabler/icons-react";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { resolveWorkspaceApps } from "@/lib/navigation/workspace-apps";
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
  if (!resolveWorkspaceApps(workspace, officeEnabled).some((app) => app.eligible)) return null;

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
    >
      <div className="relative pl-6">
        <IconLayoutKanban className="absolute left-0 top-2 size-4" aria-hidden />
        <SettingsRow
          label={<span className="text-sm font-medium">{t("kanban:kanban")}</span>}
          controlId={id}
          className="flex-row items-center justify-between"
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
