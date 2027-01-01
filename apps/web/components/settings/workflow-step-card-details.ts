import type { TFunction } from "i18next";
import type { WorkflowStep } from "@/lib/types/http";
import { hasOnEnterAction } from "./workflow-pipeline-editor-helpers";
import { startsAutomatically } from "./workflow-step-agent-label";
import { agentRules } from "./workflow-step-agent-rules-shared";
import { configureSessionAction } from "./workflow-session-config-shared";
import { hasCompletionMove } from "./workflow-step-rules";
import { isFinalStep } from "./workflow-step-options";

type Detail = string | false | undefined;

function capacityDetails(step: WorkflowStep, steps: WorkflowStep[], t: TFunction): Detail[] {
  const feeder = steps.find((candidate) => candidate.id === step.pull_from_step_id);
  const limit = step.wip_limit ?? 0;
  const hours = step.auto_archive_after_hours ?? 0;
  return [
    limit > 0 && t("workflows:stepCardLimit", { limit }),
    feeder && t("workflows:stepCardPullsFrom", { step: feeder.name }),
    hours > 0 && t("workflows:stepCardArchives", { hours }),
  ];
}

function movingDetails(step: WorkflowStep, steps: WorkflowStep[], t: TFunction): Detail[] {
  return [
    isFinalStep(step, steps) && step.complete_task_on_enter && t("workflows:stepCardCompletesTask"),
    step.auto_advance_requires_signal &&
      hasCompletionMove(step) &&
      step.early_stop != null &&
      t("workflows:stepCardContinuesAfterEarlyStop"),
    hasCompletionMove(step) &&
      step.cancel_triggers_turn_complete &&
      t("workflows:stepCardContinuesAfterCancel"),
    step.allow_manual_move === false && t("workflows:stepCardNoManualMoves"),
  ];
}

/** Lists what is customized on a step in short phrases, most important first. */
function stepCardDetails(step: WorkflowStep, steps: WorkflowStep[], t: TFunction): string[] {
  const rules = agentRules(step).length;
  const overrides = configureSessionAction(step)?.config?.rules?.length ?? 0;
  const details: Detail[] = [
    rules > 0 && t("workflows:stepCardAgentRules", { count: rules }),
    overrides > 0 && t("workflows:stepCardOverrides", { count: overrides }),
    hasOnEnterAction(step, "enable_plan_mode") && t("workflows:stepCardPlanMode"),
    hasOnEnterAction(step, "reset_agent_context") && t("workflows:stepCardCleanContext"),
    ...movingDetails(step, steps, t),
    ...capacityDetails(step, steps, t),
    step.stage_type === "hold" && t("workflows:stepCardHold"),
    step.show_in_command_panel === false && t("workflows:stepCardHidden"),
  ];
  return details.filter((detail): detail is string => Boolean(detail));
}

/** Splits the start mode from the details so the agent line stays short. */
export function stepCardLines(
  step: WorkflowStep,
  steps: WorkflowStep[],
  t: TFunction,
): { automatic: boolean; details: string } {
  const automatic = startsAutomatically(step);
  const details = stepCardDetails(step, steps, t);
  if (automatic && details.length === 0) {
    return { automatic: false, details: capitalize(t("workflows:stepCardAutomatic")) };
  }
  return { automatic, details: capitalize(details.join(", ")) };
}

function capitalize(text: string): string {
  return text.charAt(0).toLocaleUpperCase() + text.slice(1);
}
