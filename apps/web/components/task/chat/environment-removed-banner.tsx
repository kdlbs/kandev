"use client";

import { useState } from "react";
import { IconRefreshAlert } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useTranslation } from "react-i18next";
import { NewSessionDialog } from "@/components/task/new-session-dialog";

/** Replaces the composer of a session whose environment a reset deleted. */
export function EnvironmentRemovedBanner({
  taskId,
  workspaceId,
}: {
  taskId: string;
  workspaceId?: string | null;
}) {
  const { t } = useTranslation();
  const [dialogOpen, setDialogOpen] = useState(false);
  return (
    <>
      <div
        role="status"
        data-testid="environment-removed-banner"
        className="flex min-w-0 flex-wrap items-center justify-between gap-2 rounded border border-border p-3"
      >
        <p className="flex min-w-0 flex-1 basis-60 gap-2 text-sm">
          <IconRefreshAlert
            className="mt-0.5 size-4 shrink-0 text-muted-foreground"
            aria-hidden="true"
          />
          <span className="min-w-0">{t("task:environmentRemovedSessionNotice")}</span>
        </p>
        <Button
          type="button"
          variant="outline"
          data-testid="environment-removed-new-session"
          onClick={() => setDialogOpen(true)}
          className={controlSizingClassName("standard", "cursor-pointer max-md:w-full")}
        >
          {t("task:environmentRemovedStartNewSession")}
        </Button>
      </div>
      <NewSessionDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        taskId={taskId}
        workspaceId={workspaceId}
      />
    </>
  );
}
