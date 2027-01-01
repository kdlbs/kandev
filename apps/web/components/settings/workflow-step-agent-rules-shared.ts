import type { WorkflowStep } from "@/lib/types/http";
import type { AgentRule, OnEnterAction } from "@/lib/types/workflow-actions";

export function agentRules(step: WorkflowStep): AgentRule[] {
  return step.events?.on_enter?.find((a) => a.type === "select_agent_profile")?.config.rules ?? [];
}

export function withAgentRules(step: WorkflowStep, rules: AgentRule[]): Partial<WorkflowStep> {
  const actions = step.events?.on_enter ?? [];
  const next: OnEnterAction = { type: "select_agent_profile", config: { rules } };
  const on_enter: OnEnterAction[] = actions.filter((a) => a.type !== next.type);
  const index = actions.findIndex((a) => a.type === next.type);
  if (rules.length) on_enter.splice(index < 0 ? on_enter.length : index, 0, next);
  return { events: { ...step.events, on_enter } };
}
