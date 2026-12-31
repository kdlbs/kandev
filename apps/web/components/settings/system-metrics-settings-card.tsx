"use client";

import { useEffect, useState } from "react";
import { fetchSystemMetricsSettings, updateSystemMetricsSettings } from "@/lib/api";
import type { SystemMetricId, SystemMetricsGlobalSettings } from "@/lib/types/system";
import { useSettingsSaveContributor } from "./settings-save-provider";
import { useSettingsTargetRegistration } from "./settings-target-provider";
import { GENERAL_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/preferences";
import { DisplayPreferences, type DisplayPreferencesProps } from "./system-metrics-settings-rows";

const DEFAULT_METRICS_SETTINGS: SystemMetricsGlobalSettings = {
  metrics: ["cpu_percent", "memory_percent", "disk_percent"],
  interval_seconds: 5,
  backend_disk_path: "/",
  collect_execution: false,
};

export function SystemMetricsSettingsCard(props: DisplayPreferencesProps) {
  const {
    isShowInTopbarDirty,
    isIndicatorDirty,
    isRingsDirty,
    isValuesDirty,
    isSessionDetailsTriggerDirty,
    isCollectAllSessionsDirty,
    isSessionVisibilityDirty,
    isLabelsDirty,
  } = props;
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
      className="min-w-0"
      data-testid="system-metrics-settings-card"
      data-settings-dirty={[
        isDirty,
        isShowInTopbarDirty,
        isIndicatorDirty,
        isRingsDirty,
        isValuesDirty,
        isSessionDetailsTriggerDirty,
        isCollectAllSessionsDirty,
        isSessionVisibilityDirty,
        isLabelsDirty,
      ].some(Boolean)}
    >
      <DisplayPreferences
        {...props}
        sampler={{
          settings,
          savedSettings,
          loaded,
          onToggleMetric: toggleMetric,
          onChangeSettings: setSettings,
        }}
      />
    </div>
  );
}
