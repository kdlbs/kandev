import { isPrepareScriptStep } from "@/lib/prepare/environment-script-step";
import type { PrepareStepInfo } from "@/lib/state/slices/session-runtime/types";

const REQUIRED_STEPS_FAILURE = /^required environment steps? failed(?::|$)/;

export function isStoppedPreparationFailure(
  errorMessage: string | null | undefined,
  steps: PrepareStepInfo[],
): boolean {
  if (!errorMessage) return false;
  const isRequiredStepsFailure = REQUIRED_STEPS_FAILURE.test(errorMessage.trim());
  const isUnconfirmedStop = errorMessage.trim() === "environment_script_not_stopped";
  return (
    (isRequiredStepsFailure || isUnconfirmedStop) &&
    steps.some((step) => step.status === "failed" && isPrepareScriptStep(step))
  );
}
