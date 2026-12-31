import type { WorkflowStep } from "@/lib/types/http";
import type { OnEnterAction, OnExitAction } from "@/lib/types/workflow-actions";
import {
  hasOnEnterAction,
  hasOnExitAction,
  stageTypeOnHoldToggle,
} from "./workflow-pipeline-editor-helpers";
import { agentRules } from "./workflow-step-agent-rules-shared";
import { configureSessionAction } from "./workflow-session-config-shared";
import { hasCompletionMove } from "./workflow-step-rules";

export type StepOptionId =
  | "plan-mode"
  | "clean-context"
  | "continue-after-early-stop"
  | "continue-after-cancel"
  | "block-manual-moves"
  | "complete-task"
  | "task-limit"
  | "pull-from"
  | "hide-command-panel"
  | "auto-archive"
  | "hold";

export type StepOptionGroup = "agent" | "moving" | "capacity" | "visibility";

export type StepOptionContext = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  steps: WorkflowStep[];
};

export type StepOption = {
  id: StepOptionId;
  group: StepOptionGroup;
  titleKey: string;
  descriptionKey: string;
  /** The stored value, used to mark unsaved changes. */
  value: (step: WorkflowStep) => unknown;
  isSet: (context: StepOptionContext) => boolean;
  /** Defaults to available. */
  isAvailable?: (context: StepOptionContext) => boolean;
  add: (context: StepOptionContext) => Partial<WorkflowStep>;
  remove: (context: StepOptionContext) => Partial<WorkflowStep>;
};

export const STEP_OPTION_GROUPS: { id: StepOptionGroup; labelKey: string }[] = [
  { id: "agent", labelKey: "workflows:stepOptionGroupAgent" },
  { id: "moving", labelKey: "workflows:stepOptionGroupMoving" },
  { id: "capacity", labelKey: "workflows:stepOptionGroupCapacity" },
  { id: "visibility", labelKey: "workflows:stepOptionGroupVisibility" },
];

const DEFAULT_ARCHIVE_HOURS = 24;

export function isFinalStep(step: WorkflowStep, steps: WorkflowStep[]): boolean {
  return steps[steps.length - 1]?.id === step.id;
}

function withEnterAction(
  step: WorkflowStep,
  type: "enable_plan_mode" | "reset_agent_context",
  enabled: boolean,
): Partial<WorkflowStep> {
  const others = (step.events?.on_enter ?? []).filter((action) => action.type !== type);
  const on_enter: OnEnterAction[] = enabled ? [...others, { type }] : others;
  return { events: { ...step.events, on_enter } };
}

export function withPlanModeExit(step: WorkflowStep, enabled: boolean): Partial<WorkflowStep> {
  const type = "disable_plan_mode" as const;
  const others = (step.events?.on_exit ?? []).filter((action) => action.type !== type);
  const on_exit: OnExitAction[] = enabled ? [...others, { type }] : others;
  return { events: { ...step.events, on_exit } };
}

function withPlanMode(step: WorkflowStep, enabled: boolean): Partial<WorkflowStep> {
  return {
    events: {
      ...withEnterAction(step, "enable_plan_mode", enabled).events,
      on_exit: withPlanModeExit(step, enabled).events?.on_exit,
    },
  };
}

function defaultFeeder({ step, steps }: StepOptionContext): string {
  const index = steps.findIndex((candidate) => candidate.id === step.id);
  return (steps[index - 1] ?? steps.find((candidate) => candidate.id !== step.id))?.id ?? "";
}

const AGENT_OPTIONS: StepOption[] = [
  {
    id: "plan-mode",
    group: "agent",
    titleKey: "workflows:planMode",
    descriptionKey: "workflows:stepOptionPlanModeDescription",
    value: (step) => [
      hasOnEnterAction(step, "enable_plan_mode"),
      hasOnExitAction(step, "disable_plan_mode"),
    ],
    isSet: ({ step }) => hasOnEnterAction(step, "enable_plan_mode"),
    add: ({ step }) => withPlanMode(step, true),
    remove: ({ step }) => withPlanMode(step, false),
  },
  {
    id: "clean-context",
    group: "agent",
    titleKey: "workflows:stepOptionCleanContext",
    descriptionKey: "workflows:stepOptionCleanContextDescription",
    value: (step) => hasOnEnterAction(step, "reset_agent_context"),
    isSet: ({ step }) => hasOnEnterAction(step, "reset_agent_context"),
    isAvailable: ({ step }) => !step.agent_profile_id,
    add: ({ step }) => withEnterAction(step, "reset_agent_context", true),
    remove: ({ step }) => withEnterAction(step, "reset_agent_context", false),
  },
  {
    id: "continue-after-early-stop",
    group: "agent",
    titleKey: "workflows:stepOptionContinueAfterEarlyStop",
    descriptionKey: "workflows:stepOptionContinueAfterEarlyStopDescription",
    value: (step) => step.early_stop ?? null,
    isSet: ({ step }) => step.early_stop != null,
    isAvailable: ({ step }) =>
      step.auto_advance_requires_signal === true && hasCompletionMove(step),
    add: () => ({ early_stop: { max_continues: 5, then: "user" } }),
    remove: () => ({ early_stop: null }),
  },
];

