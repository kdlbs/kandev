"use client";

import { IconAlertTriangle, IconLoader2 } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";

export function TaskEditHydrationNotice({
  status,
  onRetry,
}: {
  status: "idle" | "loading" | "ready" | "error";
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  if (status !== "loading" && status !== "error") return null;
  const failed = status === "error";
  return (
    <div
      className="flex min-h-11 items-center gap-2 rounded-md border border-border bg-muted/40 px-3 py-2 text-sm text-muted-foreground"
      data-testid={failed ? "edit-task-hydration-error" : "edit-task-hydration-loading"}
      role={failed ? "alert" : "status"}
    >
      {failed ? (
        <IconAlertTriangle className="h-4 w-4 shrink-0 text-amber-500" />
      ) : (
        <IconLoader2 className="h-4 w-4 shrink-0 animate-spin" />
      )}
      <span className="flex-1">
        {failed ? t("task:failedToLoadFullTaskDetails") : t("task:loadingFullTaskDetails")}
      </span>
      {failed && (
        <Button
          type="button"
          variant="outline"
          className="min-h-11 cursor-pointer"
          onClick={onRetry}
          data-testid="edit-task-hydration-retry"
        >
          {t("task:retry")}
        </Button>
      )}
    </div>
  );
}
