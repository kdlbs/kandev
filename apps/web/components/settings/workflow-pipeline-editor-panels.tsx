"use client";

import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { Label } from "@kandev/ui/label";
import type { WorkflowStep } from "@/lib/types/http";
import { useDebouncedCallback } from "@/hooks/use-debounce";
import { cn } from "@/lib/utils";
import {
  HelpTip,
  hasOnEnterAction,
  hasOnExitAction,
  type TransitionEventKey,
} from "./workflow-pipeline-editor-helpers";
import {
  useStepActions,
  TurnStartSelect,
  EventTransitionSelect,
  ExplicitCompletionToggle,
  CancelCompletionToggle,
} from "./workflow-pipeline-editor-step-actions";
import { SessionConfigEditor, SessionConfigToggle } from "./workflow-session-config-editor";
import { StepPromptSection } from "./workflow-step-prompt-section";
import { isWorkflowStepDirty, isWorkflowStepValueDirty } from "./workflow-dirty-state";
import { WorkflowStepAgentProfileSelector } from "./workflow-step-agent-profile-selector";
import { WorkflowStepRulesEditor } from "./workflow-step-rules-editor";
import { StepBehaviorSection } from "./workflow-step-settings-sections";
import { StepConfigHeader } from "./workflow-step-panel-header";

// --- EventTransitionSelects ---

type EventTransitionSelectsProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  otherSteps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  setEventTransition: (eventKey: TransitionEventKey, type: string, targetStepId?: string) => void;
  readOnly: boolean;
};

/** Transition selectors for events raised outside agent turns. */
function EventTransitionSelects(props: EventTransitionSelectsProps) {
  const { t } = useTranslation();
  return (
    <>
      <EventTransitionSelect
        {...props}
        eventKey="on_children_completed"
        testIdSegment="children-completed"
        label={t("workflows:whenChildTasksComplete")}
        help={t("workflows:childrenCompletedHelp")}
        helpAria={t("workflows:childrenCompletedHelpAria")}
      />
      <EventTransitionSelect
        {...props}
        eventKey="on_pr_merged"
        testIdSegment="pr-merged"
        label={t("workflows:whenPRMerged")}
        help={t("workflows:prMergedHelp")}
        helpAria={t("workflows:prMergedHelpAria")}
      />
      <EventTransitionSelect
        {...props}
        eventKey="on_pr_closed"
        testIdSegment="pr-closed"
        label={t("workflows:whenPRClosed")}
        help={t("workflows:prClosedHelp")}
        helpAria={t("workflows:prClosedHelpAria")}
      />
    </>
  );
}

// --- StepTransitionsSection ---

type StepTransitionsSectionProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  steps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  setOnTurnStartTransition: (type: string) => void;
  setEventTransition: (eventKey: TransitionEventKey, type: string, targetStepId?: string) => void;
  toggleOnExitAction: (type: string) => void;
  readOnly: boolean;
};

function StepTransitionsSection({
  step,
  savedStep,
  steps,
  onUpdate,
  setOnTurnStartTransition,
  setEventTransition,
  toggleOnExitAction,
  readOnly,
}: StepTransitionsSectionProps) {
  const { t } = useTranslation();
  const otherSteps = steps.filter((s) => s.id !== step.id);
  const planModeEnabled = hasOnEnterAction(step, "enable_plan_mode");

  return (
    <div className="space-y-3">
      <div className="flex items-center gap-1.5">
        <Label className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
          {t("workflows:transitions")}
        </Label>
      </div>
      <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
        <TurnStartSelect
          step={step}
          savedStep={savedStep}
          otherSteps={otherSteps}
          onUpdate={onUpdate}
          setOnTurnStartTransition={setOnTurnStartTransition}
          readOnly={readOnly}
        />
        <EventTransitionSelects
          step={step}
          savedStep={savedStep}
          otherSteps={otherSteps}
          onUpdate={onUpdate}
          setEventTransition={setEventTransition}
          readOnly={readOnly}
        />
      </div>
      {step.events?.on_turn_complete?.some((action) =>
        ["move_to_next", "move_to_previous", "move_to_step"].includes(action.type),
      ) && (
        <div className="space-y-2">
          <ExplicitCompletionToggle
            step={step}
            savedStep={savedStep}
            onUpdate={onUpdate}
            readOnly={readOnly}
          />
          <CancelCompletionToggle
            step={step}
            savedStep={savedStep}
            onUpdate={onUpdate}
            readOnly={readOnly}
          />
        </div>
      )}
      {planModeEnabled && (
        <div className="space-y-2">
          <div className="flex items-center gap-1.5">
            <Label className="text-xs font-medium">{t("workflows:onExit")}</Label>
            <HelpTip text={t("workflows:onExitHelp")} />
          </div>
          <div className="flex items-center gap-2">
            <Checkbox
              id={`${step.id}-exit-disable-plan`}
              checked={hasOnExitAction(step, "disable_plan_mode")}
              onCheckedChange={() => {
                if (readOnly) return;
                toggleOnExitAction("disable_plan_mode");
              }}
              disabled={readOnly}
              data-settings-dirty={isWorkflowStepValueDirty(step, savedStep, (item) =>
                hasOnExitAction(item, "disable_plan_mode"),
              )}
            />
            <Label htmlFor={`${step.id}-exit-disable-plan`} className="text-sm">
              {t("workflows:disablePlanMode")}
            </Label>
            <HelpTip text={t("workflows:disablePlanModeOnExitHelp")} />
          </div>
        </div>
      )}
    </div>
  );
}

