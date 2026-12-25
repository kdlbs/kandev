type PlanModeStep = {
  id: string;
  events?: { on_enter?: ReadonlyArray<{ type: string }> };
};

/**
 * Whether the task's current step puts the session in plan mode: the step
 * enables plan mode itself, or a move turned it on when the session entered
 * this step (recorded in `plan_mode_step_id`).
 */
export function stepPlanModeApplies(
  step: PlanModeStep | undefined,
  sessionMetadata: Record<string, unknown> | null | undefined,
): boolean {
  if (!step) return false;
  if (step.events?.on_enter?.some((action) => action.type === "enable_plan_mode")) return true;
  return sessionMetadata?.plan_mode_step_id === step.id;
}
