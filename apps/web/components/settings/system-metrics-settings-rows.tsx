"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { RadioGroup as RadioGroupPrimitive } from "radix-ui";
import { IconChevronRight } from "@tabler/icons-react";
import { Checkbox } from "@kandev/ui/checkbox";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@kandev/ui/collapsible";
import { Input } from "@kandev/ui/input";
import { RadioGroup, RadioGroupItem } from "@kandev/ui/radio-group";
import { Switch } from "@kandev/ui/switch";
import { deriveMeterPreset, METER_PRESETS, type MeterPreset } from "@/lib/system-metric-display";
import { METRIC_LABEL_MAX_LENGTH } from "@/lib/system-metric-labels";
import type { SessionResourceVisibility } from "@/lib/types/session-resources";
import type {
  SessionDetailsTrigger,
  SystemMetricId,
  SystemMetricIndicator,
  SystemMetricLabels,
  SystemMetricsGlobalSettings,
} from "@/lib/types/system";
import { cn } from "@/lib/utils";
import { SettingsCard } from "./settings-card";
import { SETTINGS_SWITCH_CLASS_NAME, settingsControlClassName } from "./settings-control";
import { SettingsRow } from "./settings-group";
import { MeterSample } from "./system-metrics-settings-sample";

export type SamplerControlsProps = {
  settings: SystemMetricsGlobalSettings;
  savedSettings: SystemMetricsGlobalSettings;
  loaded: boolean;
  onToggleMetric: (metric: SystemMetricId, checked: boolean) => void;
  onChangeSettings: (settings: SystemMetricsGlobalSettings) => void;
};

export type DisplayPreferencesProps = {
  showInTopbar: boolean;
  isShowInTopbarDirty?: boolean;
  onShowInTopbarChange: (checked: boolean) => void;
  indicator: SystemMetricIndicator;
  isIndicatorDirty?: boolean;
  onIndicatorChange: (value: SystemMetricIndicator) => void;
  rings: boolean;
  isRingsDirty?: boolean;
  onRingsChange: (checked: boolean) => void;
  values: boolean;
  isValuesDirty?: boolean;
  onValuesChange: (checked: boolean) => void;
  sessionDetailsTrigger: SessionDetailsTrigger;
  isSessionDetailsTriggerDirty?: boolean;
  onSessionDetailsTriggerChange: (value: SessionDetailsTrigger) => void;
  collectAllSessions: boolean;
  isCollectAllSessionsDirty?: boolean;
  onCollectAllSessionsChange: (checked: boolean) => void;
  sessionVisibility: SessionResourceVisibility;
  isSessionVisibilityDirty?: boolean;
  onSessionVisibilityChange: (value: SessionResourceVisibility) => void;
  labels: SystemMetricLabels;
  isLabelsDirty?: boolean;
  onLabelsChange: (labels: SystemMetricLabels) => void;
};

type DisplayPreferencesViewProps = DisplayPreferencesProps & {
  sampler: SamplerControlsProps;
};

const SESSION_VISIBILITY_OPTIONS: Array<{ value: SessionResourceVisibility; labelKey: string }> = [
  { value: "always", labelKey: "settings:sessionResourcesAlways" },
  { value: "active", labelKey: "settings:sessionResourcesWhenActive" },
  { value: "off", labelKey: "settings:sessionResourcesOff" },
];

const INDICATOR_OPTIONS: Array<{ value: SystemMetricIndicator; labelKey: string }> = [
  { value: "labels", labelKey: "settings:resourceIndicatorLabels" },
  { value: "icons", labelKey: "settings:resourceIndicatorIcons" },
  { value: "none", labelKey: "settings:resourceIndicatorNone" },
];

const PRESET_ROWS: Array<{
  value: MeterPreset;
  titleKey: string;
  noteKey: string;
}> = [
  {
    value: "minimal",
    titleKey: "settings:resourcePresetMinimal",
    noteKey: "settings:resourcePresetMinimalNote",
  },
  {
    value: "standard",
    titleKey: "settings:resourcePresetStandard",
    noteKey: "settings:resourcePresetStandardNote",
  },
  {
    value: "numbers",
    titleKey: "settings:resourcePresetNumbers",
    noteKey: "settings:resourcePresetNumbersNote",
  },
  {
    value: "custom",
    titleKey: "settings:resourcePresetCustom",
    noteKey: "settings:resourcePresetCustomNote",
  },
];

