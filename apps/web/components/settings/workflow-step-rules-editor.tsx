"use client";

import { useTranslation } from "react-i18next";
import type { ReactNode } from "react";
import { IconPlus, IconTrash } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type { WorkflowStep } from "@/lib/types/http";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { cn } from "@/lib/utils";
import {
  completionPolicyConflict,
  setEventMove,
  type CompletionPolicyConflict,
  type MoveEventKey,
  type StepMove,
} from "./workflow-step-rules";
import { CompletionConditionControl } from "./workflow-completion-condition-control";

type WorkflowStepRulesEditorProps = {
  step: WorkflowStep;
  steps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
  isFinalStep: boolean;
  agentSelector?: ReactNode;
};

const MOVE_TYPE_OPTIONS = ["move_to_next", "move_to_previous"] as const;
// i18n-exempt: this prefix encodes an internal workflow destination value.
const STEP_DESTINATION_PREFIX = "step:";
const RULE_EVENTS: Array<{ key: MoveEventKey; labelKey: string }> = [
  { key: "on_turn_start", labelKey: "workflows:stepRuleTurnStarts" },
  { key: "on_children_completed", labelKey: "workflows:stepRuleChildrenFinish" },
  { key: "on_pr_merged", labelKey: "workflows:stepRulePRMerged" },
  { key: "on_pr_closed", labelKey: "workflows:stepRulePRClosed" },
];

function moveFor(step: WorkflowStep, eventKey: MoveEventKey): StepMove | null {
  const action = (step.events?.[eventKey] ?? []).find(
    (item) =>
      MOVE_TYPE_OPTIONS.includes(item.type as (typeof MOVE_TYPE_OPTIONS)[number]) ||
      item.type === "move_to_step",
  );
  if (!action || action.type === "disable_plan_mode") return null;
  return {
    type: action.type as StepMove["type"],
    ...(action.type === "move_to_step" ? { step_id: action.config.step_id } : {}),
  };
}

function moveSelectValue(move: StepMove | null): string {
  if (!move) return "none";
  return move.type === "move_to_step"
    ? `${STEP_DESTINATION_PREFIX}${move.step_id ?? ""}`
    : move.type;
}

