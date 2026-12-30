"use client";

import { useContext } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { SettingsGroup, SettingsRow } from "@/components/settings/settings-group";
import { SettingsPageTemplate } from "@/components/settings/settings-page-template";
import { SettingsWorkspaceCatalogue } from "@/components/settings/settings-workspace-catalogue";
import {
  enabledWorkspaceAppSettings,
  WORKSPACE_APPS_SETTINGS_TARGET,
  type WorkspaceApp,
} from "@/lib/navigation/workspace-apps";
import { WORKSPACES_SETTINGS_HREF } from "@/lib/settings-discovery/catalog/workspaces";
import { workspaceSettingsHref } from "@/lib/settings/workspace-settings-tabs";
import type { WorkspaceItem } from "@/lib/state/slices/workspace/selectors";

const linkStyle =
  "inline-flex min-h-7 items-center text-sm text-primary hover:underline max-md:min-h-[44px]";

function WorkspaceAppLinks({
  app,
  workspaces,
}: {
  app: WorkspaceApp;
  workspaces: WorkspaceItem[];
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-6">
      <SettingsGroup title="" showHeader={false}>
        <SettingsRow
          label={<span className="text-sm">{t("settings:appUsedIn")}</span>}
          className="md:items-start md:justify-start"
          controlWrapperClassName="md:max-w-none md:justify-start"
          control={
            <ul className="flex flex-wrap gap-x-4">
              {workspaces.map((workspace) => (
                <li key={workspace.id}>
                  <Link
                    className={linkStyle}
                    href={workspaceSettingsHref(workspace.id, "overview")}
                  >
                    {workspace.name}
                  </Link>
                </li>
              ))}
            </ul>
          }
        />
      </SettingsGroup>
      <SettingsGroup title={t("workflows:workflows")}>
        {app.workspaceSettings.flatMap(({ tab, labelKey }) =>
          workspaces.map((workspace) => (
            <Link
              key={`${tab}:${workspace.id}`}
              className={`${linkStyle} w-full`}
              href={workspaceSettingsHref(workspace.id, tab)}
            >
              {t(labelKey, { workspace: workspace.name })}
            </Link>
          )),
        )}
      </SettingsGroup>
      <SettingsGroup title={t("settings:appearance")}>
        {app.settings.map(({ href, targetId, labelKey }) => (
          <Link
            key={targetId}
            className={`${linkStyle} w-full`}
            href={`${href}#${encodeURIComponent(targetId)}`}
          >
            {t(labelKey)}
          </Link>
        ))}
      </SettingsGroup>
    </div>
  );
}

export function WorkspaceAppSettingsPage({ app }: { app: WorkspaceApp }) {
  const { t } = useTranslation();
  const workspaces = useAppStore((state) => state.workspaces.items);
  const activeId = useAppStore((state) => state.workspaces.activeId);
  const officeEnabled = useFeature("office");
  const { status, retry } = useContext(SettingsWorkspaceCatalogue);
  const enabled = enabledWorkspaceAppSettings(workspaces, officeEnabled).find(
    (entry) => entry.app.id === app.id,
  );
  const recoveryWorkspace = workspaces.find((item) => item.id === activeId) ?? workspaces[0];
  const recoveryHref = recoveryWorkspace
    ? `${workspaceSettingsHref(recoveryWorkspace.id, "overview")}#${WORKSPACE_APPS_SETTINGS_TARGET}`
    : WORKSPACES_SETTINGS_HREF;

  return (
    <SettingsPageTemplate
      title={t(app.labelKey)}
      isDirty={false}
      saveStatus="idle"
      onSave={() => undefined}
      showSaveButton={false}
      contentFrame="none"
    >
      {status === "loading" && <p role="status">{t("common:loading")}</p>}
      {status === "error" && (
        <SettingsGroup title={t("settings:appPageLoadFailed")}>
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 py-2">
            <Button type="button" variant="outline" onClick={retry}>
              {t("task:tryAgain")}
            </Button>
            <Link className={linkStyle} href={recoveryHref}>
              {t("settings:appManageInWorkspace")}
            </Link>
          </div>
        </SettingsGroup>
      )}
      {status === "ready" &&
        (enabled ? (
          <WorkspaceAppLinks app={app} workspaces={enabled.workspaces} />
        ) : (
          <SettingsGroup title={t("settings:appOffEverywhere", { app: t(app.labelKey) })}>
            <Link className={linkStyle} href={recoveryHref}>
              {t("settings:appManageInWorkspace")}
            </Link>
          </SettingsGroup>
        ))}
    </SettingsPageTemplate>
  );
}
