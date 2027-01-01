"use client";

import { useTranslation } from "react-i18next";
import { IconAlertTriangle, IconLoader2, IconUserCheck } from "@tabler/icons-react";
import Link from "@/components/routing/app-link";
import { useAppStore } from "@/components/state-provider";
import type { EnvironmentSetupTask } from "@/lib/api/domains/environment-setup-api";
import { linkToTask } from "@/lib/links";
import { usePathname } from "@/lib/routing/client-router";
import { cn } from "@/lib/utils";
import { useSetupTasks } from "./use-setup-tasks";

const STAGE_LABEL_KEYS: Record<EnvironmentSetupTask["stage"], string> = {
  agent: "task:environmentSetupStageAgent",
  review: "task:environmentSetupStageReview",
  check: "task:environmentSetupStageCheck",
};

/** The spinner already says a stage is running, so only a waiting one is named. */
function needsUser(task: EnvironmentSetupTask): boolean {
  return task.stage === "review" || Boolean(task.check_failed);
}

function StageIcon({ task }: { task: EnvironmentSetupTask }) {
  if (task.stage === "review") {
    return <IconUserCheck className="size-3.5 shrink-0 text-amber-600" aria-hidden="true" />;
  }
  if (task.check_failed) {
    return <IconAlertTriangle className="size-3.5 shrink-0 text-amber-600" aria-hidden="true" />;
  }
  return <IconLoader2 className="size-3.5 shrink-0 animate-spin text-primary" aria-hidden="true" />;
}

/** Links to the workspace's active environment setup tasks. Renders nothing without one. */
export function SetupTaskLinks({ className }: { className?: string }) {
  const { t } = useTranslation();
  const pathname = usePathname();
  const workspaceId = useAppStore((state) => state.workspaces.activeId);
  const tasks = useSetupTasks(workspaceId);
  if (tasks.length === 0) return null;
  return (
    <ul
      className={cn("flex shrink-0 flex-col", className)}
      data-testid="environment-setup-task-links"
    >
      {tasks.map((task) => {
        const href = linkToTask(task.task_id);
        const active = pathname === href;
        return (
          <li key={task.task_id} className="min-w-0">
            <Link
              href={href}
              aria-current={active ? "page" : undefined}
              data-testid={`environment-setup-task-link-${task.task_id}`}
              className={cn(
                "flex min-h-7 min-w-0 cursor-pointer items-center gap-2 rounded-md px-2 text-[13px] hover:bg-muted/60 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11",
                active && "bg-muted/60",
              )}
            >
              <StageIcon task={task} />
              <span className="min-w-0 flex-1 truncate">{task.title}</span>
              <span
                className={
                  needsUser(task) ? "shrink-0 text-[11px] text-muted-foreground" : "sr-only"
                }
              >
                {t(STAGE_LABEL_KEYS[task.stage])}
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
