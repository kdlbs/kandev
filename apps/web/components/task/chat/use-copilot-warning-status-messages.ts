"use client";

import { useMemo } from "react";
import { sessionId as toSessionId, taskId as toTaskId, type Message } from "@/lib/types/http";
import { copilotManagedPluginsWarningMessageId } from "@/lib/copilot-managed-plugins-warning";
import { copilotSkillBudgetWarningMessageId } from "@/lib/copilot-skill-budget-warning";

function useCopilotManagedPluginsWarningMessage(
  sessionId: string | null,
  taskId: string | null,
  warningAt: string | undefined,
) {
  return useMemo(() => {
    if (!sessionId || !taskId || !warningAt) return undefined;
    return [
      {
        id: copilotManagedPluginsWarningMessageId(sessionId),
        session_id: toSessionId(sessionId),
        task_id: toTaskId(taskId),
        author_type: "agent",
        type: "status",
        created_at: warningAt,
        content: "",
        metadata: { kind: "copilot_managed_plugins_warning" },
      } satisfies Message,
    ];
  }, [sessionId, taskId, warningAt]);
}

function useCopilotSkillBudgetWarningMessage(
  sessionId: string | null,
  taskId: string | null,
  warningAt: string | undefined,
  warningText: string | undefined,
) {
  return useMemo(() => {
    if (!sessionId || !taskId || !warningAt || !warningText) return undefined;
    return [
      {
        id: copilotSkillBudgetWarningMessageId(sessionId),
        session_id: toSessionId(sessionId),
        task_id: toTaskId(taskId),
        author_type: "agent",
        type: "status",
        created_at: warningAt,
        content: warningText,
        metadata: { kind: "copilot_skill_budget_warning" },
      } satisfies Message,
    ];
  }, [sessionId, taskId, warningAt, warningText]);
}

/** Local warning rows rendered outside the persisted transcript. */
export function useCopilotWarningStatusMessages(args: {
  enabled: boolean;
  sessionId: string | null;
  taskId: string | null;
  managedPluginsWarningAt: string | undefined;
  skillBudgetWarningAt: string | undefined;
  skillBudgetWarningText: string | undefined;
}) {
  const managed = useCopilotManagedPluginsWarningMessage(
    args.enabled ? args.sessionId : null,
    args.enabled ? args.taskId : null,
    args.enabled ? args.managedPluginsWarningAt : undefined,
  );
  const skillBudget = useCopilotSkillBudgetWarningMessage(
    args.enabled ? args.sessionId : null,
    args.enabled ? args.taskId : null,
    args.enabled ? args.skillBudgetWarningAt : undefined,
    args.enabled ? args.skillBudgetWarningText : undefined,
  );
  return useMemo(() => {
    const combined = [...(managed ?? []), ...(skillBudget ?? [])];
    return combined.length > 0 ? combined : undefined;
  }, [managed, skillBudget]);
}
