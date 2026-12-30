"use client";

import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Switch } from "@kandev/ui/switch";
import type { SessionResourceVisibility } from "@/lib/types/session-resources";
import type {
  SessionDetailsTrigger,
  SystemMetricIndicator,
  SystemMetricLabels,
} from "@/lib/types/system";
import { METRIC_LABEL_MAX_LENGTH } from "@/lib/system-metric-labels";
import { useTranslation } from "react-i18next";
import { SettingsRow } from "./settings-group";
import { SystemMetricsPreview } from "./system-metrics-preview";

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

const SESSION_VISIBILITY_OPTIONS: Array<{ value: SessionResourceVisibility; labelKey: string }> = [
  { value: "active", labelKey: "settings:sessionResourcesWhenActive" },
  { value: "always", labelKey: "settings:sessionResourcesAlways" },
  { value: "off", labelKey: "settings:sessionResourcesOff" },
];

const INDICATOR_OPTIONS: Array<{ value: SystemMetricIndicator; labelKey: string }> = [
  { value: "labels", labelKey: "settings:resourceIndicatorLabels" },
  { value: "icons", labelKey: "settings:resourceIndicatorIcons" },
  { value: "none", labelKey: "settings:resourceIndicatorNone" },
];

const DETAILS_TRIGGER_OPTIONS: Array<{ value: SessionDetailsTrigger; labelKey: string }> = [
  { value: "click", labelKey: "settings:resourceOpenDetailsClick" },
  { value: "hover", labelKey: "settings:resourceOpenDetailsHover" },
];

const LABEL_FIELDS = [
  ["cpu", "settings:resourceLabelCpu"],
  ["memory", "settings:resourceLabelMemory"],
  ["disk", "settings:resourceLabelDisk"],
] as const;

