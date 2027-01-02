"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Alert, AlertDescription } from "@kandev/ui/alert";
import { CardContent } from "@kandev/ui/card";
import { Input } from "@kandev/ui/input";
import { Spinner } from "@kandev/ui/spinner";
import { Switch } from "@kandev/ui/switch";
import { IconAlertCircle } from "@tabler/icons-react";
import { SettingsCard } from "@/components/settings/settings-card";
import { SettingsCardHeader } from "@/components/settings/settings-card-header";
import { settingsControlClassName } from "@/components/settings/settings-control";
import {
  SettingsFieldDescription,
  SettingsFieldLabel,
} from "@/components/settings/settings-typography";
import { useSettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { useIsAdmin } from "@/hooks/domains/auth/use-is-admin";
import { useRetentionSettings } from "@/hooks/domains/system/use-retention-settings";
import { SYSTEM_SETTINGS_TARGETS } from "@/lib/settings-discovery/catalog/system";
import { emitSettingsTargetRequest } from "@/lib/settings-discovery/target";
import type { RetentionSettings } from "@/lib/types/system";
import { StorageSettingHelp } from "./storage/storage-setting-help";
import { RetentionStatusCard } from "./retention-status-card";

type Translate = ReturnType<typeof useTranslation>["t"];

function getRetentionInvalidFieldMessage(t: Translate): string {
  return t("system:retentionInvalidField");
}

function serialize(settings: RetentionSettings | null): string {
  return settings ? JSON.stringify(settings) : "loading";
}

type RetentionFieldId =
  | "retention-sweep-interval"
  | "retention-batch-limit"
  | "retention-routine-runs-window-days"
  | "retention-routine-runs-floor-per-owner"
  | "retention-runs-window-days"
  | "retention-runs-floor-per-owner"
  | "retention-routine-runs-warn-rows"
  | "retention-runs-warn-rows"
  | "retention-run-events-warn-rows";

function settingsInvalidFields(invalidFields: ReadonlySet<RetentionFieldId>, t: Translate) {
  const message = getRetentionInvalidFieldMessage(t);
  return [...invalidFields].map((elementId) => ({
    elementId,
    message,
  }));
}

function isOutsideRange(value: number, min: number, max?: number): boolean {
  return !Number.isFinite(value) || value < min || (max !== undefined && value > max);
}

function invalidRetentionFields(settings: RetentionSettings): Set<RetentionFieldId> {
  const invalid = new Set<RetentionFieldId>();
  const addIfInvalid = (field: RetentionFieldId, value: number, min: number, max?: number) => {
    if (isOutsideRange(value, min, max)) invalid.add(field);
  };

  addIfInvalid("retention-routine-runs-window-days", settings.routine_runs.window_days, 1, 3650);
  addIfInvalid(
    "retention-routine-runs-floor-per-owner",
    settings.routine_runs.floor_per_owner,
    0,
    10000,
  );
  addIfInvalid("retention-runs-window-days", settings.runs.window_days, 1, 3650);
  addIfInvalid("retention-runs-floor-per-owner", settings.runs.floor_per_owner, 0, 10000);
  addIfInvalid("retention-sweep-interval", settings.sweep_interval_hours, 1, 168);
  addIfInvalid("retention-batch-limit", settings.batch_limit, 100, 100000);
  addIfInvalid("retention-routine-runs-warn-rows", settings.routine_runs.warn_rows, 0);
  addIfInvalid("retention-runs-warn-rows", settings.runs.warn_rows, 0);
  addIfInvalid("retention-run-events-warn-rows", settings.run_events.warn_rows, 0);
  return invalid;
}

function NumberField({
  label,
  help,
  value,
  min,
  max,
  disabled,
  invalid,
  invalidMessage,
  onChange,
  testId,
}: {
  label: string;
  help: string;
  value: number;
  min: number;
  max?: number;
  disabled?: boolean;
  invalid?: boolean;
  invalidMessage?: string;
  onChange: (value: number) => void;
  testId: string;
}) {
  return (
    <div className="min-w-0 space-y-1">
      <div className="flex items-center gap-1">
        <SettingsFieldLabel htmlFor={testId}>{label}</SettingsFieldLabel>
        <StorageSettingHelp label={label}>{help}</StorageSettingHelp>
      </div>
      <Input
        id={testId}
        type="number"
        min={min}
        max={max}
        disabled={disabled}
        value={value}
        onChange={(event) => onChange(Number(event.target.value))}
        className={settingsControlClassName()}
        aria-invalid={invalid || undefined}
        aria-describedby={invalid ? `${testId}-error` : undefined}
        data-testid={testId}
      />
      {invalid && (
        <p
          id={`${testId}-error`}
          className="text-xs text-destructive"
          data-testid={`${testId}-error`}
        >
          {invalidMessage}
        </p>
      )}
    </div>
  );
}

function useRetentionDraft(remote: ReturnType<typeof useRetentionSettings>, isAdmin: boolean) {
  const { t } = useTranslation();
  const [draft, setDraft] = useState<RetentionSettings | null>(null);
  const previousSaved = useRef<RetentionSettings | null>(null);
  const saved = remote.status?.settings ?? null;
  const invalidFields = draft ? invalidRetentionFields(draft) : new Set<RetentionFieldId>();

  useEffect(() => {
    if (!saved) return;
    setDraft((current) => {
      const previous = previousSaved.current;
      if (!current || !previous || serialize(current) === serialize(previous)) return saved;
      return current;
    });
    previousSaved.current = saved;
  }, [saved]);

  const isDirty = Boolean(draft && saved && serialize(draft) !== serialize(saved));
  const canEdit = isAdmin && !remote.isLoading && Boolean(saved);
  const canSave = canEdit && invalidFields.size === 0;
  let invalidReason: string | undefined;
  if (!isAdmin) {
    invalidReason = t("system:retentionAdminOnly");
  } else if (invalidFields.size > 0) {
    invalidReason = t("system:retentionInvalidFields");
  }

  useSettingsSaveContributor({
    id: "system:retention",
    order: 25,
    revision: serialize(draft),
    isDirty,
    canSave,
    invalidReason,
    invalidFields: settingsInvalidFields(invalidFields, t),
    onInvalid: () => emitSettingsTargetRequest(SYSTEM_SETTINGS_TARGETS.retention),
    save: async () => {
      if (!draft) return;
      if (invalidFields.size > 0) throw new Error(t("system:retentionInvalidFields"));
      const saved = await remote.save(draft);
      setDraft((current) => (serialize(current) === serialize(draft) ? saved : current));
    },
    discard: () => {
      if (saved) setDraft(saved);
    },
  });

  return { draft, setDraft, saved, canEdit, canSave, invalidFields };
}

function RetentionEnabledRow({
  settings,
  disabled,
  onChange,
}: {
  settings: RetentionSettings;
  disabled: boolean;
  onChange: (settings: RetentionSettings) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex min-h-11 items-center justify-between gap-4 border-b py-3">
      <div className="min-w-0 space-y-0.5">
        <SettingsFieldLabel htmlFor="retention-enabled">
          {t("system:retentionEnabledLabel")}
        </SettingsFieldLabel>
        <SettingsFieldDescription>
          {t("system:retentionEnabledDescription")}
        </SettingsFieldDescription>
      </div>
      <Switch
        id="retention-enabled"
        checked={settings.enabled}
        disabled={disabled}
        onCheckedChange={(enabled) => onChange({ ...settings, enabled })}
        data-testid="retention-enabled"
        className="shrink-0 cursor-pointer"
      />
    </div>
  );
}

function RetentionScheduleFields({
  settings,
  disabled,
  invalidFields,
  onChange,
}: {
  settings: RetentionSettings;
  disabled: boolean;
  invalidFields: ReadonlySet<RetentionFieldId>;
  onChange: (settings: RetentionSettings) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid min-w-0 grid-cols-1 gap-3 py-3 sm:grid-cols-2">
      <NumberField
        label={t("system:retentionSweepIntervalLabel")}
        help={t("system:retentionSweepIntervalHelp")}
        value={settings.sweep_interval_hours}
        min={1}
        max={168}
        disabled={disabled}
        invalid={invalidFields.has("retention-sweep-interval")}
        invalidMessage={getRetentionInvalidFieldMessage(t)}
        onChange={(sweep_interval_hours) => onChange({ ...settings, sweep_interval_hours })}
        testId="retention-sweep-interval"
      />
      <NumberField
        label={t("system:retentionBatchLimitLabel")}
        help={t("system:retentionBatchLimitHelp")}
        value={settings.batch_limit}
        min={100}
        max={100000}
        disabled={disabled}
        invalid={invalidFields.has("retention-batch-limit")}
        invalidMessage={getRetentionInvalidFieldMessage(t)}
        onChange={(batch_limit) => onChange({ ...settings, batch_limit })}
        testId="retention-batch-limit"
      />
    </div>
  );
}

function TableSection({
  title,
  description,
  children,
}: {
  title: string;
  description: string;
  children: ReactNode;
}) {
  return (
    <div className="space-y-3 border-b py-4 last:border-b-0">
      <div>
        <p className="text-sm font-medium">{title}</p>
        <p className="text-xs text-muted-foreground">{description}</p>
      </div>
      <div className="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-2">{children}</div>
    </div>
  );
}

type WindowedTableKey = "routine_runs" | "runs";

function WindowedTableSection({
  tableKey,
  title,
  description,
  settings,
  disabled,
  invalidFields,
  onChange,
}: {
  tableKey: WindowedTableKey;
  title: string;
  description: string;
  settings: RetentionSettings;
  disabled: boolean;
  invalidFields: ReadonlySet<RetentionFieldId>;
  onChange: (settings: RetentionSettings) => void;
}) {
  const { t } = useTranslation();
  const table = settings[tableKey];
  const testPrefix = tableKey === "routine_runs" ? "retention-routine-runs" : "retention-runs";
  return (
    <TableSection title={title} description={description}>
      <NumberField
        label={t("system:retentionWindowDaysLabel")}
        help={t("system:retentionWindowDaysHelp")}
        value={table.window_days}
        min={1}
        max={3650}
        disabled={disabled}
        invalid={invalidFields.has(`${testPrefix}-window-days` as RetentionFieldId)}
        invalidMessage={getRetentionInvalidFieldMessage(t)}
        onChange={(window_days) => onChange({ ...settings, [tableKey]: { ...table, window_days } })}
        testId={`${testPrefix}-window-days`}
      />
      <NumberField
        label={t(
          tableKey === "routine_runs"
            ? "system:retentionRoutineFloorLabel"
            : "system:retentionAgentFloorLabel",
        )}
        help={t("system:retentionFloorPerOwnerHelp")}
        value={table.floor_per_owner}
        min={0}
        max={10000}
        disabled={disabled}
        invalid={invalidFields.has(`${testPrefix}-floor-per-owner` as RetentionFieldId)}
        invalidMessage={getRetentionInvalidFieldMessage(t)}
        onChange={(floor_per_owner) =>
          onChange({ ...settings, [tableKey]: { ...table, floor_per_owner } })
        }
        testId={`${testPrefix}-floor-per-owner`}
      />
    </TableSection>
  );
}

function RoutineRunsAndRunsSections({
  settings,
  disabled,
  invalidFields,
  onChange,
}: {
  settings: RetentionSettings;
  disabled: boolean;
  invalidFields: ReadonlySet<RetentionFieldId>;
  onChange: (settings: RetentionSettings) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <WindowedTableSection
        tableKey="routine_runs"
        title={t("system:retentionRoutineHistoryLabel")}
        description={t("system:retentionRoutineHistoryDescription")}
        settings={settings}
        disabled={disabled}
        invalidFields={invalidFields}
        onChange={onChange}
      />
      <WindowedTableSection
        tableKey="runs"
        title={t("system:retentionAgentRunHistoryLabel")}
        description={t("system:retentionAgentRunHistoryDescription")}
        settings={settings}
        disabled={disabled}
        invalidFields={invalidFields}
        onChange={onChange}
      />
    </>
  );
}

function WarningThresholdFields({
  settings,
  disabled,
  invalidFields,
  onChange,
}: {
  settings: RetentionSettings;
  disabled: boolean;
  invalidFields: ReadonlySet<RetentionFieldId>;
  onChange: (settings: RetentionSettings) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="space-y-3 border-t pt-3">
      <div>
        <p className="text-sm font-medium">{t("system:retentionWarningThresholdsTitle")}</p>
        <p className="text-xs text-muted-foreground">
          {t("system:retentionWarningThresholdsDescription")}
        </p>
      </div>
      <div className="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-3">
        <NumberField
          label={t("system:retentionRoutineHistoryLabel")}
          help={t("system:retentionWarnRowsHelp")}
          value={settings.routine_runs.warn_rows}
          min={0}
          disabled={disabled}
          invalid={invalidFields.has("retention-routine-runs-warn-rows")}
          invalidMessage={getRetentionInvalidFieldMessage(t)}
          onChange={(warn_rows) =>
            onChange({ ...settings, routine_runs: { ...settings.routine_runs, warn_rows } })
          }
          testId="retention-routine-runs-warn-rows"
        />
        <NumberField
          label={t("system:retentionAgentRunHistoryLabel")}
          help={t("system:retentionWarnRowsHelp")}
          value={settings.runs.warn_rows}
          min={0}
          disabled={disabled}
          invalid={invalidFields.has("retention-runs-warn-rows")}
          invalidMessage={getRetentionInvalidFieldMessage(t)}
          onChange={(warn_rows) => onChange({ ...settings, runs: { ...settings.runs, warn_rows } })}
          testId="retention-runs-warn-rows"
        />
        <NumberField
          label={t("system:retentionRunEventsLabel")}
          help={t("system:retentionRunEventsWarnRowsHelp")}
          value={settings.run_events.warn_rows}
          min={0}
          disabled={disabled}
          invalid={invalidFields.has("retention-run-events-warn-rows")}
          invalidMessage={getRetentionInvalidFieldMessage(t)}
          onChange={(warn_rows) => onChange({ ...settings, run_events: { warn_rows } })}
          testId="retention-run-events-warn-rows"
        />
      </div>
    </div>
  );
}

function AdvancedRetentionSettings({
  settings,
  disabled,
  invalidFields,
  onChange,
}: {
  settings: RetentionSettings;
  disabled: boolean;
  invalidFields: ReadonlySet<RetentionFieldId>;
  onChange: (settings: RetentionSettings) => void;
}) {
  const { t } = useTranslation();
  const advancedFieldIds: RetentionFieldId[] = [
    "retention-sweep-interval",
    "retention-batch-limit",
    "retention-routine-runs-warn-rows",
    "retention-runs-warn-rows",
    "retention-run-events-warn-rows",
  ];
  const hasInvalidAdvancedField = advancedFieldIds.some((field) => invalidFields.has(field));
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (hasInvalidAdvancedField) setOpen(true);
  }, [hasInvalidAdvancedField]);
  return (
    <details
      className="border-t pt-3"
      data-testid="retention-advanced-settings"
      open={open || hasInvalidAdvancedField}
      onToggle={(event) => {
        if (!hasInvalidAdvancedField) setOpen(event.currentTarget.open);
      }}
    >
      <summary className="cursor-pointer text-sm font-medium">
        {t("system:retentionAdvancedSettingsTitle")}
      </summary>
      <p className="pt-2 text-xs text-muted-foreground">
        {t("system:retentionAdvancedSettingsDescription")}
      </p>
      <RetentionScheduleFields
        settings={settings}
        disabled={disabled}
        invalidFields={invalidFields}
        onChange={onChange}
      />
      <WarningThresholdFields
        settings={settings}
        disabled={disabled}
        invalidFields={invalidFields}
        onChange={onChange}
      />
    </details>
  );
}

