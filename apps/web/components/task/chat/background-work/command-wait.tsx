import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { intlLocale } from "@/lib/i18n/formats";
import { Button } from "@kandev/ui/button";
import type { CommandWait } from "@/lib/types/http";
import { formatDuration } from "../messages/turn-elapsed-time";

export function useCommandLabel(wait?: CommandWait | null) {
  const { t } = useTranslation();
  if (!wait) return undefined;
  switch (wait.phase) {
    case "live":
      return t("task:commandWaitLive", { active: wait.active });
    case "awaiting":
      return t("task:commandWaitAwaiting");
    case "lost":
      return t("task:commandWaitLost");
    case "unknown":
      return t("task:commandWaitUnknown");
    case "inspect":
      return t("task:commandWaitInspect");
  }
}

export function CommandDetails({
  wait,
  onHistory,
  onClose,
}: {
  wait: CommandWait;
  onHistory: () => void;
  onClose?: () => void;
}) {
  const { t } = useTranslation();
  const label = useCommandLabel(wait);
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!wait.active) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [wait.active]);
  return (
    <div data-testid="command-details" className="flex flex-col items-start gap-2 p-4 text-sm">
      <span className="font-medium">{label}</span>
      {wait.started > 0 && (
        <span>
          {t("task:commandWaitElapsed", {
            duration: formatDuration(((wait.active ? now : wait.observed) - wait.started) / 1000),
          })}
        </span>
      )}
      <span className="text-muted-foreground">
        {t("task:commandWaitConfirmed", {
          time: new Date(wait.observed).toLocaleTimeString(intlLocale()),
        })}
      </span>
      {wait.completed + wait.failed + wait.interrupted > 0 && (
        <span>
          {t("task:commandWaitOutcomes", {
            completed: wait.completed,
            failed: wait.failed,
            interrupted: wait.interrupted,
          })}
        </span>
      )}
      {(wait.phase === "inspect" || wait.phase === "unknown") && (
        <p>{t("task:commandWaitGuidance")}</p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          size="sm"
          className="max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          onClick={onHistory}
        >
          {t("task:backgroundJobHistory")}
        </Button>
        {onClose && (
          <Button
            variant="ghost"
            size="sm"
            className="min-h-11"
            data-testid="background-work-summary-close"
            onClick={onClose}
          >
            {t("task:backgroundWorkClose")}
          </Button>
        )}
      </div>
    </div>
  );
}