const LABEL_FIELDS = [
  ["cpu", "settings:resourceLabelCpu"],
  ["memory", "settings:resourceLabelMemory"],
  ["disk", "settings:resourceLabelDisk"],
] as const;

const METRIC_OPTIONS: Array<{ id: SystemMetricId; labelKey: string }> = [
  { id: "cpu_percent", labelKey: "settings:cpu" },
  { id: "memory_percent", labelKey: "settings:memory" },
  { id: "disk_percent", labelKey: "settings:disk" },
  { id: "cpu_temp", labelKey: "settings:cpuTemp" },
  { id: "io_load", labelKey: "settings:systemLoad1Min" },
];

function SegmentedRadio<T extends string>({
  label,
  value,
  options,
  onChange,
  isDirty,
  testId,
}: {
  label: string;
  value: T;
  options: Array<{ value: T; labelKey: string }>;
  onChange: (value: T) => void;
  isDirty: boolean;
  testId?: string;
}) {
  const { t } = useTranslation();
  return (
    <RadioGroupPrimitive.Root
      value={value}
      onValueChange={(next) => onChange(next as T)}
      aria-label={label}
      data-settings-dirty={isDirty}
      data-testid={testId}
      className="grid w-full grid-cols-3 gap-1 rounded-lg bg-muted p-0.5 md:inline-flex md:w-auto"
    >
      {options.map((option) => (
        <RadioGroupPrimitive.Item
          key={option.value}
          value={option.value}
          className="flex min-h-8 min-w-0 cursor-pointer items-center justify-center whitespace-nowrap rounded-md border-0 bg-transparent px-2 text-sm text-muted-foreground shadow-none outline-none transition-colors hover:text-foreground focus-visible:ring-[3px] focus-visible:ring-ring/50 data-[state=checked]:bg-background data-[state=checked]:text-foreground data-[state=checked]:shadow-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        >
          {t(option.labelKey)}
        </RadioGroupPrimitive.Item>
      ))}
    </RadioGroupPrimitive.Root>
  );
}

function SwitchRow({
  id,
  label,
  description,
  checked,
  isDirty,
  disabled,
  focusTarget,
  onCheckedChange,
}: {
  id: string;
  label: string;
  description: string;
  checked: boolean;
  isDirty: boolean;
  disabled?: boolean;
  focusTarget?: boolean;
  onCheckedChange: (checked: boolean) => void;
}) {
  return (
    <SettingsRow
      isDirty={isDirty}
      label={label}
      description={description}
      controlId={id}
      touchTarget="switch"
      control={
        <Switch
          id={id}
          checked={checked}
          data-settings-dirty={isDirty}
          disabled={disabled}
          data-settings-target-focus={focusTarget ? true : undefined}
          className={SETTINGS_SWITCH_CLASS_NAME}
          onCheckedChange={onCheckedChange}
        />
      }
    />
  );
}