function RetentionPolicyCard({
  draft,
  canEdit,
  invalidFields,
  onChange,
}: {
  draft: RetentionSettings;
  canEdit: boolean;
  invalidFields: ReadonlySet<RetentionFieldId>;
  onChange: (settings: RetentionSettings) => void;
}) {
  const { t } = useTranslation();
  const disabled = !canEdit;
  return (
    <SettingsCard
      className="min-w-0"
      discoveryTargetId={SYSTEM_SETTINGS_TARGETS.retention}
      data-testid="retention-policy-card"
    >
      <SettingsCardHeader
        title={t("system:retentionPolicyTitle")}
        description={t("system:retentionPolicyDescription")}
      />
      <CardContent>
        <RetentionEnabledRow settings={draft} disabled={disabled} onChange={onChange} />
        <RoutineRunsAndRunsSections
          settings={draft}
          disabled={disabled}
          invalidFields={invalidFields}
          onChange={onChange}
        />
        <AdvancedRetentionSettings
          settings={draft}
          disabled={disabled}
          invalidFields={invalidFields}
          onChange={onChange}
        />
        <p className="border-t pt-3 text-xs text-muted-foreground">
          {t("system:retentionActiveWorkProtection")}
        </p>
        {!canEdit && (
          <p className="pt-3 text-xs text-muted-foreground">{t("system:retentionAdminOnly")}</p>
        )}
      </CardContent>
    </SettingsCard>
  );
}

