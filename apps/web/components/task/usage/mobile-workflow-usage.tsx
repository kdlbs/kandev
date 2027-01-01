"use client";

import { useTranslation } from "react-i18next";
import { IconArrowLeft } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@kandev/ui/dialog";
import { useWorkflowUsage } from "@/hooks/domains/session/use-workflow-usage";
import { UsageActivity } from "./usage-activity";
import { WorkflowUsageBreakdown } from "./workflow-usage-panel";
import { WorkflowUsageSteps } from "./workflow-usage-steps";

function PhoneBreakdown({ taskId }: { taskId: string }) {
  const { t } = useTranslation();
  const state = useWorkflowUsage(taskId, true);
  return (
    <>
      <DialogHeader className="flex-row items-center gap-2 text-left">
        <DialogClose asChild>
          <Button variant="ghost" className="size-11 p-0" aria-label={t("common:back")}>
            <IconArrowLeft className="h-4 w-4" />
          </Button>
        </DialogClose>
        <div className="min-w-0 flex-1">
          <DialogTitle className="truncate text-sm">
            {state.data?.workflow_name || t("task:panelWorkflowUsage")}
          </DialogTitle>
          <DialogDescription className="text-xs">
            {t("task:workflowUsage.allTime")}
          </DialogDescription>
        </div>
        <UsageActivity activity={state.data?.activity} />
      </DialogHeader>
      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto overflow-x-hidden px-1.5 pb-[env(safe-area-inset-bottom)]">
        <WorkflowUsageBreakdown
          state={state}
          steps={(usage, metric) => <WorkflowUsageSteps usage={usage} metric={metric} />}
        />
      </div>
    </>
  );
}

export function MobileWorkflowUsage({
  taskId,
  open,
  onOpenChange,
}: {
  taskId: string;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        data-testid="workflow-usage-surface"
        showCloseButton={false}
        enterConfirms={false}
        className="flex h-dvh w-full max-w-full flex-col gap-3 overflow-hidden rounded-none p-3 sm:max-w-none"
      >
        {open && <PhoneBreakdown taskId={taskId} />}
      </DialogContent>
    </Dialog>
  );
}
