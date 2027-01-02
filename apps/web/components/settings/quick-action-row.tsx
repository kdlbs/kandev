"use client";

import { createElement, type ReactNode } from "react";
import { IconTrash, type Icon } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { useTranslation } from "react-i18next";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";

export type QuickActionValue = {
  id: string;
  label: string;
  hint: string;
  icon: string;
  prompt_template: string;
};

export type QuickActionIconChoice = { key: string; icon: Icon; labelKey: string };

type Labels = {
  icon: string;
  label: string;
  hint: string;
  hintPlaceholder: string;
  editPrompt: string;
  hidePrompt: string;
  remove: string;
  labelAria?: string;
  hintAria?: string;
};

function QuickActionIconField<T extends QuickActionValue>({
  labels,
  preset,
  iconChoices,
  dirty,
  onPatch,
}: {
  labels: Labels;
  preset: T;
  iconChoices: readonly QuickActionIconChoice[];
  dirty: boolean;
  onPatch: (patch: Partial<T>) => void;
}) {
  const { t } = useTranslation();
  const currentIcon =
    iconChoices.find((choice) => choice.key === preset.icon)?.icon ?? iconChoices[0]?.icon;
  return (
    <div className="flex flex-col gap-0.5">
      <span className="text-[10px] text-muted-foreground">{labels.icon}</span>
      <Select value={preset.icon} onValueChange={(value) => onPatch({ icon: value } as Partial<T>)}>
        <SelectTrigger
          className={settingsControlClassName("cursor-pointer py-0.5 text-sm")}
          aria-label={labels.icon}
          data-settings-dirty={dirty}
        >
          <SelectValue>
            {currentIcon && createElement(currentIcon, { className: "h-4 w-4" })}
          </SelectValue>
        </SelectTrigger>
        <SelectContent>
          {iconChoices.map((choice) => {
            const ChoiceIcon = choice.icon;
            return (
              <SelectItem key={choice.key} value={choice.key} className="cursor-pointer">
                <span className="flex items-center gap-2">
                  <ChoiceIcon className="h-3.5 w-3.5" />
                  {t(choice.labelKey)}
                </span>
              </SelectItem>
            );
          })}
        </SelectContent>
      </Select>
    </div>
  );
}

export function QuickActionRow<T extends QuickActionValue>({
  preset,
  baseline,
  expanded,
  onToggle,
  onPatch,
  onRemove,
  labels,
  iconChoices,
  testId,
  prompt,
}: {
  preset: T;
  baseline?: T;
  expanded: boolean;
  onToggle: () => void;
  onPatch: (patch: Partial<T>) => void;
  onRemove: () => void;
  labels: Labels;
  iconChoices: readonly QuickActionIconChoice[];
  testId?: string;
  prompt: ReactNode;
}) {
  const fieldDirty = <K extends keyof T>(field: K) =>
    !baseline || preset[field] !== baseline[field];
  return (
    <div
      className="rounded-md border"
      data-testid={testId}
      data-settings-dirty={JSON.stringify(preset) !== JSON.stringify(baseline)}
      data-settings-dirty-level="container"
    >
      <div className="flex flex-wrap items-end gap-2 p-2">
        <QuickActionIconField
          labels={labels}
          preset={preset}
          iconChoices={iconChoices}
          dirty={fieldDirty("icon")}
          onPatch={onPatch}
        />
        <div className="flex min-w-0 flex-col gap-0.5 max-md:flex-1">
          <span className="text-[10px] text-muted-foreground">{labels.label}</span>
          <Input
            id={`quick-action-label-${preset.id}`}
            aria-label={labels.labelAria ?? labels.label}
            className={settingsControlClassName("w-40 max-md:w-full")}
            value={preset.label}
            data-settings-dirty={fieldDirty("label")}
            placeholder={labels.label}
            onChange={(event) => onPatch({ label: event.target.value } as Partial<T>)}
          />
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-0.5 max-md:basis-full">
          <span className="text-[10px] text-muted-foreground">{labels.hint}</span>
          <Input
            id={`quick-action-hint-${preset.id}`}
            aria-label={labels.hintAria ?? labels.hint}
            className={settingsControlClassName()}
            value={preset.hint}
            data-settings-dirty={fieldDirty("hint")}
            placeholder={labels.hintPlaceholder}
            onChange={(event) => onPatch({ hint: event.target.value } as Partial<T>)}
          />
        </div>
        <Button
          type="button"
          variant="outline"
          className={settingsActionClassName("cursor-pointer")}
          onClick={onToggle}
        >
          {expanded ? labels.hidePrompt : labels.editPrompt}
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className={controlSizingClassName("icon", "cursor-pointer text-destructive")}
          onClick={onRemove}
          aria-label={labels.remove}
        >
          <IconTrash className="h-3.5 w-3.5" />
        </Button>
      </div>
      {expanded && prompt}
    </div>
  );
}