function RetentionSettingsLoading() {
  const { t } = useTranslation();
  return (
    <SettingsCard data-testid="retention-loading">
      <CardContent className="flex items-center gap-2 py-6 text-sm text-muted-foreground">
        <Spinner className="size-4" />
        {t("settings:loading")}
      </CardContent>
    </SettingsCard>
  );
}

function RetentionSettingsLoadError({ error }: { error: string }) {
  const { t } = useTranslation();
  return (
    <Alert variant="destructive" data-testid="retention-load-error">
      <IconAlertCircle className="size-4" />
      <AlertDescription className="break-words">
        {t("system:retentionLoadFailed")}: {error}
      </AlertDescription>
    </Alert>
  );
}

export function RetentionSettingsCard() {
  const remote = useRetentionSettings();
  const isAdmin = useIsAdmin();
  const { draft, setDraft, canEdit, invalidFields } = useRetentionDraft(remote, isAdmin);

  if (remote.isLoading && !remote.status) return <RetentionSettingsLoading />;
  if (remote.error && !remote.status) return <RetentionSettingsLoadError error={remote.error} />;

  return (
    <div className="min-w-0 space-y-4" data-testid="retention-settings">
      <RetentionStatusCard status={remote.status} />
      {draft && (
        <RetentionPolicyCard
          draft={draft}
          canEdit={canEdit}
          invalidFields={invalidFields}
          onChange={setDraft}
        />
      )}
    </div>
  );
}
