"use client";

import { IconListCheck } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import type { Workflow } from "@/lib/types/http";
import { cn } from "@/lib/utils";

export function buildWorkflowTasksHref(workflow: Pick<Workflow, "id" | "workspace_id">): string {
  const params = new URLSearchParams({
    workspace: workflow.workspace_id,
    workflow: workflow.id,
  });
  return `/tasks?${params.toString()}`;
}

export function WorkflowTasksLink({
  workflow,
  className,
}: {
  workflow: Pick<Workflow, "id" | "name" | "workspace_id">;
  className?: string;
}) {
  const { t } = useTranslation();
  return (
    <Link
      href={buildWorkflowTasksHref(workflow)}
      aria-label={t("workflows:viewTasksForWorkflow", { workflowName: workflow.name })}
      data-testid={`workflow-view-tasks-${workflow.id}`}
      className={cn(
        "inline-flex min-h-7 shrink-0 items-center justify-center gap-2 rounded-md px-3 text-sm text-muted-foreground transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring max-md:min-h-11 [@media(pointer:coarse)]:min-h-11",
        className,
      )}
    >
      <IconListCheck className="h-4 w-4" aria-hidden="true" />
      {t("workflows:viewTasks")}
    </Link>
  );
}