type StepSettingsItem = {
  id: string;
  title: string;
  summary?: string;
  content: ReactNode;
};

function StepSettingsAccordion({ items, summary }: { items: StepSettingsItem[]; summary: string }) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const [openGroup, setOpenGroup] = useState<string | null>(null);

  return (
    <section className="border-t border-border" data-testid="workflow-step-settings">
      <button
        type="button"
        className="flex min-h-12 w-full items-center gap-2 px-3.5 text-left text-[13px] font-medium sm:px-5"
        aria-expanded={expanded}
        aria-controls="workflow-step-settings-content"
        onClick={() => setExpanded((current) => !current)}
      >
        <span aria-hidden="true" className={cn("transition-transform", expanded && "rotate-90")}>
          ›
        </span>
        <span className="flex-1">{t("workflows:stepSettings")}</span>
        {summary && (
          <span className="pr-10 text-right text-[13px] font-normal text-muted-foreground sm:pr-0">
            {summary}
          </span>
        )}
      </button>
      <div
        id="workflow-step-settings-content"
        className="border-t border-border px-3.5 sm:px-5"
        hidden={!expanded}
      >
        {items.map((item) => {
          const isOpen = openGroup === item.id;
          const contentId = `workflow-step-settings-${item.id}`;
          return (
            <section key={item.id} className="border-b border-border/70 last:border-b-0">
              <button
                type="button"
                className="flex min-h-12 w-full items-center gap-2 text-left text-sm font-medium"
                aria-expanded={isOpen}
                aria-controls={contentId}
                onClick={() => setOpenGroup(isOpen ? null : item.id)}
              >
                <span
                  aria-hidden="true"
                  className={cn("transition-transform", isOpen && "rotate-90")}
                >
                  ›
                </span>
                <span className="flex-1">{item.title}</span>
                {item.summary && (
                  <span className="text-xs font-normal text-muted-foreground">{item.summary}</span>
                )}
              </button>
              <div id={contentId} className="pb-3" hidden={!isOpen}>
                {item.content}
              </div>
            </section>
          );
        })}
      </div>
    </section>
  );
}

type StepSettingsGroupsProps = Omit<StepConfigPanelProps, "onRemove" | "onRestoreSourceStep">;

