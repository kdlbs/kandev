"use client";

import { CardContent } from "@kandev/ui/card";
import { Label } from "@kandev/ui/label";
import { RadioGroup, RadioGroupItem } from "@kandev/ui/radio-group";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useTranslation } from "react-i18next";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import {
  SPRITE_KEEP_RUNNING,
  SPRITES_2,
  spriteResourcesEqual,
  type SpriteResources,
} from "./sprite-resources";

// Select items cannot hold an empty value, so the provider default needs a token.
export const DEFAULT_VALUE = "default";
export const SUSPEND = "suspend";
export const MAX_SUSPENDABLE_MEMORY_GB = 16;

export const CPU_OPTIONS = ["1", "2", "4", "8", "16"];
export const MEMORY_OPTIONS = ["2", "4", "8", "16", "24", "32"];
export const DISK_OPTIONS = ["50", "100", "250", "500", "1024"];
export const IDLE_TIMEOUT_OPTIONS = [
  "10000",
  "30000",
  "60000",
  "300000",
  "900000",
  "3600000",
  "86400000",
];

type RadioOption = { value: string; labelKey: string; descriptionKey: string };

export const SPRITES_1 = "1";
export const VERSIONS: RadioOption[] = [
  {
    value: SPRITES_1,
    labelKey: "executors:spriteVersion1",
    descriptionKey: "executors:spriteVersion1Description",
  },
  {
    value: SPRITES_2,
    labelKey: "executors:spriteVersion2",
    descriptionKey: "executors:spriteVersion2Description",
  },
];

export const IDLE_MODES: RadioOption[] = [
  {
    value: DEFAULT_VALUE,
    labelKey: "executors:spriteDefault",
    descriptionKey: "executors:spriteIdleDefaultDescription",
  },
  {
    value: SUSPEND,
    labelKey: "executors:spriteIdleSuspend",
    descriptionKey: "executors:spriteIdleSuspendDescription",
  },
  {
    value: "warm",
    labelKey: "executors:spriteIdleStop",
    descriptionKey: "executors:spriteIdleStopDescription",
  },
  {
    value: SPRITE_KEEP_RUNNING,
    labelKey: "executors:spriteIdleKeepRunning",
    descriptionKey: "executors:spriteIdleKeepRunningDescription",
  },
];

export const gigabytes = (value: string) => `${value} GB`;
export const virtualCpus = (value: string) => `${value} vCPU`;

export function formatDuration(milliseconds: string, language: string): string {
  const seconds = Number(milliseconds) / 1000;
  let unit = "second";
  let amount = seconds;
  if (seconds >= 3600) {
    unit = "hour";
    amount = seconds / 3600;
  } else if (seconds >= 60) {
    unit = "minute";
    amount = seconds / 60;
  }
  return new Intl.NumberFormat(language, { style: "unit", unit, unitDisplay: "long" }).format(
    amount,
  );
}

type SpriteResourcesCardProps = {
  value: SpriteResources;
  baseline: SpriteResources;
  onChange: (value: SpriteResources) => void;
};

export function SpriteResourcesCard({ value, baseline, onChange }: SpriteResourcesCardProps) {
  const { t } = useTranslation();
  const update = (patch: Partial<SpriteResources>) => onChange({ ...value, ...patch });

  return (
    <SettingsCard
      isDirty={!spriteResourcesEqual(value, baseline)}
      data-testid="sprite-resources-card"
    >
      <SettingsCardHeader
        title={t("executors:spriteVersion")}
        description={t("executors:spriteVersionDescription")}
      />
      <CardContent className="space-y-5">
        <RadioChoice
          id="sprite-version"
          label={t("executors:spriteVersion")}
          hideLabel
          options={VERSIONS}
          value={value.version === SPRITES_2 ? SPRITES_2 : SPRITES_1}
          onChange={(version) => update({ version })}
        />
        {value.version === SPRITES_2 && <ResourceFields value={value} update={update} />}
      </CardContent>
    </SettingsCard>
  );
}

