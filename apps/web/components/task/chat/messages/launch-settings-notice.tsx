import { useTranslation } from "react-i18next";
import { SimpleStatusMessage } from "./simple-status-message";
import { safeProviderLabel } from "./safe-provider-label";

type LaunchSettingNoticeOption = {
  id?: unknown;
  name?: unknown;
  value?: unknown;
  current_value?: unknown;
  current_choice_name?: unknown;
};

function noticeOption(value: unknown): LaunchSettingNoticeOption | null {
  if (typeof value !== "object" || value === null || Array.isArray(value)) return null;
  return value as LaunchSettingNoticeOption;
}

export function LaunchSettingsNotice({ options }: { options: unknown }) {
  const { t } = useTranslation();
  const entries = Array.isArray(options)
    ? options
        .map(noticeOption)
        .filter((option): option is LaunchSettingNoticeOption => option !== null)
    : [];

  const lines = entries.map((entry) => {
    const option = safeProviderLabel(entry.name) || safeProviderLabel(entry.id);
    const saved = safeProviderLabel(entry.value);
    if (!option || !saved) return t("task:launchSettingsUnavailableGeneric");

    const rawCurrentValue = entry.current_value;
    if (typeof rawCurrentValue !== "string" || rawCurrentValue === "") {
      return t("task:launchSettingsUnavailableDefault", { option, saved });
    }
    const currentValue = safeProviderLabel(rawCurrentValue);
    if (!currentValue) return t("task:launchSettingsUnavailableGeneric");
    const current = safeProviderLabel(entry.current_choice_name) || currentValue;
    return t("task:launchSettingsUnavailableWithCurrent", { option, saved, current });
  });

  return (
    <SimpleStatusMessage
      message={lines.length > 0 ? lines.join(" ") : t("task:launchSettingsUnavailableGeneric")}
    />
  );
}
