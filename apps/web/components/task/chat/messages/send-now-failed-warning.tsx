import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";

export function SendNowFailedWarning() {
  const { t } = useTranslation();
  return (
    <div
      className="flex items-start gap-3 rounded border border-amber-500/30 bg-amber-500/5 px-3 py-2 text-xs"
      data-testid="send-now-failed-warning"
      role="alert"
    >
      <IconAlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-amber-500" />
      <div className="min-w-0 space-y-1">
        <p className="break-words font-medium text-amber-600 dark:text-amber-400">
          {t("task:sendNowFailedWarning")}
        </p>
        <p className="break-words text-muted-foreground">{t("task:sendNowFailedReturned")}</p>
      </div>
    </div>
  );
}
