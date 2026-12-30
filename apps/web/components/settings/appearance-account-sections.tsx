"use client";

import { useTranslation } from "react-i18next";
import { IconActivity, IconGitBranch, IconLayoutSidebar } from "@tabler/icons-react";
import { SettingsRow } from "./settings-group";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Separator } from "@kandev/ui/separator";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import { sameLabels, type AppearanceState } from "./appearance-settings-state";
import { SidebarHoverSettingsCard } from "./sidebar-hover-settings-card";
import { AppStatusBarSettingsCard } from "./app-status-bar-settings-card";
import { SettingsSection } from "./settings-section";
import { SystemMetricsSettingsCard } from "./system-metrics-settings-card";

function ChangesPanelLayoutCard({
  value,
  isDirty,
  onChange,
}: {
  value: "flat" | "tree";
  isDirty: boolean;
  onChange: (value: "flat" | "tree") => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsRow
      isDirty={isDirty}
      discoveryTargetId={GENERAL_SETTINGS_TARGETS.changesPanelLayout}
      data-testid="changes-panel-layout-card"
      label={t("settings:fileListView")}
      description={t("settings:displayChangedFilesAsAFlat")}
      descriptionId="changes-panel-layout-description"
      controlId="changes-panel-layout"
      control={
        <Select value={value} onValueChange={(next) => onChange(next as "flat" | "tree")}>
          <SelectTrigger
            id="changes-panel-layout"
            data-testid="changes-panel-layout-select"
            data-settings-dirty={isDirty}
            aria-describedby="changes-panel-layout-description"
            className="cursor-pointer"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="flat">{t("settings:flatList")}</SelectItem>
            <SelectItem value="tree">{t("settings:tree")}</SelectItem>
          </SelectContent>
        </Select>
      }
    />
  );
}

export function AppearanceAccountSections({
  draft,
  saved,
  updateDraft,
}: {
  draft: AppearanceState;
  saved: AppearanceState;
  updateDraft: (patch: Partial<AppearanceState>) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <Separator />
      <SettingsSection
        icon={<IconLayoutSidebar className="h-5 w-5" />}
        title={t("settings:sidebarHoverTitle")}
      >
        <SidebarHoverSettingsCard draft={draft} saved={saved} updateDraft={updateDraft} />
      </SettingsSection>
      <Separator />
      <SettingsSection
        icon={<IconActivity className="h-5 w-5" />}
        title={t("settings:statusBar")}
        description={t("settings:configureStatusBarVisibility")}
      >
        <AppStatusBarSettingsCard
          enabled={draft.appStatusBarEnabled}
          isDirty={draft.appStatusBarEnabled !== saved.appStatusBarEnabled}
          onChange={(appStatusBarEnabled) => updateDraft({ appStatusBarEnabled })}
        />
      </SettingsSection>

      <Separator />

      <SettingsSection
        icon={<IconGitBranch className="h-5 w-5" />}
        title={t("settings:changesPanel")}
        description={t("settings:customizeHowChangedFilesAreDisplayed")}
      >
        <ChangesPanelLayoutCard
          value={draft.changesPanelLayout}
          isDirty={draft.changesPanelLayout !== saved.changesPanelLayout}
          onChange={(changesPanelLayout) => updateDraft({ changesPanelLayout })}
        />
      </SettingsSection>

      <Separator />

      <SettingsSection
        icon={<IconActivity className="h-5 w-5" />}
        title={t("settings:resourceMetrics")}
        description={t("settings:configureBackendAndExecutionResourceSampling")}
        framed={false}
      >
        <SystemMetricsSettingsCard
          showInTopbar={draft.showMetrics}
          isShowInTopbarDirty={draft.showMetrics !== saved.showMetrics}
          onShowInTopbarChange={(showMetrics) => updateDraft({ showMetrics })}
          indicator={draft.indicator}
          isIndicatorDirty={draft.indicator !== saved.indicator}
          onIndicatorChange={(indicator) => updateDraft({ indicator })}
          rings={draft.rings}
          isRingsDirty={draft.rings !== saved.rings}
          onRingsChange={(rings) => updateDraft({ rings })}
          values={draft.values}
          isValuesDirty={draft.values !== saved.values}
          onValuesChange={(values) => updateDraft({ values })}
          sessionDetailsTrigger={draft.sessionDetailsTrigger}
          isSessionDetailsTriggerDirty={draft.sessionDetailsTrigger !== saved.sessionDetailsTrigger}
          onSessionDetailsTriggerChange={(sessionDetailsTrigger) =>
            updateDraft({ sessionDetailsTrigger })
          }
          collectAllSessions={draft.collectAllSessions}
          isCollectAllSessionsDirty={draft.collectAllSessions !== saved.collectAllSessions}
          onCollectAllSessionsChange={(collectAllSessions) => updateDraft({ collectAllSessions })}
          sessionVisibility={draft.sessionVisibility}
          isSessionVisibilityDirty={draft.sessionVisibility !== saved.sessionVisibility}
          onSessionVisibilityChange={(sessionVisibility) => updateDraft({ sessionVisibility })}
          labels={draft.labels}
          isLabelsDirty={!sameLabels(draft.labels, saved.labels)}
          onLabelsChange={(labels) => updateDraft({ labels })}
        />
      </SettingsSection>
    </>
  );
}