function MeterPresetList(props: DisplayPreferencesViewProps) {
  const { t } = useTranslation();
  const [customOpen, setCustomOpen] = useState(false);
  const derived = deriveMeterPreset({
    indicator: props.indicator,
    rings: props.rings,
    values: props.values,
  });
  const selected = customOpen ? "custom" : derived;
  const shapeDirty = Boolean(props.isIndicatorDirty || props.isRingsDirty || props.isValuesDirty);
  const selectPreset = (next: MeterPreset) => {
    if (next === "custom") {
      setCustomOpen(true);
      return;
    }
    setCustomOpen(false);
    const target = METER_PRESETS[next];
    props.onIndicatorChange(target.indicator);
    props.onRingsChange(target.rings);
    props.onValuesChange(target.values);
  };
  const customLabels = props.labels;
  return (
    <>
      <RadioGroup
        value={selected}
        onValueChange={(next) => selectPreset(next as MeterPreset)}
        aria-label={t("settings:resourceMetersLook")}
        data-settings-dirty={shapeDirty}
        className="grid gap-0 divide-y divide-border/70"
      >
        {PRESET_ROWS.map((preset) => {
          const isSelected = selected === preset.value;
          let sample: {
            indicator: SystemMetricIndicator;
            rings: boolean;
            values: boolean;
          } | null = null;
          if (preset.value === "custom") {
            if (isSelected) {
              sample = {
                indicator: props.indicator,
                rings: props.rings,
                values: props.values,
              };
            }
          } else {
            sample = METER_PRESETS[preset.value];
          }
          return (
            <label
              key={preset.value}
              data-selected={isSelected}
              className="flex min-h-11 cursor-pointer flex-col gap-2 px-4 py-3 transition-colors data-[selected=true]:bg-muted/40 sm:flex-row sm:items-center sm:gap-3"
            >
              <span className="flex min-w-0 flex-1 items-start gap-3">
                <RadioGroupItem
                  value={preset.value}
                  aria-label={t(preset.titleKey)}
                  data-settings-dirty={shapeDirty}
                  className="mt-0.5 cursor-pointer"
                />
                <span className="min-w-0 flex-1">
                  <span className="block text-sm font-medium">{t(preset.titleKey)}</span>
                  <span className="block text-xs text-muted-foreground">{t(preset.noteKey)}</span>
                </span>
              </span>
              {sample ? (
                <span className="flex shrink-0 items-center pl-7 sm:pl-0">
                  <MeterSample
                    indicator={sample.indicator}
                    rings={sample.rings}
                    values={sample.values}
                    labels={customLabels}
                    testId={`meter-sample-${preset.value}`}
                  />
                </span>
              ) : null}
            </label>
          );
        })}
      </RadioGroup>
      {selected === "custom" ? <CustomMeterOptions {...props} /> : null}
    </>
  );
}

function CustomMeterOptions(props: DisplayPreferencesViewProps) {
  const { t } = useTranslation();
  const ringsDirty = Boolean(props.isRingsDirty);
  const valuesDirty = Boolean(props.isValuesDirty);
  return (
    <div className="divide-y divide-border/70 border-t border-border/70 px-4 pb-1 pl-8 sm:pl-11">
      <SettingsRow
        label={t("settings:resourceShow")}
        description={t("settings:resourceShowNote")}
        isDirty={ringsDirty || valuesDirty}
        control={
          <div className="flex flex-wrap items-center gap-x-5 gap-y-1">
            <label className="flex min-h-8 cursor-pointer items-center gap-2 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11">
              <Checkbox
                checked={props.rings}
                data-settings-dirty={ringsDirty}
                onCheckedChange={(checked) => {
                  if (checked !== true && !props.values) return;
                  props.onRingsChange(checked === true);
                }}
              />
              <span>{t("settings:resourceRing")}</span>
            </label>
            <label className="flex min-h-8 cursor-pointer items-center gap-2 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11">
              <Checkbox
                checked={props.values}
                data-settings-dirty={valuesDirty}
                onCheckedChange={(checked) => {
                  if (checked !== true && !props.rings) return;
                  props.onValuesChange(checked === true);
                }}
              />
              <span>{t("settings:resourcePercentage")}</span>
            </label>
          </div>
        }
      />
      <SettingsRow
        label={t("settings:resourceNameWith")}
        isDirty={Boolean(props.isIndicatorDirty)}
        control={
          <SegmentedRadio
            label={t("settings:resourceNameWith")}
            value={props.indicator}
            options={INDICATOR_OPTIONS}
            onChange={props.onIndicatorChange}
            isDirty={Boolean(props.isIndicatorDirty)}
            testId="system-metric-indicator"
          />
        }
      />
      {props.indicator === "labels" ? (
        <SettingsRow
          label={t("settings:resourceLabels")}
          isDirty={Boolean(props.isLabelsDirty)}
          control={
            <div className="grid w-full gap-2 sm:flex sm:flex-wrap sm:gap-3">
              {LABEL_FIELDS.map(([key, nameKey]) => (
                <label
                  key={key}
                  className="flex min-w-0 items-center gap-2 text-xs text-muted-foreground sm:block sm:space-y-1"
                >
                  <span className="block w-14 shrink-0 sm:w-auto">{t(nameKey)}</span>
                  <Input
                    className={settingsControlClassName(
                      "min-w-0 flex-1 text-foreground sm:w-20 sm:flex-none",
                    )}
                    data-testid={`metric-label-${key}`}
                    data-settings-dirty={Boolean(props.isLabelsDirty)}
                    maxLength={METRIC_LABEL_MAX_LENGTH}
                    value={props.labels[key]}
                    onChange={(event) =>
                      props.onLabelsChange({ ...props.labels, [key]: event.target.value })
                    }
                  />
                </label>
              ))}
            </div>
          }
        />
      ) : null}
    </div>
  );
}

