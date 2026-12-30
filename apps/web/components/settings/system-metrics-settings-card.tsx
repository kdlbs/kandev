"use client";

import { useEffect, useState } from "react";
import { Checkbox } from "@kandev/ui/checkbox";
import { Input } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Switch } from "@kandev/ui/switch";
import { fetchSystemMetricsSettings, updateSystemMetricsSettings } from "@/lib/api";
import type { SessionResourceVisibility } from "@/lib/types/session-resources";
import type {
  SystemMetricId,
  SystemMetricLabels,
  SystemMetricsGlobalSettings,
} from "@/lib/types/system";
import { useSettingsSaveContributor } from "./settings-save-provider";
import { useSettingsTargetRegistration } from "./settings-target-provider";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import { METRIC_LABEL_MAX_LENGTH } from "@/lib/system-metric-labels";
import { useTranslation } from "react-i18next";

const METRIC_OPTIONS: Array<{ id: SystemMetricId; labelKey: string }> = [
  { id: "cpu_percent", labelKey: "settings:cpu" },
  { id: "memory_percent", labelKey: "settings:memory" },
  { id: "disk_percent", labelKey: "settings:disk" },
  { id: "cpu_temp", labelKey: "settings:cpuTemp" },
  { id: "io_load", labelKey: "settings:systemLoad1Min" },
];

const DEFAULT_METRICS_SETTINGS: SystemMetricsGlobalSettings = {
  metrics: ["cpu_percent", "memory_percent", "disk_percent"],
  interval_seconds: 5,
  backend_disk_path: "/",
  collect_execution: false,
};

type DisplayPreferencesProps = {
  showInTopbar: boolean;
  isShowInTopbarDirty?: boolean;
  onShowInTopbarChange: (checked: boolean) => void;
  simplified: boolean;
  isSimplifiedDirty?: boolean;
  onSimplifiedChange: (checked: boolean) => void;
  sessionVisibility: SessionResourceVisibility;
  isSessionVisibilityDirty?: boolean;
  onSessionVisibilityChange: (value: SessionResourceVisibility) => void;
  labels: SystemMetricLabels;
  isLabelsDirty?: boolean;
  onLabelsChange: (labels: SystemMetricLabels) => void;
};

function DisplayPreferences(props: DisplayPreferencesProps) {
  const { t } = useTranslation();
  return (
    <>
      <MetricLabelInputs
        labels={props.labels}
        isDirty={Boolean(props.isLabelsDirty)}
        onChange={props.onLabelsChange}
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
      {props.showInTopbar && (
        <SimplifiedMetricsToggle
          checked={props.simplified}
          isDirty={Boolean(props.isSimplifiedDirty)}
          onCheckedChange={props.onSimplifiedChange}
        />
      )}
    </>
  );
}

