"use client";

import { useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { Switch } from "@kandev/ui/switch";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { updateUserSettings } from "@/lib/api";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import { mapLatestUserSettingsResponse } from "@/lib/ssr/user-settings";
import { SettingsRow } from "./settings-group";
import { useSettingsSaveContributor } from "./settings-save-provider";

/** Edits the per-user preference that gives medium tasks a priority icon like the others. */
export function MediumPriorityIconSettings() {
  const { t } = useTranslation();
  const saved = useAppStore((state) => state.userSettings.showMediumPriorityIcon);
  const setUserSettings = useAppStore((state) => state.setUserSettings);
  const storeApi = useAppStoreApi();
  /** The unsaved choice, or null while the switch follows the saved value. */
  const [edit, setEdit] = useState<boolean | null>(null);
  const saving = useRef(false);
  const checked = edit ?? saved;
  const isDirty = checked !== saved;

  // Switching back to the saved value ends the edit, except during a save: the
  // saved value is about to change then, and the choice must outlive that.
  const choose = (next: boolean) => setEdit(next === saved && !saving.current ? null : next);

  useEffect(() => {
    setEdit((choice) => {
      if (saving.current) return choice;
      return choice === storeApi.getState().userSettings.showMediumPriorityIcon ? null : choice;
    });
  }, [saved, storeApi]);

  useSettingsSaveContributor({
    id: "general-medium-priority-icon",
    revision: Number(checked),
    isDirty,
    save: async (revision) => {
      const submitted = Boolean(revision);
      saving.current = true;
      try {
        const response = await updateUserSettings({ show_medium_priority_icon: submitted });
        const current = storeApi.getState().userSettings;
        const latest = mapLatestUserSettingsResponse(response, current);
        if (latest !== current) setUserSettings(latest);
        setEdit((choice) => (choice === submitted ? null : choice));
      } finally {
        saving.current = false;
        const latestSaved = storeApi.getState().userSettings.showMediumPriorityIcon;
        setEdit((choice) => (choice === latestSaved ? null : choice));
      }
    },
    discard: () => setEdit(null),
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
          checked={checked}
          data-settings-dirty={isDirty}
          onCheckedChange={choose}
          className="shrink-0 cursor-pointer"
        />
      }
    />
  );
}
