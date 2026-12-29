"use client";

import { useContext, useState, type KeyboardEvent, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconCheck, IconChevronDown } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import {
  Drawer,
  DrawerContent,
  DrawerHeader,
  DrawerNested,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { ModalDrawerContentContext } from "@kandev/ui/modal-drawer-context";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import type { WorkflowCompletionConditions, WorkflowStep } from "@/lib/types/http";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { cn } from "@/lib/utils";
import {
  hasCompletionMove,
  signalMoveEligible,
  completionPolicyConflict,
  completionPolicyForPreset,
  type CompletionPreset,
} from "./workflow-step-rules";
import { workflowPhraseControlClassName } from "./workflow-pipeline-editor-helpers";

type CompletionConditionControlProps = {
  step: WorkflowStep;
  steps: WorkflowStep[];
  isFinalStep: boolean;
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  readOnly: boolean;
};

const CONDITION_CHOICES: Array<{ value: string; labelKey: string; preset?: CompletionPreset }> = [
  { value: "turn_end", labelKey: "workflows:stepRuleTurnEnds" },
  { value: "agent_signal", labelKey: "workflows:stepRuleAgentSignals" },
  { value: "open_pr", labelKey: "workflows:stepRuleOpenPR", preset: "open" },
  { value: "draft_pr", labelKey: "workflows:stepRuleDraftPR", preset: "draft" },
  { value: "ready_pr", labelKey: "workflows:stepRuleReadyPR", preset: "ready" },
  { value: "ready_pr_ci", labelKey: "workflows:stepRuleReadyCI", preset: "ready_with_ci" },
];

const POLICY_STATE_LABEL_KEYS: Record<WorkflowCompletionConditions["state"], string> = {
  open: "workflows:stepRulePolicyOpen",
  draft: "workflows:stepRulePolicyDraft",
  ready: "workflows:stepRulePolicyReady",
};

function policyMatchesPreset(
  policy: WorkflowCompletionConditions,
  preset: CompletionPreset,
): boolean {
  const expected = completionPolicyForPreset(preset);
  return (
    policy.state === expected.state &&
    policy.required_ci === expected.required_ci &&
    policy.resolved_threads === expected.resolved_threads &&
    policy.human_approval === expected.human_approval
  );
}

function getConditionChoice(step: WorkflowStep): string {
  const policy = step.completion_conditions;
  if (!policy) return step.auto_advance_requires_signal ? "agent_signal" : "turn_end";
  const choice = CONDITION_CHOICES.find(
    (item) => item.preset !== undefined && policyMatchesPreset(policy, item.preset),
  );
  return choice?.value ?? "custom_conditions";
}

function conditionSummary(
  policy: WorkflowCompletionConditions | null | undefined,
  waitForSignal: boolean,
  t: (key: string) => string,
): string {
  if (!policy)
    return t(waitForSignal ? "workflows:stepRuleAgentSignals" : "workflows:stepRuleTurnEnds");
  const clauses = [
    t(POLICY_STATE_LABEL_KEYS[policy.state]),
    ...(policy.required_ci ? [t("workflows:stepRuleChecksPass")] : []),
    ...(policy.resolved_threads ? [t("workflows:stepRuleThreadsResolved")] : []),
    ...(policy.human_approval ? [t("workflows:stepRuleHumanApproval")] : []),
  ];
  const condition = clauses.join(` ${t("workflows:stepRuleAnd")} `);
  return waitForSignal ? `${t("workflows:stepRuleAfterSignal")}: ${condition}` : condition;
}

function CompletionCustomConditions({
  signal,
  allowSignal,
  onSignalChange,
  policy,
  readOnly,
  onChange,
  onBack,
  onDone,
  onReset,
}: {
  signal: boolean;
  allowSignal: boolean;
  onSignalChange: (enabled: boolean) => void;
  policy: WorkflowCompletionConditions;
  readOnly: boolean;
  onChange: (value: WorkflowCompletionConditions) => void;
  onBack: () => void;
  onDone: () => void;
  onReset: () => void;
}) {
  const { t } = useTranslation();
  const update = (patch: Partial<WorkflowCompletionConditions>) =>
    onChange({ ...policy, ...patch });
  return (
    <div className="space-y-4" data-testid="workflow-completion-custom-conditions">
      <div className="flex items-center justify-between gap-2">
        <Button type="button" variant="ghost" size="sm" onClick={onBack}>
          {t("workflows:stepRuleBack")}
        </Button>
        <span className="text-sm font-medium">{t("workflows:stepRuleCustomTitle")}</span>
      </div>
      <label className="block space-y-1.5 text-sm">
        <span>{t("workflows:stepRulePRState")}</span>
        <Select
          value={policy.state}
          onValueChange={(state: WorkflowCompletionConditions["state"]) => update({ state })}
          disabled={readOnly}
        >
          <SelectTrigger aria-label={t("workflows:stepRulePRState")} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="open">{t("workflows:stepRulePolicyOpen")}</SelectItem>
            <SelectItem value="draft">{t("workflows:stepRulePolicyDraft")}</SelectItem>
            <SelectItem value="ready">{t("workflows:stepRulePolicyReady")}</SelectItem>
          </SelectContent>
        </Select>
      </label>
      <fieldset className="space-y-3">
        <legend className="mb-2 text-sm font-medium">{t("workflows:stepRuleAlsoRequire")}</legend>
        <ConditionCheckbox
          id="require-agent-signal"
          label={t("workflows:waitForAgentCompletionSignal")}
          checked={signal}
          disabled={readOnly || !allowSignal}
          onChange={onSignalChange}
        />
        <ConditionCheckbox
          id="required-ci"
          label={t("workflows:stepRuleChecksPass")}
          checked={policy.required_ci}
          disabled={readOnly}
          onChange={(required_ci) => update({ required_ci })}
        />
        <ConditionCheckbox
          id="resolved-threads"
          label={t("workflows:stepRuleThreadsResolved")}
          checked={policy.resolved_threads}
          disabled={readOnly}
          onChange={(resolved_threads) => update({ resolved_threads })}
        />
        <ConditionCheckbox
          id="human-approval"
          label={t("workflows:stepRuleHumanApproval")}
          checked={policy.human_approval}
          disabled={readOnly}
          onChange={(human_approval) => update({ human_approval })}
        />
      </fieldset>
      <div className="flex flex-wrap justify-between gap-2 border-t border-border pt-3">
        <Button type="button" variant="ghost" onClick={onReset} disabled={readOnly}>
          {t("workflows:stepRuleReset")}
        </Button>
        <Button type="button" onClick={onDone}>
          {t("workflows:stepRuleDone")}
        </Button>
      </div>
    </div>
  );
}

function ConditionCheckbox({
  id,
  label,
  checked,
  disabled,
  onChange,
}: {
  id: string;
  label: string;
  checked: boolean;
  disabled: boolean;
  onChange: (checked: boolean) => void;
}) {
  return (
    <label className="flex min-h-11 cursor-pointer items-center gap-3 text-sm">
      <Checkbox
        id={id}
        checked={checked}
        disabled={disabled}
        onCheckedChange={(value) => onChange(value === true)}
      />
      <span>{label}</span>
    </label>
  );
}

function nextCompletionMenuIndex(key: string, currentIndex: number, itemCount: number): number {
  if (key === "Home") return 0;
  if (key === "End") return itemCount - 1;
  const direction = key === "ArrowDown" || key === "ArrowRight" ? 1 : -1;
  return (currentIndex + direction + itemCount) % itemCount;
}

function ConditionChoiceList({
  selected,
  allowSignal,
  allowPR,
  readOnly,
  isTouchPointer,
  onChoose,
  onCustom,
}: {
  selected: string;
  allowSignal: boolean;
  allowPR: boolean;
  readOnly: boolean;
  isTouchPointer: boolean;
  onChoose: (choice: string) => void;
  onCustom: () => void;
}) {
  const { t } = useTranslation();
  const moveFocus = (event: KeyboardEvent<HTMLDivElement>) => {
    if (!["ArrowDown", "ArrowRight", "ArrowUp", "ArrowLeft", "Home", "End"].includes(event.key))
      return;
    const items = Array.from(
      event.currentTarget.querySelectorAll<HTMLButtonElement>(
        '[role="menuitemradio"]:not(:disabled), [role="menuitem"]:not(:disabled)',
      ),
    );
    if (items.length === 0) return;
    const activeButton = (event.target as Element).closest("button");
    const currentIndex = items.indexOf(activeButton as HTMLButtonElement);
    const startIndex = currentIndex < 0 ? 0 : currentIndex;
    const nextIndex = nextCompletionMenuIndex(event.key, startIndex, items.length);
    event.preventDefault();
    items[nextIndex]?.focus();
  };
  const choose = (choice: string) => {
    if (readOnly) return;
    onChoose(choice);
  };
  return (
    <div
      className="space-y-1 p-1"
      role="menu"
      aria-label={t("workflows:stepRuleMoveWhen")}
      onKeyDown={moveFocus}
    >
      {CONDITION_CHOICES.map((choice) => {
        const disabled =
          Boolean(choice.preset && !allowPR) || (choice.value === "agent_signal" && !allowSignal);
        const active = selected === choice.value;
        return (
          <button
            key={choice.value}
            type="button"
            role="menuitemradio"
            className={cn(
              "flex w-full items-center gap-2 rounded-md px-2 text-left text-sm hover:bg-accent disabled:cursor-not-allowed disabled:opacity-45",
              isTouchPointer ? "min-h-11" : "min-h-10",
              active && "bg-accent text-accent-foreground",
            )}
            disabled={disabled || readOnly}
            aria-checked={active}
            autoFocus={active}
            onClick={() => choose(choice.value)}
          >
            {active ? (
              <IconCheck className="size-4 shrink-0" aria-hidden="true" />
            ) : (
              <span className="size-4 shrink-0" />
            )}
            {t(choice.labelKey)}
          </button>
        );
      })}
      <div className="border-t border-border pt-1">
        <button
          type="button"
          role="menuitem"
          className={cn(
            "w-full rounded-md px-2 text-left text-sm hover:bg-accent disabled:opacity-45",
            isTouchPointer ? "min-h-11" : "min-h-10",
          )}
          disabled={readOnly || !allowPR}
          onClick={onCustom}
        >
          {t("workflows:stepRuleCustom")}
        </button>
      </div>
    </div>
  );
}

function ConditionPopover({
  open,
  onOpenChange,
  trigger,
  menu,
  isMobile,
  title,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger: ReactNode;
  menu: ReactNode;
  isMobile: boolean;
  title: string;
}) {
  const nested = useContext(ModalDrawerContentContext);
  const DrawerRoot = nested ? DrawerNested : Drawer;

  if (isMobile) {
    return (
      <DrawerRoot open={open} onOpenChange={onOpenChange}>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent className="h-[min(80dvh,42rem)] max-h-[80dvh] flex-col overflow-hidden pb-[max(1rem,env(safe-area-inset-bottom))]">
          <DrawerHeader className="shrink-0">
            <DrawerTitle>{title}</DrawerTitle>
          </DrawerHeader>
          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain px-3 pb-3">{menu}</div>
        </DrawerContent>
      </DrawerRoot>
    );
  }
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent align="start" className="w-[min(22rem,calc(100vw-2rem))] p-2">
        {menu}
      </PopoverContent>
    </Popover>
  );
}

