import type { PrepareStepInfo } from "@/lib/state/slices/session-runtime/types";

type StepIdentity = Pick<PrepareStepInfo, "kind" | "name">;

/** Whether a step ran the profile's prepare script. Local preparers name the step instead of typing it. */
export function isPrepareScriptStep(step: StepIdentity): boolean {
  return step.kind === "prepare_script" || step.name === "Run setup script";
}

/** Whether a step ran a user-provided environment script. */
export function isEnvironmentScriptStep(step: StepIdentity): boolean {
  return isPrepareScriptStep(step) || step.kind === "environment_setup";
}
