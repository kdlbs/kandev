"use client";

import { useTranslation } from "react-i18next";

const SECONDS_PER_MINUTE = 60;
const MINUTES_PER_HOUR = 60;

/** Shared texts for the progress notice and the database section. */
export function useMaintenanceText() {
  const { t, i18n } = useTranslation();

  const timeLeft = (seconds: number): string => {
    if (seconds < SECONDS_PER_MINUTE) return t("system:maintenance.timeLeft.underMinute");
    const minutes = Math.round(seconds / SECONDS_PER_MINUTE);
    if (minutes < MINUTES_PER_HOUR) {
      return t("system:maintenance.timeLeft.minutes", { count: minutes });
    }
    return t("system:maintenance.timeLeft.hours", {
      count: Math.round(minutes / MINUTES_PER_HOUR),
    });
  };

  return {
    percentAndTime: (percent: number, secondsRemaining: number | null): string =>
      secondsRemaining === null
        ? t("system:maintenance.percentOnly", { percent })
        : t("system:maintenance.percentWithTime", {
            percent,
            time: timeLeft(secondsRemaining),
          }),
    processed: (count: number): string => t("system:maintenance.processed", { count }),
    remaining: (count: number): string => t("system:maintenance.remaining", { count }),
    runningSince: (startedAt: string): string => {
      const clock = new Date(startedAt).toLocaleTimeString(i18n.language, {
        hour: "2-digit",
        minute: "2-digit",
      });
      return t("system:maintenance.runningSince", { time: clock });
    },
  };
}
