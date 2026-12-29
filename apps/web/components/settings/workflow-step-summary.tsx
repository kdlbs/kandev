"use client";

import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { IconAdjustmentsHorizontal, IconArrowRight, IconChevronRight } from "@tabler/icons-react";
import { AgentLogo } from "@/components/agent-logo";
import { useAvailableAgents } from "@/hooks/domains/settings/use-available-agents";
import { useHealthyAgentProfiles } from "@/hooks/domains/settings/use-healthy-agent-profiles";
import type { AvailableAgent, WorkflowStep } from "@/lib/types/http";
import type { ConfigureSessionRule } from "@/lib/types/workflow-actions";
import { hasOnEnterAction, hasOnExitAction } from "./workflow-pipeline-editor-helpers";
import { buildAgentChoices, configureSessionAction } from "./workflow-session-config-shared";
import { hasCompletionMove } from "./workflow-step-rules";

export type StepSettingsGroupId =
  | "agent-conversation"
  | "completion-cancellation"
  | "capacity-queue"
  | "board-access"
  | "hold-archive";

export type CustomizedSetting = { group: StepSettingsGroupId; label: string };

type LabelCandidate = string | false | undefined;

function agentSettings(step: WorkflowStep, t: TFunction): LabelCandidate[] {
  const overrides = configureSessionAction(step)?.config?.rules?.length ?? 0;
  return [
    overrides > 0 && t("workflows:stepSummaryOverrides", { count: overrides }),
    hasOnEnterAction(step, "enable_plan_mode") && t("workflows:planMode"),
    hasOnEnterAction(step, "reset_agent_context") && t("workflows:resetAgentContext"),
  ];
}

function completionSettings(step: WorkflowStep, isFinal: boolean, t: TFunction): LabelCandidate[] {
  return [
    isFinal && step.complete_task_on_enter && t("workflows:stepSummaryCompletesTask"),
    hasCompletionMove(step) &&
      step.cancel_triggers_turn_complete &&
      t("workflows:stepSummaryContinuesAfterCancel"),
    hasOnEnterAction(step, "enable_plan_mode") &&
      hasOnExitAction(step, "disable_plan_mode") &&
      t("workflows:stepSummaryLeavesPlanMode"),
  ];
}

function capacitySettings(step: WorkflowStep, steps: WorkflowStep[], t: TFunction) {
  const feeder = steps.find((candidate) => candidate.id === step.pull_from_step_id);
  return [
    (step.wip_limit ?? 0) > 0 && t("workflows:stepWipLimitSummary", { limit: step.wip_limit }),
    feeder && t("workflows:stepSummaryPullsFrom", { step: feeder.name }),
  ];
}

function boardSettings(step: WorkflowStep, t: TFunction): LabelCandidate[] {
  return [
    step.is_start_step && t("workflows:startStep"),
    step.allow_manual_move === false && t("workflows:stepSummaryNoManualMoves"),
    step.show_in_command_panel === false && t("workflows:stepSummaryHiddenFromCommandPanel"),
  ];
}

function lifecycleSettings(step: WorkflowStep, t: TFunction): LabelCandidate[] {
  const hours = step.auto_archive_after_hours ?? 0;
  return [
    hours > 0 && t("workflows:stepArchiveSummary", { hours }),
    step.stage_type === "hold" && t("workflows:holdStep"),
  ];
}

/** Lists each visible setting that differs from a new step, under its group. */
export function customizedSettings(
  step: WorkflowStep,
  steps: WorkflowStep[],
  t: TFunction,
): CustomizedSetting[] {
  const isFinal = steps[steps.length - 1]?.id === step.id;
  const groups: [StepSettingsGroupId, LabelCandidate[]][] = [
    ["agent-conversation", agentSettings(step, t)],
    ["completion-cancellation", completionSettings(step, isFinal, t)],
    ["capacity-queue", capacitySettings(step, steps, t)],
    ["board-access", boardSettings(step, t)],
    ["hold-archive", lifecycleSettings(step, t)],
  ];
  return groups.flatMap(([group, labels]) =>
    labels.flatMap((label) => (label ? [{ group, label }] : [])),
  );
}

const CARRY_DESCRIPTION_KEYS = {
  keep: "workflows:sessionOverrideKeep",
  restore_original: "workflows:sessionOverrideRestoreOriginal",
  restore_user_settings: "workflows:sessionOverrideRestoreUser",
} as const;

function overrideDescription(
  rule: ConfigureSessionRule,
  agents: AvailableAgent[],
  t: TFunction,
): string {
  if (rule.operation !== "set") return t(CARRY_DESCRIPTION_KEYS[rule.operation]);
  const config = agents.find((agent) => agent.name === rule.agent_name)?.model_config;
  const model = config?.available_models?.find((item) => item.id === rule.model)?.name;
  const options = Object.entries(rule.config_options ?? {}).map(([id, value]) => {
    const option = config?.config_options?.find((item) => item.id === id);
    return option?.options?.find((item) => item.value === value)?.name ?? value;
  });
  return [model ?? rule.model, ...options].filter(Boolean).join(" / ");
}

/** Shows the step's conditional session options where the agent is chosen. */
export function SessionOverrideSummary({
  step,
  onOpen,
}: {
  step: WorkflowStep;
  onOpen: () => void;
}) {
  const { t } = useTranslation();
  const families = buildAgentChoices(useHealthyAgentProfiles());
  const agents = useAvailableAgents().items;
  const rules = configureSessionAction(step)?.config?.rules ?? [];
  if (rules.length === 0) return null;

  return (
    <button
      type="button"
      onClick={onOpen}
      data-testid="session-override-summary"
      className="flex w-full min-w-0 cursor-pointer items-start gap-3 rounded-md border border-border/70 bg-muted/20 px-3 py-2.5 text-left text-sm hover:border-primary/50"
    >
      <IconAdjustmentsHorizontal className="mt-0.5 size-4 shrink-0 text-primary" aria-hidden />
      <span className="min-w-0 flex-1 space-y-1.5">
        <span className="block font-medium">{t("workflows:sessionOverrideTitle")}</span>
        {rules.map((rule) => (
          <span
            key={rule.agent_name}
            className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-0.5 text-muted-foreground"
          >
            <span className="flex w-32 shrink-0 items-center gap-2">
              <AgentLogo agentName={rule.agent_name} size={14} className="shrink-0" />
              <span className="truncate">
                {families.find((family) => family.name === rule.agent_name)?.label ??
                  rule.agent_name}
              </span>
            </span>
            <IconArrowRight className="size-3.5 shrink-0 max-md:hidden" aria-hidden />
            <span className="min-w-0 break-words text-foreground max-md:w-full max-md:pl-[22px]">
              {overrideDescription(rule, agents, t)}
            </span>
          </span>
        ))}
      </span>
      <span className="flex shrink-0 items-center gap-0.5 text-xs leading-5 text-primary">
        {t("workflows:sessionOverrideEdit")}
        <IconChevronRight className="size-3.5" aria-hidden />
      </span>
    </button>
  );
}
