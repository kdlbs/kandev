"use client";

import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { useWorkflowUsage } from "@/hooks/domains/session/use-workflow-usage";
import { useOpenWorkflowUsage } from "@/hooks/domains/task/use-open-workflow-usage";
import { cn } from "@/lib/utils";
import { UsageActivity } from "./usage-activity";
import { WorkflowUsageSummary } from "./workflow-usage-summary";

const TAB_CLASS =
  "h-auto flex-none rounded-none border-0 border-b-2 border-transparent px-0 text-sm font-normal after:hidden data-[state=active]:border-primary data-[state=active]:font-semibold";

/** One header row, then Conversation by default or Workflow for the whole task. */
export function UsageTabs({
  taskId,
  close,
  touch,
  children,
}: {
  taskId: string;
  close: () => void;
  /** Sizes the header for the drawer instead of the popover. */
  touch?: boolean;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const openBreakdown = useOpenWorkflowUsage();
  const [tab, setTab] = useState("conversation");
  const workflow = useWorkflowUsage(taskId, true);
  const tabClass = cn(TAB_CLASS, touch ? "min-h-11" : "min-h-7");
  return (
    <Tabs value={tab} onValueChange={setTab} className="gap-3">
      <div
        className={cn(
          "sticky top-0 z-10 flex items-center justify-between gap-2",
          // Negative margins cancel the scroll container's padding, so no content shows around it.
          touch ? "-mx-2 bg-background px-2" : "-mx-3 bg-popover px-3 pt-3",
        )}
      >
        <TabsList variant="line" className="h-auto gap-4 p-0 group-data-horizontal/tabs:h-auto">
          <TabsTrigger value="conversation" className={tabClass}>
            {t("task:workflowUsage.conversationTab")}
          </TabsTrigger>
          <TabsTrigger value="workflow" className={tabClass}>
            {t("task:workflowUsage.workflowTab")}
          </TabsTrigger>
        </TabsList>
        <div className="flex min-w-0 items-center gap-1">
          <UsageActivity activity={workflow.data?.activity} />
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className={touch ? "size-11" : "size-7"}
            aria-label={t("common:close")}
            onClick={close}
          >
            <IconX className="size-4" />
          </Button>
        </div>
      </div>
      <TabsContent value="conversation">{children}</TabsContent>
      <TabsContent value="workflow">
        <WorkflowUsageSummary
          state={workflow}
          onViewBreakdown={() => {
            close();
            openBreakdown(taskId);
          }}
        />
      </TabsContent>
    </Tabs>
  );
}
