"use client";

import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { useWorkflowUsage } from "@/hooks/domains/session/use-workflow-usage";
import { useOpenWorkflowUsage } from "@/hooks/domains/task/use-open-workflow-usage";
import { WorkflowUsageSummary } from "./workflow-usage-summary";

const TAB_CLASS = "min-h-11 cursor-pointer pointer-fine:min-h-7";

/** Conversation stays the default; Workflow covers the whole task. */
export function UsageTabs({
  taskId,
  close,
  children,
}: {
  taskId: string;
  close: () => void;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const openBreakdown = useOpenWorkflowUsage();
  const [tab, setTab] = useState("conversation");
  const workflow = useWorkflowUsage(taskId, tab === "workflow");
  return (
    <Tabs value={tab} onValueChange={setTab} className="gap-3">
      <TabsList className="h-auto w-full group-data-horizontal/tabs:h-auto">
        <TabsTrigger value="conversation" className={TAB_CLASS}>
          {t("task:workflowUsage.conversationTab")}
        </TabsTrigger>
        <TabsTrigger value="workflow" className={TAB_CLASS}>
          {t("task:workflowUsage.workflowTab")}
        </TabsTrigger>
      </TabsList>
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
