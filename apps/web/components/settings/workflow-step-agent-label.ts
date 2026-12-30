import type { TFunction } from "i18next";
import type { AgentProfileOption } from "@/lib/state/slices/settings/types";
import type { WorkflowStep } from "@/lib/types/http";
import { hasOnEnterAction } from "./workflow-pipeline-editor-helpers";

/** True when nothing on the step asks for an agent, as in a backlog or done step. */
export function hasNoAgentSetup(step: WorkflowStep): boolean {
  return (
    !step.agent_profile_id &&
    !step.session_target &&
    !step.prompt?.trim() &&
    !(step.events?.on_enter ?? []).length
  );
}

export function sessionSourceStep(
  step: WorkflowStep,
  steps: WorkflowStep[],
): WorkflowStep | undefined {
  const target = step.session_target;
  return target?.kind === "step"
    ? steps.find((candidate) => candidate.id === target.step_id)
    : undefined;
}

/** Names the step's agent choice as it reads in "Start automatically with ...". */
export function agentChoiceLabel(
  step: WorkflowStep,
  steps: WorkflowStep[],
  profiles: AgentProfileOption[],
  t: TFunction,
): string {
  if (step.session_target?.kind === "initial") return t("workflows:stepRuleInitialConversation");
  if (step.session_target) {
    return t("workflows:stepRuleConversationFromStep", {
      stepName: sessionSourceStep(step, steps)?.name ?? t("workflows:sessionTargetMissing"),
    });
  }
  if (!step.agent_profile_id) return t("workflows:stepRuleDefaultAgent");
  return profileLabel(step.agent_profile_id, profiles) ?? t("workflows:profileUnavailable");
}

export function profileLabel(
  profileId: string | undefined,
  profiles: AgentProfileOption[],
): string | undefined {
  return profiles.find((profile) => profile.id === profileId)?.label;
}

/** The step's agent as a card heading: "Default agent", "Continues Plan" or a profile. */
export function agentCardLabel(
  step: WorkflowStep,
  steps: WorkflowStep[],
  profiles: AgentProfileOption[],
  t: TFunction,
): string {
  if (hasNoAgentSetup(step)) return t("workflows:stepCardNoAgent");
  if (step.session_target?.kind === "initial") return t("workflows:stepCardContinuesFirst");
  if (step.session_target) {
    return t("workflows:stepCardContinues", {
      step: sessionSourceStep(step, steps)?.name ?? t("workflows:sessionTargetMissing"),
    });
  }
  if (!step.agent_profile_id) return t("workflows:defaultAgent");
  return profileLabel(step.agent_profile_id, profiles) ?? t("workflows:profileUnavailable");
}

export function startsAutomatically(step: WorkflowStep): boolean {
  return hasOnEnterAction(step, "auto_start_agent");
}