function StepSettingsGroups({
  step,
  savedStep,
  steps,
  onUpdate,
  readOnly = false,
  onSessionConfigResolutionPendingChange,
}: StepSettingsGroupsProps) {
  const { t } = useTranslation();
  const actions = useStepActions({ step, onUpdate });
  const behaviorProps = {
    step,
    savedStep,
    steps,
    onUpdate,
    toggleOnEnterAction: actions.toggleOnEnterAction,
    isFinalStep: steps[steps.length - 1]?.id === step.id,
    readOnly,
  };
  const holdArchiveSummary =
    ((step.auto_archive_after_hours ?? 0) > 0 &&
      t("workflows:stepArchiveSummary", { hours: step.auto_archive_after_hours })) ||
    ((step.stage_type ?? "custom") === "hold" && t("workflows:holdStep")) ||
    "";
  const items: StepSettingsItem[] = [
    {
      id: "agent-conversation",
      title: t("workflows:stepSettingsAgentConversation"),
      content: (
        <div className="space-y-4">
          <StepBehaviorSection {...behaviorProps} group="agent" />
          <SessionConfigToggle
            step={step}
            savedStep={savedStep}
            onUpdate={onUpdate}
            readOnly={readOnly}
          />
          <SessionConfigEditor
            {...{ step, savedStep, steps, onUpdate, readOnly }}
            onResolutionPendingChange={onSessionConfigResolutionPendingChange}
          />
        </div>
      ),
    },
    {
      id: "completion-cancellation",
      title: t("workflows:stepSettingsCompletionCancellation"),
      summary: step.auto_advance_requires_signal ? t("workflows:waitForAgentCompletionSignal") : "",
      content: (
        <div className="space-y-4">
          <StepBehaviorSection {...behaviorProps} group="completion" />
          <StepTransitionsSection
            step={step}
            savedStep={savedStep}
            steps={steps}
            onUpdate={onUpdate}
            setOnTurnStartTransition={actions.setOnTurnStartTransition}
            setEventTransition={actions.setEventTransition}
            toggleOnExitAction={actions.toggleOnExitAction}
            readOnly={readOnly}
          />
        </div>
      ),
    },
    {
      id: "capacity-queue",
      title: t("workflows:stepSettingsCapacityQueue"),
      summary:
        (step.wip_limit ?? 0) > 0
          ? t("workflows:stepWipLimitSummary", { limit: step.wip_limit })
          : "",
      content: <StepBehaviorSection {...behaviorProps} group="capacity" />,
    },
    {
      id: "board-access",
      title: t("workflows:stepSettingsBoardAccess"),
      summary: step.is_start_step ? t("workflows:startStep") : "",
      content: <StepBehaviorSection {...behaviorProps} group="board" />,
    },
    {
      id: "hold-archive",
      title: t("workflows:stepSettingsHoldArchive"),
      summary: holdArchiveSummary,
      content: <StepBehaviorSection {...behaviorProps} group="lifecycle" />,
    },
  ];
  return (
    <StepSettingsAccordion
      items={items}
      summary={items.find((item) => item.summary)?.summary ?? ""}
    />
  );
}

type StepConfigPanelProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  steps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  onRemove: () => void;
  onRestoreSourceStep?: (sourceStepId: string) => void;
  readOnly?: boolean;
  onSessionConfigResolutionPendingChange?: (pending: boolean) => void;
};

export function StepConfigPanel({
  step,
  savedStep,
  steps,
  onUpdate,
  onRemove,
  onRestoreSourceStep,
  readOnly = false,
  onSessionConfigResolutionPendingChange,
}: StepConfigPanelProps) {
  const [localName, setLocalName] = useState(step.name);
  const [localPrompt, setLocalPrompt] = useState(step.prompt ?? "");

  const debouncedUpdateName = useDebouncedCallback((name: string) => {
    onUpdate({ name });
  }, 500);
  const debouncedUpdatePrompt = useDebouncedCallback((prompt: string) => {
    onUpdate({ prompt });
  }, 500);

  const sourceTarget = step.session_target?.kind === "step" ? step.session_target : undefined;
  const isFinalStep = steps[steps.length - 1]?.id === step.id;

  return (
    <div
      key={step.id}
      className="rounded-[10px] border bg-card animate-in fade-in-0 slide-in-from-top-2 duration-200"
      data-settings-dirty={isWorkflowStepDirty(step, savedStep)}
      data-settings-dirty-level="container"
      data-testid={`workflow-step-panel-${step.id}`}
    >
      <StepConfigHeader
        step={step}
        savedStep={savedStep}
        localName={localName}
        onLocalNameChange={setLocalName}
        onUpdate={onUpdate}
        onRemove={onRemove}
        readOnly={readOnly}
        debouncedUpdateName={debouncedUpdateName}
      />
      <div className="space-y-4 px-3.5 py-3.5 sm:space-y-[18px] sm:px-5 sm:py-[18px]">
        <WorkflowStepRulesEditor
          step={step}
          steps={steps}
          onUpdate={onUpdate}
          readOnly={readOnly}
          isFinalStep={isFinalStep}
          agentSelector={
            <WorkflowStepAgentProfileSelector
              step={step}
              savedStep={savedStep}
              steps={steps}
              onUpdate={onUpdate}
              onRestoreSource={
                sourceTarget && onRestoreSourceStep
                  ? () => onRestoreSourceStep(sourceTarget.step_id)
                  : undefined
              }
              readOnly={readOnly}
            />
          }
          instructions={
            <StepPromptSection
              step={step}
              savedStep={savedStep}
              localPrompt={localPrompt}
              onLocalPromptChange={setLocalPrompt}
              debouncedUpdatePrompt={debouncedUpdatePrompt}
              readOnly={readOnly}
            />
          }
        />
      </div>
      <StepSettingsGroups
        step={step}
        savedStep={savedStep}
        steps={steps}
        onUpdate={onUpdate}
        readOnly={readOnly}
        onSessionConfigResolutionPendingChange={onSessionConfigResolutionPendingChange}
      />
    </div>
  );
}