function MetricsSamplerControls({ sampler }: { sampler: SamplerControlsProps }) {
  const { t } = useTranslation();
  const { settings, savedSettings, loaded, onToggleMetric, onChangeSettings } = sampler;
  return (
    <>
      <SettingsRow
        label={t("settings:metrics")}
        isDirty={settings.metrics.join(",") !== savedSettings.metrics.join(",")}
        control={
          <div className="flex flex-wrap gap-x-4 gap-y-1">
            {METRIC_OPTIONS.map((metric) => {
              const checked = settings.metrics.includes(metric.id);
              const dirty = checked !== savedSettings.metrics.includes(metric.id);
              return (
                <label
                  key={metric.id}
                  className="flex min-h-8 cursor-pointer items-center gap-2 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
                >
                  <Checkbox
                    checked={checked}
                    data-settings-dirty={dirty}
                    disabled={!loaded}
                    onCheckedChange={(next) => onToggleMetric(metric.id, next === true)}
                  />
                  <span>{t(metric.labelKey)}</span>
                </label>
              );
            })}
          </div>
        }
      />
      <SettingsRow
        label={t("settings:frequencySeconds")}
        controlId="metrics-interval"
        isDirty={settings.interval_seconds !== savedSettings.interval_seconds}
        control={
          <div className="flex items-center gap-2 text-sm">
            <Input
              id="metrics-interval"
              type="number"
              inputMode="numeric"
              min={1}
              max={300}
              value={settings.interval_seconds}
              data-settings-dirty={settings.interval_seconds !== savedSettings.interval_seconds}
              disabled={!loaded}
              className={settingsControlClassName("w-20")}
              onChange={(event) =>
                onChangeSettings({
                  ...settings,
                  interval_seconds: clampInterval(event.target.value),
                })
              }
            />
            <span className="text-muted-foreground">{t("settings:resourceSeconds")}</span>
          </div>
        }
      />
      <SettingsRow
        label={t("settings:diskPath")}
        controlId="metrics-disk-path"
        isDirty={settings.backend_disk_path !== savedSettings.backend_disk_path}
        control={
          <Input
            id="metrics-disk-path"
            value={settings.backend_disk_path}
            data-settings-dirty={settings.backend_disk_path !== savedSettings.backend_disk_path}
            disabled={!loaded}
            className={settingsControlClassName("w-full md:w-40")}
            onChange={(event) =>
              onChangeSettings({ ...settings, backend_disk_path: event.target.value })
            }
          />
        }
      />
      <SwitchRow
        id="collect-execution-metrics"
        label={t("settings:collectExecutionEnvironmentMetrics")}
        description={t("settings:makesAgentctlValuesAvailableToPlugins")}
        checked={settings.collect_execution}
        isDirty={settings.collect_execution !== savedSettings.collect_execution}
        disabled={!loaded}
        focusTarget
        onCheckedChange={(checked) => onChangeSettings({ ...settings, collect_execution: checked })}
      />
    </>
  );
}

