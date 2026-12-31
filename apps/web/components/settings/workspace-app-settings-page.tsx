"use client";

import { useContext, useRef } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronRight } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import Link from "@/components/routing/app-link";
import { useAppStore } from "@/components/state-provider";
import { useFeature } from "@/hooks/domains/features/use-feature";
import { SettingsGroup, SettingsRow } from "@/components/settings/settings-group";
import { SettingsPageTemplate } from "@/components/settings/settings-page-template";
import { SettingsPageHeader, SETTINGS_TYPOGRAPHY } from "@/components/settings/settings-typography";
import { SettingsWorkspaceCatalogue } from "@/components/settings/settings-workspace-catalogue";
import {
  enabledWorkspaceAppSettings,
  hasWorkspaceAppSettings,
  workspaceAppsSettingsHref,
  type WorkspaceSettingsApp,
} from "@/lib/navigation/workspace-apps";
import { WORKSPACES_SETTINGS_HREF } from "@/lib/settings-discovery/catalog/workspaces";
import type { WorkspaceItem } from "@/lib/state/slices/workspace/selectors";
import { canConfigureWorkspace, hasScope, SCOPE } from "@/lib/types/team-access";

const workspaceActionClass = "md:h-6 max-md:px-3";

function WorkspaceAppLinks({
  app,
  workspaces,
}: {
  app: WorkspaceSettingsApp;
  workspaces: WorkspaceItem[];
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-6">
      <SettingsGroup
        title={t("common:workspaces")}
        description={t("settings:appEnabledWorkspacesDescription", { app: t(app.labelKey) })}
        contentClassName="py-0"
      >
        {workspaces.map((workspace) => {
          const canRead =
            workspace.scopes === undefined || hasScope(workspace.scopes, SCOPE.workspaceRead);
          const canManageApps = canConfigureWorkspace(workspace.scopes);
          return (
            <SettingsRow
              key={workspace.id}
              data-testid="app-settings-workspace-row"
              className="gap-2 first:pt-3 last:pb-3 [&_label]:min-w-0"
              label={
                <span
                  className="truncate text-sm text-foreground"
                  data-testid="app-settings-workspace-name"
                  title={workspace.name}
                >
                  {workspace.name}
                </span>
              }
              controlWrapperClassName={canRead || canManageApps ? "md:max-w-none" : "hidden"}
              control={
                <div className="flex flex-wrap gap-2">
                  {canRead &&
                    app.workspaceSettings.map(({ href, labelKey, accessibleLabelKey }) => (
                      <Button
                        asChild
                        key={labelKey}
                        variant="outline"
                        className={workspaceActionClass}
                      >
                        <Link
                          href={href(workspace.id)}
                          aria-label={t(accessibleLabelKey, { workspace: workspace.name })}
                        >
                          {t(labelKey)}
                        </Link>
                      </Button>
                    ))}
                  {canManageApps && (
                    <Button asChild variant="outline" className={workspaceActionClass}>
                      <Link
                        href={workspaceAppsSettingsHref(workspace.id)}
                        aria-label={t("settings:appManageAppsIn", { workspace: workspace.name })}
                      >
                        {t("settings:appManageApps")}
                      </Link>
                    </Button>
                  )}
                </div>
              }
            />
          );
        })}
      </SettingsGroup>
      {app.settings.length > 0 && (
        <SettingsGroup title={t("settings:preferences")} contentClassName="p-0">
          {app.settings.map(({ href, targetId, labelKey, descriptionKey }) => (
            <Link
              key={targetId}
              className="flex min-h-11 items-center justify-between gap-3 rounded-md px-4 py-3 hover:bg-muted/50 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring"
              href={`${href}#${encodeURIComponent(targetId)}`}
            >
              <span className="min-w-0 space-y-1">
                <span className="block text-sm font-medium">{t(labelKey)}</span>
                <span className={`block ${SETTINGS_TYPOGRAPHY.fieldDescription}`}>
                  {t(descriptionKey)}
                </span>
              </span>
              <IconChevronRight
                aria-hidden="true"
                className="size-4 shrink-0 text-muted-foreground"
              />
            </Link>
          ))}
        </SettingsGroup>
      )}
    </div>
  );
}

export function WorkspaceAppSettingsPage({ app }: { app: WorkspaceSettingsApp }) {
  const { t } = useTranslation();
  const workspaces = useAppStore((state) => state.workspaces.items);
  const activeId = useAppStore((state) => state.workspaces.activeId);
  const officeEnabled = useFeature("office");
  const { status, retry } = useContext(SettingsWorkspaceCatalogue);
  const titleRef = useRef<HTMLSpanElement>(null);
  const title = t(app.labelKey);
  const showCatalogue = status === "ready" || (status === "loading" && workspaces.length > 0);
  const enabled = enabledWorkspaceAppSettings(workspaces, officeEnabled).find(
    (entry) => entry.app.id === app.id,
  );
  const sortedWorkspaces = enabled?.workspaces.toSorted(
    (left, right) =>
      Number(right.id === activeId) - Number(left.id === activeId) ||
      left.name.localeCompare(right.name) ||
      left.id.localeCompare(right.id),
  );
  const configurableWorkspaces = workspaces.filter(
    (workspace) =>
      canConfigureWorkspace(workspace.scopes) && hasWorkspaceAppSettings(workspace, officeEnabled),
  );
  const recoveryWorkspace =
    configurableWorkspaces.find((item) => item.id === activeId) ?? configurableWorkspaces[0];
  const recoveryHref = recoveryWorkspace
    ? workspaceAppsSettingsHref(recoveryWorkspace.id)
    : WORKSPACES_SETTINGS_HREF;

  return (
    <SettingsPageTemplate
      title={title}
      header={
        <SettingsPageHeader
          title={
            <span ref={titleRef} tabIndex={-1}>
              {title}
            </span>
          }
          description={t(app.descriptionKey)}
        />
      }
      isDirty={false}
      saveStatus="idle"
      onSave={() => undefined}
      showSaveButton={false}
      contentFrame="none"
    >
      {status === "loading" && !showCatalogue && <p role="status">{t("common:loading")}</p>}
      {status === "error" && (
        <div className="space-y-3">
          <p role="alert" className="text-sm">
            {t("settings:appPageLoadFailed")}
          </p>
          <Button
            type="button"
            variant="outline"
            onClick={() => {
              titleRef.current?.focus();
              retry();
            }}
          >
            {t("task:tryAgain")}
          </Button>
        </div>
      )}
      {showCatalogue &&
        (sortedWorkspaces ? (
          <WorkspaceAppLinks app={app} workspaces={sortedWorkspaces} />
        ) : (
          <div className="space-y-3">
            <p className="text-sm">{t("settings:appOffEverywhere", { app: title })}</p>
            <Button asChild variant="outline">
              <Link href={recoveryHref}>{t("settings:appManageApps")}</Link>
            </Button>
          </div>
        ))}
    </SettingsPageTemplate>
  );
}