function SelectRow<T extends string>({
  id,
  label,
  description,
  value,
  options,
  isDirty,
  onValueChange,
}: {
  id: string;
  label: string;
  description: string;
  value: T;
  options: Array<{ value: T; labelKey: string }>;
  isDirty: boolean;
  onValueChange: (value: T) => void;
}) {
  const { t } = useTranslation();
  const descriptionId = `${id}-description`;
  return (
    <SettingsRow
      isDirty={isDirty}
      label={label}
      description={description}
      descriptionId={descriptionId}
      controlId={id}
      control={
        <Select value={value} onValueChange={(next) => onValueChange(next as T)}>
          <SelectTrigger
            id={id}
            aria-describedby={descriptionId}
            className="w-44 cursor-pointer"
            data-settings-dirty={isDirty}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {options.map((option) => (
              <SelectItem key={option.value} value={option.value} className="cursor-pointer">
                {t(option.labelKey)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      }
    />
  );
}

function SessionVisibilitySelect({
  value,
  isDirty,
  onValueChange,
}: {
  value: SessionResourceVisibility;
  isDirty: boolean;
  onValueChange: (value: SessionResourceVisibility) => void;
}) {
  const { t } = useTranslation();
  return (
    <SelectRow
      id="session-resource-visibility"
      label={t("settings:sessionResources")}
      description={t("settings:sessionResourcesDescription")}
      value={value}
      options={SESSION_VISIBILITY_OPTIONS}
      isDirty={isDirty}
      onValueChange={onValueChange}
    />
  );
}

function IndicatorSelect({
  value,
  isDirty,
  onValueChange,
}: {
  value: SystemMetricIndicator;
  isDirty: boolean;
  onValueChange: (value: SystemMetricIndicator) => void;
}) {
  const { t } = useTranslation();
  return (
    <SelectRow
      id="system-metric-indicator"
      label={t("settings:resourceIndicator")}
      description={t("settings:resourceIndicatorNote")}
      value={value}
      options={INDICATOR_OPTIONS}
      isDirty={isDirty}
      onValueChange={onValueChange}
    />
  );
}

function SessionDetailsTriggerSelect({
  value,
  isDirty,
  onValueChange,
}: {
  value: SessionDetailsTrigger;
  isDirty: boolean;
  onValueChange: (value: SessionDetailsTrigger) => void;
}) {
  const { t } = useTranslation();
  return (
    <SelectRow
      id="session-details-trigger"
      label={t("settings:resourceOpenDetails")}
      description={t("settings:resourceOpenDetailsNote")}
      value={value}
      options={DETAILS_TRIGGER_OPTIONS}
      isDirty={isDirty}
      onValueChange={onValueChange}
    />
  );
}

function SwitchRow({
  id,
  label,
  description,
  checked,
  isDirty,
  disabled,
  onCheckedChange,
}: {
  id: string;
  label: string;
  description: string;
  checked: boolean;
  isDirty: boolean;
  disabled?: boolean;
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
          onCheckedChange={onCheckedChange}
        />
      }
    />
  );
}

function RingsToggle({
  checked,
  isDirty,
  onCheckedChange,
}: {
  checked: boolean;
  isDirty: boolean;
  onCheckedChange: (checked: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <SwitchRow
      id="system-metric-rings"
      label={t("settings:resourceRings")}
      description={t("settings:resourceRingsNote")}
      checked={checked}
      isDirty={isDirty}
      onCheckedChange={onCheckedChange}
    />
  );
}

function CollectAllSessionsToggle({
  checked,
  isDirty,
  onCheckedChange,
}: {
  checked: boolean;
  isDirty: boolean;
  onCheckedChange: (checked: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <SwitchRow
      id="collect-all-sessions"
      label={t("settings:resourceCollectAllSessions")}
      description={t("settings:resourceCollectAllSessionsNote")}
      checked={checked}
      isDirty={isDirty}
      onCheckedChange={onCheckedChange}
    />
  );
}

function MetricsDisplayToggle({
  checked,
  isDirty,
  onCheckedChange,
}: {
  checked: boolean;
  isDirty: boolean;
  onCheckedChange: (checked: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <SwitchRow
      id="show-system-metrics"
      label={t("settings:showHostMetricsInStatusBar")}
      description={t("settings:showsKandevHostValuesOnlyCollection")}
      checked={checked}
      isDirty={isDirty}
      onCheckedChange={onCheckedChange}
    />
  );
}

export function ExecutionMetricsToggle({
  checked,
  isDirty,
  disabled,
  onCheckedChange,
}: {
  checked: boolean;
  isDirty: boolean;
  disabled: boolean;
  onCheckedChange: (checked: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <SwitchRow
      id="collect-execution-metrics"
      label={t("settings:collectExecutionEnvironmentMetrics")}
      description={t("settings:makesAgentctlValuesAvailableToPlugins")}
      checked={checked}
      isDirty={isDirty}
      disabled={disabled}
      onCheckedChange={onCheckedChange}
    />
  );
}

function MetricLabelInputs({
  labels,
  isDirty,
  onChange,
}: {
  labels: SystemMetricLabels;
  isDirty: boolean;
  onChange: (labels: SystemMetricLabels) => void;
}) {
  const { t } = useTranslation();
  return (
    <SettingsRow
      isDirty={isDirty}
      label={t("settings:resourceLabels")}
      description={t("settings:resourceLabelsNote")}
      control={
        <div className="flex gap-3">
          {LABEL_FIELDS.map(([key, nameKey]) => (
            <label key={key} className="space-y-1 text-xs text-muted-foreground">
              <span className="block">{t(nameKey)}</span>
              <Input
                className="w-20 text-foreground"
                data-testid={`metric-label-${key}`}
                data-settings-dirty={isDirty}
                maxLength={METRIC_LABEL_MAX_LENGTH}
                value={labels[key]}
                onChange={(event) => onChange({ ...labels, [key]: event.target.value })}
              />
            </label>
          ))}
        </div>
      }
    />
  );
}

export function GroupTitle({
  title,
  note,
  divided,
}: {
  title: string;
  note: string;
  divided?: boolean;
}) {
  return (
    <div className={divided ? "border-t pt-5" : undefined}>
      <h4 className="text-sm font-semibold">{title}</h4>
      <p className="text-xs text-muted-foreground">{note}</p>
    </div>
  );
}

export function DisplayPreferences(props: DisplayPreferencesProps) {
  const { t } = useTranslation();
  return (
    <>
      <SettingsRow
        label={t("settings:resourcePreview")}
        control={
          <SystemMetricsPreview
            indicator={props.indicator}
            rings={props.rings}
            sessionDetailsTrigger={props.sessionDetailsTrigger}
            labels={props.labels}
          />
        }
        controlWrapperClassName="md:max-w-none md:flex-1"
      />
      <IndicatorSelect
        value={props.indicator}
        isDirty={Boolean(props.isIndicatorDirty)}
        onValueChange={props.onIndicatorChange}
      />
      {props.indicator === "labels" && (
        <MetricLabelInputs
          labels={props.labels}
          isDirty={Boolean(props.isLabelsDirty)}
          onChange={props.onLabelsChange}
        />
      )}
      <RingsToggle
        checked={props.rings}
        isDirty={Boolean(props.isRingsDirty)}
        onCheckedChange={props.onRingsChange}
      />
      <SessionDetailsTriggerSelect
        value={props.sessionDetailsTrigger}
        isDirty={Boolean(props.isSessionDetailsTriggerDirty)}
        onValueChange={props.onSessionDetailsTriggerChange}
      />
      <CollectAllSessionsToggle
        checked={props.collectAllSessions}
        isDirty={Boolean(props.isCollectAllSessionsDirty)}
        onCheckedChange={props.onCollectAllSessionsChange}
      />
      <GroupTitle
        divided
        title={t("settings:resourceThisSession")}
        note={t("settings:resourceThisSessionNote")}
      />
      <SessionVisibilitySelect
        value={props.sessionVisibility}
        isDirty={Boolean(props.isSessionVisibilityDirty)}
        onValueChange={props.onSessionVisibilityChange}
      />
      <GroupTitle
        title={t("settings:resourceMachine")}
        note={t("settings:resourceMachineNote")}
        divided
      />
      <MetricsDisplayToggle
        checked={props.showInTopbar}
        isDirty={Boolean(props.isShowInTopbarDirty)}
        onCheckedChange={props.onShowInTopbarChange}
      />
    </>
  );
}