function buildCompletionTrigger({
  label,
  open,
  disabled,
  isTouchPointer,
  testIdProps,
}: {
  label: string;
  open: boolean;
  disabled: boolean;
  isTouchPointer: boolean;
  testIdProps: Record<string, string>;
}) {
  return (
    <Button
      type="button"
      variant="ghost"
      aria-label={testIdProps.ariaLabel}
      aria-expanded={open}
      aria-haspopup="menu"
      disabled={disabled}
      className={workflowPhraseControlClassName(
        isTouchPointer,
        "min-w-0 justify-between gap-1.5 text-left font-medium disabled:opacity-60 md:w-full",
      )}
      data-testid="workflow-step-completion-condition"
    >
      <span className="min-w-0 whitespace-normal break-words">{label}</span>
      <span className="flex shrink-0 items-center" aria-hidden="true">
        <IconChevronDown className="size-3.5" />
      </span>
    </Button>
  );
}

export function CompletionConditionControl({
  step,
  steps,
  isFinalStep,
  onUpdate,
  readOnly,
}: CompletionConditionControlProps) {
  const { t } = useTranslation();
  const { isMobile, isTablet } = useResponsiveBreakpoint();
  const isTouchPointer = isMobile || isTablet;
  const [open, setOpen] = useState(false);
  const [editingCustom, setEditingCustom] = useState(false);
  const policy = step.completion_conditions;
  const selected = getConditionChoice(step);
  const allowPR = canSelectPRPreset(step, isFinalStep);
  const allowSignal = signalMoveEligible(step, steps);
  const label =
    !allowSignal && step.auto_advance_requires_signal
      ? t("workflows:stepRuleSignalInactive")
      : conditionSummary(policy, step.auto_advance_requires_signal === true, t);

  const choose = (choice: string) => {
    if (choice === "turn_end") {
      onUpdate({ completion_conditions: null, auto_advance_requires_signal: false });
      setOpen(false);
      return;
    }
    if (choice === "agent_signal") {
      onUpdate({ completion_conditions: null, auto_advance_requires_signal: true });
      setOpen(false);
      return;
    }
    const preset = CONDITION_CHOICES.find((item) => item.value === choice)?.preset;
    if (preset) {
      onUpdate({ completion_conditions: completionPolicyForPreset(preset) });
      setOpen(false);
    }
  };

  const openCustom = () => {
    setEditingCustom(true);
  };
  const updateCustom = (completion_conditions: WorkflowCompletionConditions) =>
    onUpdate({ completion_conditions });
  const customPolicy = policy ?? completionPolicyForPreset("open");
  const trigger = buildCompletionTrigger({
    label,
    open,
    disabled: readOnly || (!policy && !hasCompletionMove(step)),
    isTouchPointer,
    testIdProps: {
      ariaLabel: t("workflows:stepRuleConditionLabel", { condition: label }),
    },
  });
  const menu = editingCustom ? (
    <CompletionCustomConditions
      allowSignal={allowSignal}
      policy={customPolicy}
      signal={step.auto_advance_requires_signal === true}
      onSignalChange={(auto_advance_requires_signal) =>
        onUpdate({ completion_conditions: customPolicy, auto_advance_requires_signal })
      }
      readOnly={readOnly}
      onChange={updateCustom}
      onBack={() => setEditingCustom(false)}
      onDone={() => {
        setEditingCustom(false);
        setOpen(false);
      }}
      onReset={() => {
        onUpdate({ completion_conditions: null });
        setEditingCustom(false);
        setOpen(false);
      }}
    />
  ) : (
    <ConditionChoiceList
      allowSignal={allowSignal}
      selected={selected}
      allowPR={allowPR}
      readOnly={readOnly}
      isTouchPointer={isTouchPointer}
      onChoose={choose}
      onCustom={openCustom}
    />
  );

  return (
    <ConditionPopover
      open={open}
      onOpenChange={setOpen}
      trigger={trigger}
      menu={menu}
      isMobile={isMobile}
      title={t("workflows:stepRuleMenuTitle")}
    />
  );
}

function canSelectPRPreset(step: WorkflowStep, isFinalStep: boolean) {
  return Boolean(
    step.completion_conditions ||
    completionPolicyConflict(
      { ...step, completion_conditions: completionPolicyForPreset("ready") },
      isFinalStep,
    ) === null,
  );
}