function ResourceFields({
  value,
  update,
}: {
  value: SpriteResources;
  update: (patch: Partial<SpriteResources>) => void;
}) {
  const { t, i18n } = useTranslation();
  const cannotSuspend =
    Number(value.memoryGb) > MAX_SUSPENDABLE_MEMORY_GB && value.autoIdle === SUSPEND;
  return (
    <div className="space-y-5 border-t pt-5">
      <p className="text-sm text-muted-foreground">{t("executors:spriteResourcesDescription")}</p>
      <div className="grid gap-4 md:grid-cols-3">
        <ResourceSelect
          id="sprite-cpu"
          label={t("executors:spriteCpu")}
          value={value.cpus}
          options={CPU_OPTIONS}
          format={virtualCpus}
          onChange={(cpus) => update({ cpus })}
        />
        <ResourceSelect
          id="sprite-memory"
          label={t("executors:spriteMemory")}
          value={value.memoryGb}
          options={MEMORY_OPTIONS}
          format={gigabytes}
          onChange={(memoryGb) => update({ memoryGb })}
        />
        <ResourceSelect
          id="sprite-disk"
          label={t("executors:spriteDisk")}
          value={value.diskGb}
          options={DISK_OPTIONS}
          format={gigabytes}
          onChange={(diskGb) => update({ diskGb })}
        />
      </div>
      <RadioChoice
        id="sprite-idle"
        label={t("executors:spriteWhenIdle")}
        options={IDLE_MODES}
        value={value.autoIdle || DEFAULT_VALUE}
        onChange={(next) => update({ autoIdle: next === DEFAULT_VALUE ? "" : next })}
      />
      {cannotSuspend && (
        <p role="status" className="text-sm text-amber-600 dark:text-amber-400">
          {t("executors:spriteCannotSuspend")}
        </p>
      )}
      {value.autoIdle !== SPRITE_KEEP_RUNNING && (
        <div className="grid gap-4 md:grid-cols-3">
          <ResourceSelect
            id="sprite-idle-timeout"
            label={t("executors:spriteIdleAfter")}
            value={value.idleTimeoutMs}
            options={IDLE_TIMEOUT_OPTIONS}
            format={(timeout) => formatDuration(timeout, i18n.language)}
            onChange={(idleTimeoutMs) => update({ idleTimeoutMs })}
          />
        </div>
      )}
    </div>
  );
}

function RadioChoice({
  id,
  label,
  hideLabel,
  options,
  value,
  onChange,
}: {
  id: string;
  label: string;
  hideLabel?: boolean;
  options: RadioOption[];
  value: string;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-2">
      {!hideLabel && <Label id={`${id}-label`}>{label}</Label>}
      <RadioGroup
        value={value}
        onValueChange={onChange}
        {...(hideLabel ? { "aria-label": label } : { "aria-labelledby": `${id}-label` })}
        className="gap-1"
      >
        {options.map((option) => (
          <Label
            key={option.value}
            htmlFor={`${id}-${option.value}`}
            className="flex cursor-pointer items-start gap-3 py-1.5 font-normal max-md:min-h-11"
          >
            <RadioGroupItem id={`${id}-${option.value}`} value={option.value} className="mt-0.5" />
            <span className="min-w-0 space-y-0.5">
              <span className="block text-sm">{t(option.labelKey)}</span>
              <span className="block text-sm text-muted-foreground">
                {t(option.descriptionKey)}
              </span>
            </span>
          </Label>
        ))}
      </RadioGroup>
    </div>
  );
}

function ResourceSelect({
  id,
  label,
  value,
  options,
  format,
  onChange,
}: {
  id: string;
  label: string;
  value: string;
  options: string[];
  format: (value: string) => string;
  onChange: (value: string) => void;
}) {
  const { t } = useTranslation();
  // A value saved through the API can fall outside the offered sizes.
  const choices = value && !options.includes(value) ? [value, ...options] : options;
  return (
    <div className="min-w-0 space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <Select
        value={value || DEFAULT_VALUE}
        onValueChange={(next) => onChange(next === DEFAULT_VALUE ? "" : next)}
      >
        <SelectTrigger id={id} className="w-full cursor-pointer max-md:min-h-11">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value={DEFAULT_VALUE}>{t("executors:spriteDefault")}</SelectItem>
          {choices.map((choice) => (
            <SelectItem key={choice} value={choice}>
              {format(choice)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}
