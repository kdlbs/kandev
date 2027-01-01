"use client";

import { useTranslation } from "react-i18next";
import { IconActivity } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { COMPOSER_STATUS_ACTION_CLASS } from "../composer-status-item";

type UnknownJobsLabelProps = {
  count: number;
  onOpen: () => void;
};

export function UnknownJobsLabel({ count, onOpen }: UnknownJobsLabelProps) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      data-testid="background-work-unknown-label"
      className={cn(COMPOSER_STATUS_ACTION_CLASS, "min-w-0 max-w-full")}
      onClick={onOpen}
    >
      <IconActivity aria-hidden="true" />
      <span className="truncate">{t("task:backgroundUnknownJobs", { count })}</span>
    </button>
  );
}
