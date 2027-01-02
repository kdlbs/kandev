"use client";

import { useSettingsDraft } from "./use-settings-draft";
import { SettingsInfo } from "./settings-info";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { updateUserSettings } from "@/lib/api";
import type { MCPTaskAgentProfileDefault } from "@/lib/types/http";
import { SettingsGroup, SettingsRow, type SettingsPresentation } from "./settings-group";
import { settingsSelectTriggerClassName } from "./settings-control";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import { useSettingsSaveContributor } from "./settings-save-provider";
import { Trans, useTranslation } from "react-i18next";

/**
 * `value` is the persisted enum the API compares — never translated. The label
 * and description hold catalog KEYS, resolved at render: a module-scope `t()`
 * would freeze this copy at the boot locale (see docs/i18n.md).
 */
const PROFILE_LABEL_KEY = "settings:profileForTasksCreatedByAgents";

const OPTIONS: Array<{
  value: MCPTaskAgentProfileDefault;
  labelKey: string;
  descriptionKey: string;
}> = [
  {
    value: "current_task",
    labelKey: "settings:mcpTaskProfileCurrentTask",
    descriptionKey: "settings:mcpTaskProfileCurrentTaskDescription",
  },
  {
    value: "workspace_default",
    labelKey: "settings:mcpTaskProfileWorkspaceDefault",
    descriptionKey: "settings:mcpTaskProfileWorkspaceDefaultDescription",
  },
];

function MCPTaskProfileScopeDescription() {
  const { t } = useTranslation();
  return (
    <div className="space-y-2">
      <p>{t("settings:useThisSettingWhenAnAgent")}</p>
      <p>
        <Trans i18nKey="settings:mcpCreateTaskScope">
          <code className="rounded-sm bg-muted px-1 py-0.5 text-foreground">
            create_task_kandev
          </code>{" "}
          creates new tasks and subtasks. This setting applies only when the call omits{" "}
          <code className="rounded-sm bg-muted px-1 py-0.5 text-foreground">agent_profile_id</code>.
        </Trans>
      </p>
      <p>
        <Trans i18nKey="settings:mcpSpawnSessionScope">
          <code className="rounded-sm bg-muted px-1 py-0.5 text-foreground">
            spawn_session_kandev
          </code>{" "}
          and tasks you create yourself are not affected. An explicitly selected profile always
          wins.
        </Trans>
      </p>
      <p>
        <Trans i18nKey="settings:mcpAffectedToolsHelp">
          <code>create_task_kandev</code> creates a separate task. <code>spawn_session_kandev</code>{" "}
          adds a session to the current task, so it does not use this preference.
        </Trans>
      </p>
      {OPTIONS.map((option) => (
        <p key={option.value}>
          <strong>{t(option.labelKey)}: </strong>
          {t(option.descriptionKey)}
        </p>
      ))}
    </div>
  );
}

function MCPTaskProfileSelect({
  value,
  isDirty,
  onValueChange,
  ariaDescribedBy,
}: {
  value: MCPTaskAgentProfileDefault;
  isDirty: boolean;
  onValueChange: (value: MCPTaskAgentProfileDefault) => void;
  ariaDescribedBy?: string;
}) {
  const { t } = useTranslation();
  return (
    <Select
      value={value}
      onValueChange={(next) => onValueChange(next as MCPTaskAgentProfileDefault)}
    >
      <SelectTrigger
        id="mcp-task-profile-default"
        aria-label={t(PROFILE_LABEL_KEY)}
        aria-describedby={ariaDescribedBy}
        data-settings-dirty={isDirty}
        className={settingsSelectTriggerClassName + " w-full cursor-pointer"}
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {OPTIONS.map((option) => (
          <SelectItem key={option.value} value={option.value}>
            {t(option.labelKey)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

export function MCPTaskAgentProfileDefaultSettings({
  presentation = "card",
}: {
  presentation?: SettingsPresentation;
}) {
  const { t } = useTranslation();
  const preference = useAppStore((state) => state.userSettings.mcpTaskAgentProfileDefault);
  const setUserSettings = useAppStore((state) => state.setUserSettings);
  const storeApi = useAppStoreApi();
  const { saved, setSaved, draft, setDraft, isDirty } = useSettingsDraft(preference);

  useSettingsSaveContributor({
    id: "general-mcp-task-agent-profile-default",
    order: 10,
    revision: draft,
    isDirty,
    save: async (revision) => {
      const submitted = revision as MCPTaskAgentProfileDefault;
      await updateUserSettings({ mcp_task_agent_profile_default: submitted });
      setSaved(submitted);
      setUserSettings({
        ...storeApi.getState().userSettings,
        mcpTaskAgentProfileDefault: submitted,
      });
    },
    discard: () => setDraft(saved),
  });

  const row = (
    <SettingsRow
      label={t(PROFILE_LABEL_KEY)}
      description={t("settings:agentProfileShort")}
      info={
        <SettingsInfo label={t(PROFILE_LABEL_KEY)}>
          <MCPTaskProfileScopeDescription />
        </SettingsInfo>
      }
      descriptionId="mcp-task-profile-description"
      controlId="mcp-task-profile-default"
      discoveryTargetId={GENERAL_SETTINGS_TARGETS.agentTaskProfile}
      isDirty={isDirty}
      control={
        <MCPTaskProfileSelect
          value={draft}
          isDirty={isDirty}
          onValueChange={setDraft}
          ariaDescribedBy="mcp-task-profile-description"
        />
      }
    />
  );
  if (presentation === "row") return row;
  return (
    <SettingsGroup
      title={t(PROFILE_LABEL_KEY)}
      description={t("settings:agentProfileShort")}
      isDirty={isDirty}
      discoveryTargetId={GENERAL_SETTINGS_TARGETS.agentTaskProfile}
      data-testid="mcp-task-profile-default-card"
    >
      {row}
    </SettingsGroup>
  );
}