const MOVING_OPTIONS: StepOption[] = [
  {
    id: "continue-after-cancel",
    group: "moving",
    titleKey: "workflows:stepOptionContinueAfterCancel",
    descriptionKey: "workflows:stepOptionContinueAfterCancelDescription",
    value: (step) => step.cancel_triggers_turn_complete ?? false,
    isSet: ({ step }) => hasCompletionMove(step) && step.cancel_triggers_turn_complete === true,
    isAvailable: ({ step }) => hasCompletionMove(step),
    add: () => ({ cancel_triggers_turn_complete: true }),
    remove: () => ({ cancel_triggers_turn_complete: false }),
  },
  {
    id: "block-manual-moves",
    group: "moving",
    titleKey: "workflows:stepOptionBlockManualMoves",
    descriptionKey: "workflows:stepOptionBlockManualMovesDescription",
    value: (step) => step.allow_manual_move ?? true,
    isSet: ({ step }) => step.allow_manual_move === false,
    add: () => ({ allow_manual_move: false }),
    remove: () => ({ allow_manual_move: true }),
  },
  {
    id: "complete-task",
    group: "moving",
    titleKey: "workflows:stepOptionCompleteTask",
    descriptionKey: "workflows:stepOptionCompleteTaskDescription",
    value: (step) => step.complete_task_on_enter ?? false,
    isSet: ({ step, steps }) => isFinalStep(step, steps) && step.complete_task_on_enter === true,
    isAvailable: ({ step, steps }) => isFinalStep(step, steps),
    add: () => ({ complete_task_on_enter: true }),
    remove: () => ({ complete_task_on_enter: false }),
  },
];

const CAPACITY_OPTIONS: StepOption[] = [
  {
    id: "task-limit",
    group: "capacity",
    titleKey: "workflows:stepOptionTaskLimit",
    descriptionKey: "workflows:stepOptionTaskLimitDescription",
    value: (step) => step.wip_limit ?? 0,
    isSet: ({ step }) => (step.wip_limit ?? 0) > 0,
    add: () => ({ wip_limit: 1 }),
    remove: () => ({ wip_limit: 0 }),
  },
  {
    id: "pull-from",
    group: "capacity",
    titleKey: "workflows:stepOptionPullFrom",
    descriptionKey: "workflows:stepOptionPullFromDescription",
    value: (step) => step.pull_from_step_id ?? "",
    isSet: ({ step }) => !!step.pull_from_step_id,
    isAvailable: ({ steps }) => steps.length > 1,
    add: (context) => ({ pull_from_step_id: defaultFeeder(context) }),
    remove: () => ({ pull_from_step_id: "" }),
  },
];

const VISIBILITY_OPTIONS: StepOption[] = [
  {
    id: "hide-command-panel",
    group: "visibility",
    titleKey: "workflows:stepOptionHideCommandPanel",
    descriptionKey: "workflows:stepOptionHideCommandPanelDescription",
    value: (step) => step.show_in_command_panel ?? true,
    isSet: ({ step }) => step.show_in_command_panel === false,
    add: () => ({ show_in_command_panel: false }),
    remove: () => ({ show_in_command_panel: true }),
  },
  {
    id: "auto-archive",
    group: "visibility",
    titleKey: "workflows:stepOptionAutoArchive",
    descriptionKey: "workflows:stepOptionAutoArchiveDescription",
    value: (step) => step.auto_archive_after_hours ?? 0,
    isSet: ({ step }) => (step.auto_archive_after_hours ?? 0) > 0,
    add: () => ({ auto_archive_after_hours: DEFAULT_ARCHIVE_HOURS }),
    remove: () => ({ auto_archive_after_hours: 0 }),
  },
  {
    id: "hold",
    group: "visibility",
    titleKey: "workflows:holdStep",
    descriptionKey: "workflows:stepOptionHoldDescription",
    value: (step) => step.stage_type ?? "custom",
    isSet: ({ step }) => step.stage_type === "hold",
    add: ({ savedStep }) => ({ stage_type: stageTypeOnHoldToggle(true, savedStep?.stage_type) }),
    remove: ({ savedStep }) => ({
      stage_type: stageTypeOnHoldToggle(false, savedStep?.stage_type),
    }),
  },
];

/** The options that the settings list shows and edits. */
export const STEP_OPTIONS: StepOption[] = [
  ...AGENT_OPTIONS,
  ...MOVING_OPTIONS,
  ...CAPACITY_OPTIONS,
  ...VISIBILITY_OPTIONS,
];

/** Overrides need the default agent: every other choice already decides the settings. */
export function canAddAgentOverrides(step: WorkflowStep): boolean {
  return (
    !configureSessionAction(step) &&
    !step.agent_profile_id &&
    !step.session_target &&
    agentRules(step).length === 0
  );
}
