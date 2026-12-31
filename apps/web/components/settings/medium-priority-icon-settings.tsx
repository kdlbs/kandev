"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Switch } from "@kandev/ui/switch";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { updateUserSettings } from "@/lib/api";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import { SettingsRow } from "./settings-group";
import { useSettingsSaveContributor } from "./settings-save-provider";

/** Edits the per-user preference that gives medium tasks a priority icon like the others. */
export function MediumPriorityIconSettings() {
  const { t } = useTranslation();
  const showMediumPriorityIcon = useAppStore((state) => state.userSettings.showMediumPriorityIcon);
  const setUserSettings = useAppStore((state) => state.setUserSettings);
  const storeApi = useAppStoreApi();
  const [saved, setSaved] = useState(showMediumPriorityIcon);
  const [draft, setDraft] = useState(showMediumPriorityIcon);
  const draftRef = useRef(draft);
  draftRef.current = draft;
  const isDirty = draft !== saved;

  useEffect(() => {
    setSaved((previous) => {
      if (draftRef.current === previous) setDraft(showMediumPriorityIcon);
      return showMediumPriorityIcon;
    });
  }, [showMediumPriorityIcon]);

  useSettingsSaveContributor({
    id: "general-medium-priority-icon",
    revision: Number(draft),
    isDirty,
    save: async (revision) => {
      const submitted = Boolean(revision);
      await updateUserSettings({ show_medium_priority_icon: submitted });
      setSaved(submitted);
      setUserSettings({
        ...storeApi.getState().userSettings,
        showMediumPriorityIcon: submitted,
      });
    },
    discard: () => setDraft(saved),
  });

  return (
    <SettingsRow
      data-testid="medium-priority-icon-settings-row"
      label={t("settings:showMediumPriorityIcon")}
      description={t("settings:showMediumPriorityIconDescription")}
      controlId="show-medium-priority-icon"
      touchTarget="switch"
      discoveryTargetId={GENERAL_SETTINGS_TARGETS.mediumPriorityIcon}
      isDirty={isDirty}
      control={
        <Switch
          id="show-medium-priority-icon"
          checked={draft}
          data-settings-dirty={isDirty}
          onCheckedChange={setDraft}
          className="shrink-0 cursor-pointer"
        />
      }
    />
  );
}