function AdvancedSection(props: DisplayPreferencesViewProps) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(true);
  const { sampler } = props;
  const samplerDirty =
    sampler.settings.metrics.join(",") !== sampler.savedSettings.metrics.join(",") ||
    sampler.settings.interval_seconds !== sampler.savedSettings.interval_seconds ||
    sampler.settings.backend_disk_path !== sampler.savedSettings.backend_disk_path ||
    sampler.settings.collect_execution !== sampler.savedSettings.collect_execution;
  return (
    <Collapsible open={open} onOpenChange={setOpen} className="min-w-0">
      <CollapsibleTrigger asChild>
        <button
          type="button"
          data-testid="resource-metrics-advanced-toggle"
          className="flex min-h-11 w-full cursor-pointer items-center gap-2 rounded-md text-left text-sm font-semibold outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <IconChevronRight
            aria-hidden="true"
            className={cn("size-4 shrink-0 transition-transform", open && "rotate-90")}
          />
          {t("settings:resourceAdvanced")}
        </button>
      </CollapsibleTrigger>
      <CollapsibleContent className="space-y-4 pt-2">
        <SettingsCard className="min-w-0 w-full overflow-hidden py-0">
          <div className="divide-y divide-border/70 px-4 py-1">
            <SwitchRow
              id="collect-all-sessions"
              label={t("settings:resourceCollectAllSessions")}
              description={t("settings:resourceCollectAllSessionsNote")}
              checked={props.collectAllSessions}
              isDirty={Boolean(props.isCollectAllSessionsDirty)}
              onCheckedChange={props.onCollectAllSessionsChange}
            />
          </div>
        </SettingsCard>
        <div className="space-y-2">
          <h5 className="text-xs font-medium text-muted-foreground">
            {t("settings:resourceSamplingNote")}
          </h5>
          <SettingsCard isDirty={samplerDirty} className="min-w-0 w-full overflow-hidden py-0">
            <div className="divide-y divide-border/70 px-4 py-1">
              <MetricsSamplerControls sampler={sampler} />
            </div>
          </SettingsCard>
        </div>
      </CollapsibleContent>
    </Collapsible>
  );
}

function BehaviourSection(props: DisplayPreferencesViewProps) {
  const { t } = useTranslation();
  const triggerDirty = Boolean(props.isSessionDetailsTriggerDirty);
  return (
    <section className="space-y-2">
      <h4 className="text-sm font-semibold">{t("settings:resourceBehaviour")}</h4>
      <SettingsCard className="min-w-0 w-full overflow-hidden py-0">
        <div className="divide-y divide-border/70 px-4 py-1">
          <SettingsRow
            label={t("settings:resourceShowSessionMeters")}
            isDirty={Boolean(props.isSessionVisibilityDirty)}
            control={
              <SegmentedRadio
                label={t("settings:resourceShowSessionMeters")}
                value={props.sessionVisibility}
                options={SESSION_VISIBILITY_OPTIONS}
                onChange={props.onSessionVisibilityChange}
                isDirty={Boolean(props.isSessionVisibilityDirty)}
                testId="session-resource-visibility"
              />
            }
          />
          <SwitchRow
            id="session-details-trigger"
            label={t("settings:resourceOpenDetails")}
            description={t("settings:resourceOpenDetailsNote")}
            checked={props.sessionDetailsTrigger === "hover"}
            isDirty={triggerDirty}
            onCheckedChange={(checked) =>
              props.onSessionDetailsTriggerChange(checked ? "hover" : "click")
            }
          />
          <SwitchRow
            id="show-system-metrics"
            label={t("settings:showHostMetricsInStatusBar")}
            description={t("settings:showsKandevHostValuesOnlyCollection")}
            checked={props.showInTopbar}
            isDirty={Boolean(props.isShowInTopbarDirty)}
            onCheckedChange={props.onShowInTopbarChange}
          />
        </div>
      </SettingsCard>
    </section>
  );
}

export function DisplayPreferences(props: DisplayPreferencesViewProps) {
  const { t } = useTranslation();
  return (
    <div className="min-w-0 space-y-5">
      <section className="space-y-2">
        <h4 className="text-sm font-semibold">{t("settings:resourceMetersLook")}</h4>
        <SettingsCard className="min-w-0 w-full overflow-hidden py-0">
          <MeterPresetList {...props} />
        </SettingsCard>
      </section>
      <BehaviourSection {...props} />
      <AdvancedSection {...props} />
    </div>
  );
}

function clampInterval(raw: string) {
  return Math.min(300, Math.max(1, Number(raw) || 5));
}