export function SystemMetricsSettingsCard(props: DisplayPreferencesProps) {
  const { isShowInTopbarDirty, isSimplifiedDirty, isSessionVisibilityDirty, isLabelsDirty } = props;
  const { t } = useTranslation();
  const registerTarget = useSettingsTargetRegistration(GENERAL_SETTINGS_TARGETS.resourceMetrics);
  const [settings, setSettings] = useState<SystemMetricsGlobalSettings>(DEFAULT_METRICS_SETTINGS);
  const [savedSettings, setSavedSettings] =
    useState<SystemMetricsGlobalSettings>(DEFAULT_METRICS_SETTINGS);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    let cancelled = false;
    fetchSystemMetricsSettings()
      .then((res) => {
        if (!cancelled) {
          setSettings(res.settings);
          setSavedSettings(res.settings);
          setLoaded(true);
        }
      })
      .catch(() => {
        if (!cancelled) setLoaded(false);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const revision = JSON.stringify(settings);
  const isDirty = loaded && revision !== JSON.stringify(savedSettings);
  useSettingsSaveContributor({
    id: "general-appearance-metrics",
    order: 20,
    revision,
    isDirty,
    save: async () => {
      const submitted = settings;
      const response = await updateSystemMetricsSettings(submitted);
      setSavedSettings(response.settings);
      setSettings((current) => (current === submitted ? response.settings : current));
    },
    discard: () => setSettings(savedSettings),
  });

  const toggleMetric = (metric: SystemMetricId, checked: boolean) => {
    const nextMetrics = checked
      ? Array.from(new Set([...settings.metrics, metric]))
      : settings.metrics.filter((id) => id !== metric);
    if (nextMetrics.length > 0) setSettings({ ...settings, metrics: nextMetrics });
  };

  return (
    <div
      ref={registerTarget}
      className="space-y-5 py-3"
      data-testid="system-metrics-settings-card"
      data-settings-dirty={[
        isDirty,
        isShowInTopbarDirty,
        isSimplifiedDirty,
        isSessionVisibilityDirty,
        isLabelsDirty,
      ].some(Boolean)}
    >
      <DisplayPreferences {...props} />
      <GroupTitle
        title={t("settings:resourceSampling")}
        note={t("settings:resourceSamplingNote")}
        divided
      />
      <MetricsSamplerControls
        settings={settings}
        savedSettings={savedSettings}
        isSaving={!loaded}
        onToggleMetric={toggleMetric}
        onChangeSettings={setSettings}
        onDraftSettings={setSettings}
      />
      <ExecutionMetricsToggle
        checked={settings.collect_execution}
        isDirty={settings.collect_execution !== savedSettings.collect_execution}
        disabled={!loaded}
        onCheckedChange={(checked) => setSettings({ ...settings, collect_execution: checked })}
      />
    </div>
  );
}

const SESSION_VISIBILITY_OPTIONS: Array<{ value: SessionResourceVisibility; labelKey: string }> = [
  { value: "active", labelKey: "settings:sessionResourcesWhenActive" },
  { value: "always", labelKey: "settings:sessionResourcesAlways" },
  { value: "off", labelKey: "settings:sessionResourcesOff" },
];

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
    <div className="flex flex-wrap items-center justify-between gap-4">
      <div className="space-y-1">
        <Label htmlFor="session-resource-visibility">{t("settings:sessionResources")}</Label>
        <p className="text-xs text-muted-foreground">{t("settings:sessionResourcesDescription")}</p>
      </div>
      <Select
        value={value}
        onValueChange={(next) => onValueChange(next as SessionResourceVisibility)}
      >
        <SelectTrigger
          id="session-resource-visibility"
          className="w-44 cursor-pointer"
          data-settings-dirty={isDirty}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {SESSION_VISIBILITY_OPTIONS.map((option) => (
            <SelectItem key={option.value} value={option.value} className="cursor-pointer">
              {t(option.labelKey)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

function SimplifiedMetricsToggle({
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
    <div className="flex items-center justify-between gap-4">
      <div className="space-y-1">
        <Label htmlFor="simplified-system-metrics">{t("settings:simplifiedMetrics")}</Label>
        <p className="text-xs text-muted-foreground">
          {t("settings:removesTheHostMarkerAndProgress")}
        </p>
      </div>
      <Switch
        id="simplified-system-metrics"
        checked={checked}
        data-settings-dirty={isDirty}
        onCheckedChange={onCheckedChange}
      />
    </div>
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
    <div className="flex items-center justify-between gap-4">
      <div className="space-y-1">
        <Label htmlFor="show-system-metrics">{t("settings:showHostMetricsInStatusBar")}</Label>
        <p className="text-xs text-muted-foreground">
          {t("settings:showsKandevHostValuesOnlyCollection")}
        </p>
      </div>
      <Switch
        id="show-system-metrics"
        checked={checked}
        data-settings-dirty={isDirty}
        onCheckedChange={onCheckedChange}
      />
    </div>
  );
}

function MetricsSamplerControls({
  settings,
  savedSettings,
  isSaving,
  onToggleMetric,
  onChangeSettings,
  onDraftSettings,
}: {
  settings: SystemMetricsGlobalSettings;
  savedSettings: SystemMetricsGlobalSettings;
  isSaving: boolean;
  onToggleMetric: (metric: SystemMetricId, checked: boolean) => void;
  onChangeSettings: (settings: SystemMetricsGlobalSettings) => void;
  onDraftSettings: (settings: SystemMetricsGlobalSettings) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid gap-4 md:grid-cols-[1fr_180px_180px]">
      <MetricCheckboxes
        settings={settings}
        savedSettings={savedSettings}
        isSaving={isSaving}
        onToggleMetric={onToggleMetric}
      />
      <div className="space-y-2">
        <Label htmlFor="metrics-interval">{t("settings:frequencySeconds")}</Label>
        <Input
          id="metrics-interval"
          type="number"
          min={1}
          max={300}
          value={settings.interval_seconds}
          data-settings-dirty={settings.interval_seconds !== savedSettings.interval_seconds}
          disabled={isSaving}
          onChange={(event) =>
            onChangeSettings({ ...settings, interval_seconds: clampInterval(event.target.value) })
          }
        />
      </div>
      <div className="space-y-2">
        <Label htmlFor="metrics-disk-path">{t("settings:diskPath")}</Label>
        <Input
          id="metrics-disk-path"
          value={settings.backend_disk_path}
          data-settings-dirty={settings.backend_disk_path !== savedSettings.backend_disk_path}
          disabled={isSaving}
          onChange={(event) =>
            onDraftSettings({ ...settings, backend_disk_path: event.target.value })
          }
          onBlur={() => onChangeSettings(settings)}
        />
      </div>
    </div>
  );
}

function MetricCheckboxes({
  settings,
  savedSettings,
  isSaving,
  onToggleMetric,
}: {
  settings: SystemMetricsGlobalSettings;
  savedSettings: SystemMetricsGlobalSettings;
  isSaving: boolean;
  onToggleMetric: (metric: SystemMetricId, checked: boolean) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-2">
      <Label>{t("settings:metrics")}</Label>
      <div className="grid gap-2 sm:grid-cols-3">
        {METRIC_OPTIONS.map((metric) => (
          <label key={metric.id} className="flex items-center gap-2 text-sm">
            <Checkbox
              checked={settings.metrics.includes(metric.id)}
              data-settings-dirty={
                settings.metrics.includes(metric.id) !== savedSettings.metrics.includes(metric.id)
              }
              disabled={isSaving}
              onCheckedChange={(checked) => onToggleMetric(metric.id, checked === true)}
            />
            <span>{t(metric.labelKey)}</span>
          </label>
        ))}
      </div>
    </div>
  );
}

function ExecutionMetricsToggle({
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
    <div className="flex items-center justify-between gap-4">
      <div className="space-y-1">
        <Label htmlFor="collect-execution-metrics">
          {t("settings:collectExecutionEnvironmentMetrics")}
        </Label>
        <p className="text-xs text-muted-foreground">
          {t("settings:makesAgentctlValuesAvailableToPlugins")}
        </p>
      </div>
      <Switch
        id="collect-execution-metrics"
        checked={checked}
        data-settings-dirty={isDirty}
        disabled={disabled}
        onCheckedChange={onCheckedChange}
      />
    </div>
  );
}

const LABEL_FIELDS = [
  ["cpu", "settings:resourceLabelCpu"],
  ["memory", "settings:resourceLabelMemory"],
  ["disk", "settings:resourceLabelDisk"],
] as const;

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
    <div className="flex flex-wrap items-center justify-between gap-4">
      <GroupTitle title={t("settings:resourceLabels")} note={t("settings:resourceLabelsNote")} />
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
    </div>
  );
}

function GroupTitle({ title, note, divided }: { title: string; note: string; divided?: boolean }) {
  return (
    <div className={divided ? "border-t pt-5" : undefined}>
      <h4 className="text-sm font-semibold">{title}</h4>
      <p className="text-xs text-muted-foreground">{note}</p>
    </div>
  );
}

function clampInterval(raw: string) {
  return Math.min(300, Math.max(1, Number(raw) || 5));
}