function RuleDestinationSelect({
  move,
  steps,
  readOnly,
  label,
  isTouchPointer,
  onChange,
}: {
  move: StepMove | null;
  steps: WorkflowStep[];
  readOnly: boolean;
  label: string;
  isTouchPointer: boolean;
  onChange: (move: StepMove | null) => void;
}) {
  const { t } = useTranslation();
  const value = moveSelectValue(move);
  return (
    <Select
      value={value}
      onValueChange={(next) => {
        if (next === "none") onChange(null);
        else if (MOVE_TYPE_OPTIONS.includes(next as (typeof MOVE_TYPE_OPTIONS)[number]))
          onChange({ type: next as StepMove["type"] });
        else if (next.startsWith(STEP_DESTINATION_PREFIX))
          onChange({ type: "move_to_step", step_id: next.slice(STEP_DESTINATION_PREFIX.length) });
      }}
      disabled={readOnly}
    >
      <SelectTrigger
        aria-label={label}
        className={cn("min-w-32 max-w-full", isTouchPointer ? "h-11" : "h-10")}
      >
        <SelectValue placeholder={t("workflows:doNothingWaitForUser")} />
      </SelectTrigger>
      <SelectContent align="start">
        <SelectItem value="none">{t("workflows:doNothingWaitForUser")}</SelectItem>
        <SelectItem value="move_to_next">{t("workflows:stepRuleNextStep")}</SelectItem>
        <SelectItem value="move_to_previous">{t("workflows:stepRulePreviousStep")}</SelectItem>
        {move?.type === "move_to_step" &&
          !steps.some((candidate) => candidate.id === move.step_id) && (
            <SelectItem value={`${STEP_DESTINATION_PREFIX}${move.step_id ?? ""}`}>
              {t("workflows:stepRuleMissingDestination")}
            </SelectItem>
          )}
        {steps.map((candidate) => (
          <SelectItem key={candidate.id} value={`${STEP_DESTINATION_PREFIX}${candidate.id}`}>
            <span className="flex items-center gap-2">
              <span className={cn("size-2 shrink-0 rounded-full", candidate.color)} />
              {candidate.name}
            </span>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function eventConflictMessage(
  conflict: CompletionPolicyConflict,
  t: (key: string, options?: Record<string, unknown>) => string,
): string {
  if (conflict === "pr_closed_move" || conflict === "pr_merged_move") {
    return t("workflows:stepRuleConflictPRMove");
  }
  if (conflict === "terminal_step") return t("workflows:stepRuleConflictTerminal");
  if (conflict === "complete_on_entry") return t("workflows:stepRuleConflictCompleteOnEntry");
  if (conflict === "missing_turn_complete_move") return t("workflows:stepRuleConflictMissingMove");
  const triggerLabel: Partial<Record<CompletionPolicyConflict, string>> = {
    turn_start_move: "workflows:stepRuleTurnStarts",
    children_completed_move: "workflows:stepRuleChildrenFinish",
    approval_resolved_move: "workflows:stepRuleApprovalResolved",
    comment_move: "workflows:stepRuleCommentAdded",
    blocker_resolved_move: "workflows:stepRuleBlockerResolved",
    heartbeat_move: "workflows:stepRuleHeartbeat",
    budget_alert_move: "workflows:stepRuleBudgetAlert",
    agent_error_move: "workflows:stepRuleAgentError",
  };
  const triggerKey = triggerLabel[conflict];
  return triggerKey
    ? t("workflows:stepRuleConflictTriggerNamed", { trigger: t(triggerKey) })
    : t("workflows:stepRuleConflictTrigger");
}

function EventMoveRules({
  step,
  steps,
  readOnly,
  onUpdate,
  isFinalStep,
  isTouchPointer,
}: Pick<
  WorkflowStepRulesEditorProps,
  "step" | "steps" | "readOnly" | "onUpdate" | "isFinalStep"
> & {
  isTouchPointer: boolean;
}) {
  const { t } = useTranslation();
  const configured = RULE_EVENTS.filter((event) => moveFor(step, event.key));
  const unconfigured = RULE_EVENTS.filter((event) => !moveFor(step, event.key));
  const conflict = completionPolicyConflict(step, isFinalStep);
  const updateMove = (eventKey: MoveEventKey, move: StepMove | null) => {
    if (readOnly) return;
    onUpdate({ events: setEventMove(step.events ?? {}, eventKey, move) });
  };

  return (
    <div className="space-y-2" data-testid="workflow-step-event-rules">
      {configured.map((event) => {
        const move = moveFor(step, event.key);
        if (!move) return null;
        const eventLabel = t(event.labelKey);
        return (
          <div key={event.key} className="flex min-w-0 flex-wrap items-center gap-2">
            <span className="text-sm">{t("workflows:stepRuleWhen")}</span>
            <span className="min-w-0 text-sm font-medium">{eventLabel}</span>
            <span className="text-sm">{t("workflows:stepRuleMoveTo")}</span>
            <RuleDestinationSelect
              move={move}
              steps={steps.filter((candidate) => candidate.id !== step.id)}
              readOnly={readOnly}
              isTouchPointer={isTouchPointer}
              label={t("workflows:stepRuleDestinationLabel", { rule: eventLabel })}
              onChange={(next) => updateMove(event.key, next)}
            />
            <Button
              type="button"
              variant="ghost"
              size="icon"
              className={cn(
                "shrink-0 text-muted-foreground",
                isTouchPointer ? "size-11" : "size-10",
              )}
              disabled={readOnly}
              aria-label={t("workflows:stepRuleRemove", { rule: eventLabel })}
              onClick={() => updateMove(event.key, null)}
            >
              <IconTrash className="size-4" aria-hidden="true" />
            </Button>
          </div>
        );
      })}
      {unconfigured.length > 0 && (
        <Select
          value=""
          onValueChange={(eventKey: MoveEventKey) => updateMove(eventKey, { type: "move_to_next" })}
          disabled={readOnly}
        >
          <SelectTrigger
            aria-label={t("workflows:stepRuleAdd")}
            className={cn(
              "w-fit min-w-28 border-0 bg-transparent px-1 text-primary shadow-none",
              isTouchPointer ? "h-11" : "h-10",
            )}
            data-testid="workflow-step-add-rule"
          >
            <IconPlus className="size-4" aria-hidden="true" />
            <SelectValue placeholder={t("workflows:stepRuleAdd")} />
          </SelectTrigger>
          <SelectContent align="start">
            {unconfigured.map((event) => (
              <SelectItem key={event.key} value={event.key}>
                {t(event.labelKey)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
      {conflict && (
        <div
          className="rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-900 dark:text-amber-100"
          role="alert"
          data-testid="workflow-step-rule-conflict"
        >
          {eventConflictMessage(conflict, t)}
        </div>
      )}
      {conflict && (
        <span className="text-xs font-medium text-amber-700 dark:text-amber-200">
          {t("workflows:stepRuleUnsaved")}
        </span>
      )}
    </div>
  );
}

export function WorkflowStepRulesEditor({
  step,
  steps,
  onUpdate,
  readOnly,
  isFinalStep,
  agentSelector,
}: WorkflowStepRulesEditorProps) {
  const { t } = useTranslation();
  const { isMobile, isTablet } = useResponsiveBreakpoint();
  const isTouchPointer = isMobile || isTablet;
  const startAutomatically = (step.events?.on_enter ?? []).some(
    (action) => action.type === "auto_start_agent",
  );
  const updateStartMode = (enabled: boolean) => {
    if (readOnly) return;
    const events = step.events ?? {};
    const onEnter = events.on_enter ?? [];
    const hasAction = onEnter.some((action) => action.type === "auto_start_agent");
    if (enabled === hasAction) return;
    onUpdate({
      events: {
        ...events,
        on_enter: enabled
          ? [...onEnter, { type: "auto_start_agent" }]
          : onEnter.filter((action) => action.type !== "auto_start_agent"),
      },
    });
  };
  const primaryMove = moveFor(step, "on_turn_complete");
  const updatePrimaryMove = (move: StepMove | null) => {
    if (readOnly) return;
    onUpdate({ events: setEventMove(step.events ?? {}, "on_turn_complete", move) });
  };

  return (
    <div className="space-y-3" data-testid="workflow-step-rules-editor">
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <span>{t("workflows:stepRuleStart")}</span>
        <Select
          value={startAutomatically ? "automatic" : "manual"}
          onValueChange={(value) => updateStartMode(value === "automatic")}
          disabled={readOnly}
        >
          <SelectTrigger
            aria-label={t("workflows:stepRuleStartMode")}
            className={cn("w-fit min-w-32", isTouchPointer ? "h-11" : "h-10")}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent align="start">
            <SelectItem value="automatic">{t("workflows:stepRuleAutomatic")}</SelectItem>
            <SelectItem value="manual">{t("workflows:stepRuleManual")}</SelectItem>
          </SelectContent>
        </Select>
        {agentSelector && (
          <>
            <span>{t("workflows:stepRuleWith")}</span>
            {agentSelector}
          </>
        )}
      </div>
      <div
        className="flex min-w-0 flex-wrap items-center gap-2"
        data-testid="workflow-step-primary-rule"
      >
        <span className="text-sm">{t("workflows:stepRuleWhen")}</span>
        <CompletionConditionControl
          step={step}
          isFinalStep={isFinalStep}
          onUpdate={onUpdate}
          readOnly={readOnly}
        />
        <span className="text-sm">{t("workflows:stepRuleMoveTo")}</span>
        <RuleDestinationSelect
          move={primaryMove}
          steps={steps.filter((candidate) => candidate.id !== step.id)}
          readOnly={readOnly}
          label={t("workflows:stepRulePrimaryDestination")}
          isTouchPointer={isTouchPointer}
          onChange={updatePrimaryMove}
        />
      </div>
      <EventMoveRules
        step={step}
        steps={steps}
        onUpdate={onUpdate}
        readOnly={readOnly}
        isFinalStep={isFinalStep}
        isTouchPointer={isTouchPointer}
      />
    </div>
  );
}
