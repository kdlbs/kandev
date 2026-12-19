"use client";

import { useSettingsDraft } from "./use-settings-draft";
import { useTranslation } from "react-i18next";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useAppStore, useAppStoreApi } from "@/components/state-provider";
import { updateUserSettings } from "@/lib/api";
import { isUserSettingsResponseCurrent } from "@/lib/settings/user-settings-revision";
import { mapUserSettingsResponse } from "@/lib/ssr/user-settings";
import { SettingsRow } from "./settings-group";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import { SettingsSaveDeferredError, useSettingsSaveContributor } from "./settings-save-provider";
import type { RepositoryPickerSort } from "@/lib/state/slices/settings/types";

export function RepositoryOrderSettings() {
  const { t } = useTranslation();
  const loaded = useAppStore((state) => state.userSettings.loaded);
  const preference = useAppStore((state) => state.userSettings.repositoryPickerSort);
  const setUserSettings = useAppStore((state) => state.setUserSettings);
  const storeApi = useAppStoreApi();
  const { saved, setSaved, draft, setDraft, isDirty } = useSettingsDraft(preference);

  useSettingsSaveContributor({
    id: "general-repository-order",
    order: 20.5,
    revision: draft,
    isDirty,
    save: async (revision) => {
      const submitted = revision as RepositoryPickerSort;
      const settingsAtSubmit = storeApi.getState().userSettings;
      const response = await updateUserSettings({ repository_picker_sort: submitted });
      const state = storeApi.getState();
      if (
        !isUserSettingsResponseCurrent(
          response.settings.revision,
          state.userSettings.revision,
          state.userSettings === settingsAtSubmit,
        )
      ) {
        throw new SettingsSaveDeferredError();
      }
      if (response.settings.repository_picker_sort !== submitted) {
        throw new Error("Repository order was not confirmed");
      }
      setSaved(submitted);
      setUserSettings(mapUserSettingsResponse(response, state.userSettings));
    },
    discard: () => setDraft(saved),
  });

  return (
    <SettingsRow
      label={t("settings:repositoryOrder")}
      description={t("settings:repositoryOrderDescription")}
      descriptionId="repository-order-description"
      controlId="repository-order"
      isDirty={isDirty}
      discoveryTargetId={GENERAL_SETTINGS_TARGETS.repositoryOrder}
      data-testid="repository-order-card"
      control={
        <Select
          disabled={!loaded}
          value={draft}
          onValueChange={(value) => setDraft(value as RepositoryPickerSort)}
        >
          <SelectTrigger
            id="repository-order"
            className="max-md:w-full max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            data-settings-dirty={isDirty}
            aria-describedby="repository-order-description"
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem
              className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
              value="recent"
            >
              {t("settings:repositoryOrderRecent")}
            </SelectItem>
            <SelectItem
              className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
              value="frequent"
            >
              {t("settings:repositoryOrderFrequent")}
            </SelectItem>
            <SelectItem
              className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
              value="alphabetical"
            >
              {t("settings:repositoryOrderAlphabetical")}
            </SelectItem>
          </SelectContent>
        </Select>
      }
    />
  );
}
