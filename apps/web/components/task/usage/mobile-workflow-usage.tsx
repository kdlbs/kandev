"use client";

import { useState } from "react";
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { useWorkflowUsage } from "@/hooks/domains/session/use-workflow-usage";
import type { TaskWorkflowUsage } from "@/lib/types/workflow-usage";
import type { WorkflowUsageMetric } from "@/lib/utils/workflow-usage";
import { WorkflowUsageSteps } from "./workflow-usage-steps";
import {
  EarlierVisitsNotice,
  WorkflowUsageMetricSelector,
  WorkflowUsageStatus,
  WorkflowUsageTotals,
} from "./workflow-usage-summary";
import { WorkflowUsageVisitTimeline } from "./workflow-usage-timeline";

function PhoneBreakdownTabs({ usage }: { usage: TaskWorkflowUsage }) {
  const { t } = useTranslation();
  const [metric, setMetric] = useState<WorkflowUsageMetric>("cost");
  return (
    <Tabs defaultValue="steps" className="gap-3">
      <TabsList className="h-auto w-full group-data-horizontal/tabs:h-auto">
        <TabsTrigger value="steps" className="min-h-11">
          {t("task:workflowUsage.stepsTab")}
        </TabsTrigger>
        <TabsTrigger value="timeline" className="min-h-11">
          {t("task:workflowUsage.timelineTab")}
        </TabsTrigger>
      </TabsList>
      <TabsContent value="steps" className="space-y-3">
        <WorkflowUsageMetricSelector metric={metric} onChange={setMetric} />
        <WorkflowUsageSteps usage={usage} metric={metric} detailed />
      </TabsContent>
      <TabsContent value="timeline">
        <WorkflowUsageVisitTimeline usage={usage} />
      </TabsContent>
    </Tabs>
  );
}

function PhoneBreakdownBody({ taskId }: { taskId: string }) {
  const state = useWorkflowUsage(taskId, true);
  return (
    <div className="min-h-0 flex-1 space-y-3 overflow-y-auto overflow-x-hidden">
      <WorkflowUsageStatus state={state} />
      {state.data && (
        <>
          <WorkflowUsageTotals usage={state.data} />
          <PhoneBreakdownTabs usage={state.data} />
          <EarlierVisitsNotice state={state} />
        </>
      )}
    </div>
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
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        data-testid="workflow-usage-surface"
        showCloseButton={false}
        enterConfirms={false}
        className="flex h-dvh w-full max-w-full flex-col gap-3 overflow-hidden rounded-none p-3 sm:max-w-none"
      >
        <DialogHeader className="flex-row items-center gap-2 text-left">
          <DialogClose asChild>
            <Button variant="ghost" className="size-11 p-0" aria-label={t("common:back")}>
              <IconArrowLeft className="h-4 w-4" />
            </Button>
          </DialogClose>
          <div>
            <DialogTitle className="text-sm">{t("task:panelWorkflowUsage")}</DialogTitle>
            <DialogDescription className="text-xs">
              {t("task:workflowUsage.allTime")}
            </DialogDescription>
          </div>
        </DialogHeader>
        {open && <PhoneBreakdownBody taskId={taskId} />}
      </DialogContent>
    </Dialog>
  );
}
