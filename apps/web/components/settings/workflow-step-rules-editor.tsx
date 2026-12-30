"use client";

import { useTranslation } from "react-i18next";
import type { ReactNode } from "react";
import { IconChevronDown, IconPlus, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type { WorkflowStep } from "@/lib/types/http";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { cn } from "@/lib/utils";
import {
  changeMoveEvent,
  completionPolicyConflict,
  setEventMove,
  type CompletionPolicyConflict,
  type MoveEventKey,
  type StepMove,
} from "./workflow-step-rules";
import {
  HelpTip,
  STEP_ICON_BUTTON_CLASS,
  STEP_TEXT_ACTION_CLASS,
  workflowPhraseControlClassName,
} from "./workflow-pipeline-editor-helpers";
import { CompletionConditionControl } from "./workflow-completion-condition-control";

type WorkflowStepRulesEditorProps = {
  step: WorkflowStep;
  steps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
  isFinalStep: boolean;
  agentSelector?: ReactNode;
  /** Rules and overrides that refine the agent choice. */
  agentConfiguration?: ReactNode;
  instructions?: ReactNode;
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
  canStay = false,
}: {
  move: StepMove | null;
  steps: WorkflowStep[];
  readOnly: boolean;
  label: string;
  isTouchPointer: boolean;
  onChange: (move: StepMove | null) => void;
  canStay?: boolean;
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
        className={workflowPhraseControlClassName(
          isTouchPointer,
          "min-w-0 justify-between gap-1.5 text-left md:w-full [&>svg]:hidden [&_[data-slot=select-value]]:line-clamp-none [&_[data-slot=select-value]]:whitespace-normal",
        )}
      >
        <SelectValue />
        <span className="flex shrink-0 items-center">
          <IconChevronDown className="size-3.5" aria-hidden="true" />
        </span>
      </SelectTrigger>
      <SelectContent align="start">
        {canStay && <SelectItem value="none">{t("workflows:stepRuleStay")}</SelectItem>}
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
              <span className={cn("size-2 shrink-0 rounded-full bg-slate-500", candidate.color)} />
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

function EventHelp({ event, stepId }: { event: MoveEventKey; stepId: string }) {
  const { t } = useTranslation();
  if (event === "on_turn_start")
    return <HelpTip text={t("workflows:onTurnStartHelp")} mobileTouchTarget />;
  const help = {
    on_children_completed: [
      "children-completed",
      "childrenCompletedHelp",
      "childrenCompletedHelpAria",
    ],
    on_pr_merged: ["pr-merged", "prMergedHelp", "prMergedHelpAria"],
    on_pr_closed: ["pr-closed", "prClosedHelp", "prClosedHelpAria"],
  } as const;
  if (event !== "on_children_completed" && event !== "on_pr_merged" && event !== "on_pr_closed")
    return null;
  const [id, text, label] = help[event];
  return (
    <HelpTip
      testId={`${stepId}-${id}-help`}
      text={t(`workflows:${text}`)}
      ariaLabel={t(`workflows:${label}`)}
      mobileTouchTarget
    />
  );
}

function EventSelect({
  event,
  events,
  label,
  readOnly,
  isTouchPointer,
  onChange,
}: {
  event: MoveEventKey;
  events: typeof RULE_EVENTS;
  label: string;
  readOnly: boolean;
  isTouchPointer: boolean;
  onChange: (event: MoveEventKey) => void;
}) {
  const { t } = useTranslation();
  return (
    <Select
      value={event}
      onValueChange={(next) => onChange(next as MoveEventKey)}
      disabled={readOnly}
    >
      <SelectTrigger
        aria-label={label}
        className={workflowPhraseControlClassName(
          isTouchPointer,
          "min-w-0 justify-between gap-1.5 text-left md:w-full [&>svg]:hidden",
        )}
      >
        <SelectValue />
        <IconChevronDown className="!block size-3.5 shrink-0" aria-hidden="true" />
      </SelectTrigger>
      <SelectContent align="start">
        {events.map((item) => (
          <SelectItem key={item.key} value={item.key}>
            {t(item.labelKey)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

/** One "When ... move to ..." sentence. Its parts share columns with the other moves. */
function MoveRow({
  trigger,
  destination,
  moves,
  actions,
  testId,
}: {
  trigger: ReactNode;
  destination: ReactNode;
  moves: boolean;
  actions?: ReactNode;
  testId?: string;
}) {
  const { t } = useTranslation();
  return (
    <div
      className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] items-center gap-2 md:contents"
      data-testid={testId}
    >
      <span className="flex min-w-0 items-center gap-2 md:contents">
        <span className="shrink-0">{t("workflows:stepRuleWhen")}</span>
        {trigger}
      </span>
      <span className="col-span-2 row-start-2 flex min-w-0 items-center gap-2 md:contents">
        <span className={cn("shrink-0", !moves && "max-md:hidden")}>
          {moves && t("workflows:stepRuleMoveTo")}
        </span>
        {destination}
      </span>
      <span className="flex items-center gap-1">{actions}</span>
    </div>
  );
}

type MovesSectionProps = Pick<
  WorkflowStepRulesEditorProps,
  "step" | "steps" | "readOnly" | "onUpdate" | "isFinalStep"
> & { isTouchPointer: boolean };

function PrimaryMoveRow({
  step,
  steps,
  readOnly,
  onUpdate,
  isFinalStep,
  isTouchPointer,
}: MovesSectionProps) {
  const { t } = useTranslation();
  const move = moveFor(step, "on_turn_complete");
  return (
    <MoveRow
      testId="workflow-step-primary-rule"
      moves={move !== null}
      trigger={
        <CompletionConditionControl
          steps={steps}
          step={step}
          isFinalStep={isFinalStep}
          onUpdate={onUpdate}
          readOnly={readOnly}
        />
      }
      destination={
        <RuleDestinationSelect
          move={move}
          steps={steps.filter((candidate) => candidate.id !== step.id)}
          readOnly={readOnly}
          label={t("workflows:stepRulePrimaryDestination")}
          isTouchPointer={isTouchPointer}
          onChange={(next) =>
            onUpdate({ events: setEventMove(step.events ?? {}, "on_turn_complete", next) })
          }
          canStay
        />
      }
    />
  );
}

function EventMoveRow({
  event,
  step,
  steps,
  readOnly,
  onUpdate,
  isTouchPointer,
}: Omit<MovesSectionProps, "isFinalStep"> & { event: (typeof RULE_EVENTS)[number] }) {
  const { t } = useTranslation();
  const events = step.events ?? {};
  const eventLabel = t(event.labelKey);
  return (
    <MoveRow
      moves
      trigger={
        <EventSelect
          event={event.key}
          events={RULE_EVENTS.filter((item) => item.key === event.key || !moveFor(step, item.key))}
          label={t("workflows:stepRuleTrigger", { rule: eventLabel })}
          readOnly={readOnly}
          isTouchPointer={isTouchPointer}
          onChange={(next) => onUpdate({ events: changeMoveEvent(events, event.key, next) })}
        />
      }
      destination={
        <RuleDestinationSelect
          move={moveFor(step, event.key)}
          steps={steps.filter((candidate) => candidate.id !== step.id)}
          readOnly={readOnly}
          isTouchPointer={isTouchPointer}
          label={t("workflows:stepRuleDestinationLabel", { rule: eventLabel })}
          onChange={(next) => onUpdate({ events: setEventMove(events, event.key, next) })}
        />
      }
      actions={
        <>
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className={STEP_ICON_BUTTON_CLASS}
            disabled={readOnly}
            aria-label={t("workflows:stepRuleRemove", { rule: eventLabel })}
            onClick={() => onUpdate({ events: setEventMove(events, event.key, null) })}
          >
            <IconX className="size-4" aria-hidden="true" />
          </Button>
          <EventHelp event={event.key} stepId={step.id} />
        </>
      }
    />
  );
}

function AddMove({ step, readOnly, onUpdate }: MovesSectionProps) {
  const { t } = useTranslation();
  const unused = RULE_EVENTS.filter((event) => !moveFor(step, event.key));
  if (unused.length === 0) return null;
  return (
    <Select
      value=""
      onValueChange={(event) =>
        onUpdate({
          events: setEventMove(step.events ?? {}, event as MoveEventKey, { type: "move_to_next" }),
        })
      }
      disabled={readOnly}
    >
      <SelectTrigger
        aria-label={t("workflows:stepRuleAdd")}
        className={cn(
          STEP_TEXT_ACTION_CLASS,
          "w-fit gap-1 rounded-md border-0 bg-transparent font-medium shadow-none hover:bg-muted hover:text-foreground dark:bg-transparent [&>svg]:hidden",
        )}
        data-testid="workflow-step-add-rule"
      >
        <span className="flex items-center gap-1">
          <IconPlus className="size-4" aria-hidden="true" />
          {t("workflows:stepRuleAdd")}
        </span>
      </SelectTrigger>
      <SelectContent position="popper" align="start">
        {unused.map((event) => (
          <SelectItem key={event.key} value={event.key}>
            {t(event.labelKey)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function MovesSection(props: MovesSectionProps) {
  const { t } = useTranslation();
  const { step, isFinalStep } = props;
  const conflict = completionPolicyConflict(step, isFinalStep);
  return (
    <section
      className="space-y-2 text-sm"
      aria-label={t("workflows:stepMovesTitle")}
      data-testid="workflow-step-event-rules"
    >
      <h4 className="text-[13px] font-medium text-muted-foreground">
        {t("workflows:stepMovesTitle")}
      </h4>
      <div className="grid min-w-0 gap-y-4 md:grid-cols-[max-content_minmax(0,max-content)_max-content_minmax(0,max-content)_max-content] md:items-center md:gap-x-2.5 md:gap-y-2">
        <PrimaryMoveRow {...props} />
        {RULE_EVENTS.filter((event) => moveFor(step, event.key)).map((event) => (
          <EventMoveRow key={event.key} {...props} event={event} />
        ))}
      </div>
      <AddMove {...props} />
      {conflict && (
        <div
          className="flex flex-wrap items-start justify-between gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-[13px] text-amber-900 dark:text-amber-100"
          role="alert"
          data-testid="workflow-step-rule-conflict"
        >
          <span className="min-w-0 flex-1">{eventConflictMessage(conflict, t)}</span>
          <span className="shrink-0 text-xs font-medium text-amber-700 dark:text-amber-200">
            {t("workflows:stepRuleUnsaved")}
          </span>
        </div>
      )}
    </section>
  );
}

function StepStartSentence({
  startAutomatically,
  readOnly,
  isTouchPointer,
  onStartModeChange,
  agentSelector,
}: {
  startAutomatically: boolean;
  readOnly: boolean;
  isTouchPointer: boolean;
  onStartModeChange: (enabled: boolean) => void;
  agentSelector?: ReactNode;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-2 text-sm">
      <span className="inline-flex min-w-0 max-w-full items-center gap-2">
        <span className="shrink-0">{t("workflows:stepRuleStart")}</span>
        <Select
          value={startAutomatically ? "automatic" : "manual"}
          onValueChange={(value) => onStartModeChange(value === "automatic")}
          disabled={readOnly}
        >
          <SelectTrigger
            aria-label={t("workflows:stepRuleStartMode")}
            className={workflowPhraseControlClassName(
              isTouchPointer,
              "w-fit justify-between gap-1.5 [&>svg]:hidden",
            )}
          >
            <SelectValue />
            <span className="flex shrink-0 items-center">
              <IconChevronDown className="size-3.5" aria-hidden="true" />
            </span>
          </SelectTrigger>
          <SelectContent align="start">
            <SelectItem value="automatic">{t("workflows:stepRuleAutomatic")}</SelectItem>
            <SelectItem value="manual">{t("workflows:stepRuleManual")}</SelectItem>
          </SelectContent>
        </Select>
      </span>
      {agentSelector && (
        <span className="inline-flex min-w-0 max-w-full items-center gap-2">
          <span className="shrink-0">{t("workflows:stepRuleWith")}</span>
          {agentSelector}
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
  agentConfiguration,
  instructions,
}: WorkflowStepRulesEditorProps) {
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
  return (
    <div className="space-y-4 sm:space-y-[18px]" data-testid="workflow-step-rules-editor">
      <StepStartSentence
        startAutomatically={startAutomatically}
        readOnly={readOnly}
        isTouchPointer={isTouchPointer}
        onStartModeChange={updateStartMode}
        agentSelector={agentSelector}
      />
      {agentConfiguration}
      {instructions}
      <MovesSection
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
