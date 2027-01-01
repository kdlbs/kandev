"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconPlus, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@kandev/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { MobilePickerSheet } from "@/components/task/mobile/mobile-picker-sheet";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { WorkflowStep } from "@/lib/types/http";
import { isWorkflowStepValueDirty } from "./workflow-dirty-state";
import { STEP_ICON_BUTTON_CLASS, STEP_TEXT_ACTION_CLASS } from "./workflow-pipeline-editor-helpers";
import { StepOptionControl } from "./workflow-step-option-controls";
import {
  STEP_OPTION_GROUPS,
  STEP_OPTIONS,
  type StepOption,
  type StepOptionContext,
  type StepOptionGroup,
} from "./workflow-step-options";

type StepOptionsSectionProps = {
  step: WorkflowStep;
  savedStep?: WorkflowStep;
  steps: WorkflowStep[];
  onUpdate: (updates: Partial<WorkflowStep>) => void;
  /** Adds agent overrides, which are edited beside the agent choice. */
  onAddAgentOverrides?: () => void;
  readOnly: boolean;
};

type OptionChoice = {
  id: string;
  group: StepOptionGroup;
  titleKey: string;
  descriptionKey: string;
  onAdd: () => void;
};

function StepOptionRow({
  option,
  context,
  onUpdate,
  readOnly,
}: {
  option: StepOption;
  context: StepOptionContext;
  onUpdate: StepOptionsSectionProps["onUpdate"];
  readOnly: boolean;
}) {
  const { t } = useTranslation();
  const { step, savedStep, steps } = context;
  const title = t(option.titleKey);
  return (
    <li
      className="-mx-2 flex min-w-0 items-center gap-3 border-b border-border/70 px-2 py-2.5"
      data-settings-dirty={isWorkflowStepValueDirty(step, savedStep, option.value)}
      data-testid={`${step.id}-option-${option.id}`}
    >
      <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-4 gap-y-2">
        <div className="min-w-0 flex-[1_1_9rem]">
          <p className="text-sm">{title}</p>
          <p className="text-xs leading-relaxed text-muted-foreground">
            {t(option.descriptionKey)}
          </p>
        </div>
        <StepOptionControl
          option={option}
          step={step}
          steps={steps}
          onUpdate={onUpdate}
          readOnly={readOnly}
        />
      </div>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        className={STEP_ICON_BUTTON_CLASS}
        disabled={readOnly}
        aria-label={t("workflows:stepOptionRemove", { option: title })}
        onClick={() => onUpdate(option.remove(context))}
        data-testid={`${step.id}-option-${option.id}-remove`}
      >
        <IconX className="size-4" aria-hidden="true" />
      </Button>
    </li>
  );
}

function OptionChoiceList({
  stepId,
  choices,
  autoFocus,
  search,
  onSearchChange,
  onChoose,
}: {
  stepId: string;
  choices: OptionChoice[];
  autoFocus: boolean;
  search: string;
  onSearchChange: (search: string) => void;
  onChoose: (choice: OptionChoice) => void;
}) {
  const { t } = useTranslation();
  return (
    <Command>
      <CommandInput
        autoFocus={autoFocus}
        value={search}
        onValueChange={onSearchChange}
        placeholder={t("workflows:stepOptionSearch")}
        aria-label={t("workflows:stepOptionSearch")}
      />
      <CommandList className="max-h-[min(60vh,24rem)] overscroll-contain">
        <CommandEmpty>{t("workflows:stepOptionNoMatch")}</CommandEmpty>
        {STEP_OPTION_GROUPS.map((group) => {
          const groupChoices = choices.filter((choice) => choice.group === group.id);
          if (groupChoices.length === 0) return null;
          return (
            <CommandGroup key={group.id} heading={t(group.labelKey)}>
              {groupChoices.map((choice) => (
                <CommandItem
                  key={choice.id}
                  value={`${t(choice.titleKey)} ${t(choice.descriptionKey)}`}
                  onSelect={() => onChoose(choice)}
                  className="min-h-11 cursor-pointer"
                  data-testid={`${stepId}-add-option-${choice.id}`}
                >
                  <span className="min-w-0">
                    <span className="block text-sm">{t(choice.titleKey)}</span>
                    <span className="block text-xs text-muted-foreground">
                      {t(choice.descriptionKey)}
                    </span>
                  </span>
                </CommandItem>
              ))}
            </CommandGroup>
          );
        })}
      </CommandList>
    </Command>
  );
}

function AddOptionMenu({
  stepId,
  choices,
  readOnly,
}: {
  stepId: string;
  choices: OptionChoice[];
  readOnly: boolean;
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const changeOpen = (next: boolean) => {
    if (next) setSearch("");
    setOpen(next);
  };
  const list = (
    <OptionChoiceList
      stepId={stepId}
      choices={choices}
      autoFocus={!isMobile}
      search={search}
      onSearchChange={setSearch}
      onChoose={(choice) => {
        setOpen(false);
        choice.onAdd();
      }}
    />
  );
  const trigger = (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      className={STEP_TEXT_ACTION_CLASS}
      disabled={readOnly || choices.length === 0}
      data-testid="workflow-step-add-option"
    >
      <IconPlus className="size-4" aria-hidden="true" />
      {t("workflows:stepOptionAdd")}
    </Button>
  );
  if (isMobile) {
    return (
      <MobilePickerSheet
        open={open}
        onOpenChange={changeOpen}
        title={t("workflows:stepOptionAdd")}
        trigger={trigger}
      >
        {list}
      </MobilePickerSheet>
    );
  }
  return (
    <Popover open={open} onOpenChange={changeOpen}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent align="start" className="w-[min(24rem,calc(100vw-2rem))] p-0">
        {list}
      </PopoverContent>
    </Popover>
  );
}

/** Lists the step's changed options and offers the ones it can still add. */
export function StepOptionsSection({
  step,
  savedStep,
  steps,
  onUpdate,
  onAddAgentOverrides,
  readOnly,
}: StepOptionsSectionProps) {
  const { t } = useTranslation();
  const context: StepOptionContext = { step, savedStep, steps };
  const active = STEP_OPTIONS.filter((option) => option.isSet(context));
  const choices: OptionChoice[] = STEP_OPTIONS.filter(
    (option) => !option.isSet(context) && (option.isAvailable?.(context) ?? true),
  ).map((option) => ({ ...option, onAdd: () => onUpdate(option.add(context)) }));
  if (onAddAgentOverrides) {
    choices.push({
      id: "agent-overrides",
      group: "agent",
      titleKey: "workflows:stepOptionAgentOverrides",
      descriptionKey: "workflows:stepOptionAgentOverridesDescription",
      onAdd: onAddAgentOverrides,
    });
  }
  return (
    <section
      className="border-t border-border px-3.5 py-3.5 sm:px-5"
      aria-label={t("workflows:stepSettings")}
      data-testid="workflow-step-settings"
    >
      <div className="flex items-baseline gap-2.5">
        <h4 className="text-[13px] font-medium text-muted-foreground">
          {t("workflows:stepSettings")}
        </h4>
        {active.length === 0 && (
          <span className="text-xs text-muted-foreground">
            {t("workflows:stepSummaryAllDefaults")}
          </span>
        )}
      </div>
      {active.length > 0 && (
        <ul className="mb-1">
          {active.map((option) => (
            <StepOptionRow
              key={option.id}
              option={option}
              context={context}
              onUpdate={onUpdate}
              readOnly={readOnly}
            />
          ))}
        </ul>
      )}
      <AddOptionMenu stepId={step.id} choices={choices} readOnly={readOnly} />
    </section>
  );
}
