"use client";

import { useRef, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Checkbox } from "@kandev/ui/checkbox";
import { RadioGroup, RadioGroupItem } from "@kandev/ui/radio-group";
import { Spinner } from "@kandev/ui/spinner";
import { ApiError } from "@/lib/api/client";
import type {
  CleanupCategoryId,
  CleanupScheduleRule,
  CleanupSelection,
  DatabaseCleanupStatus,
} from "@/lib/types/database-cleanup";
import type { DatabaseCleanupController } from "@/hooks/domains/system/use-database-cleanup";
import { formatDateTime } from "@/lib/i18n/formats";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { CleanupDialogShell } from "./cleanup-dialog-shell";
import { CleanupCustomAgesDialog } from "./cleanup-custom-ages";
import { CategorySelection, PeriodAndScope } from "./cleanup-selection-controls";
import {
  formatCleanupAge,
  scheduleDraft,
  scheduleRuleCategories,
  scheduleRuleSourceKey,
  summarizeSelection,
  type CleanupAnalysisOutcome,
  type CleanupDraft,
} from "./cleanup-model";

const BACKUP = "backup";
const SKIP = "skip";
type BackupChoice = typeof BACKUP | typeof SKIP | "";
const ACTION_CLASS = settingsActionClassName("cursor-pointer");
const NEXT_CHECK_KEY = "system:databaseCleanup.schedule.nextCheck";
const PENDING_KEY = "system:databaseCleanup.schedule.pending";

function emptyOutcome(): CleanupAnalysisOutcome {
  return {
    kind: "none",
    fresh: false,
    selectedBytes: 0,
    totalRows: 0,
    estimates: {},
    consumed: false,
    expired: false,
    checked: 0,
  };
}

function formatDue(iso: string | undefined, fallback: string): string {
  if (!iso) return fallback;
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return formatDateTime(date, { dateStyle: "short", timeStyle: "short" });
}

function scheduleErrorText(error: unknown, t: (key: string) => string): string {
  if (error instanceof ApiError) {
    if (error.status === 403) return t("system:databaseCleanup.memberOnly");
    if (error.status === 409 || error.status === 400) {
      return t("system:databaseCleanup.schedule.conflict");
    }
  }
  return t("system:databaseCleanup.scheduleError");
}

function PreservedRuleRow({ rule }: { rule: CleanupScheduleRule }) {
  const { t } = useTranslation();
  const categories = scheduleRuleCategories(rule, t);
  const nextCheck = t(NEXT_CHECK_KEY, {
    at: formatDue(rule.next_due_at, t(PENDING_KEY)),
  });
  return (
    <li className="space-y-0.5 text-sm" data-testid={`cleanup-schedule-rule-${rule.id}`}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-0.5">
        <span className="min-w-0 break-words font-medium">
          {t(scheduleRuleSourceKey(rule.source))}
        </span>
        <span className="text-muted-foreground">{nextCheck}</span>
      </div>
      {categories && <p className="break-words text-muted-foreground">{categories}</p>}
    </li>
  );
}

function PreservedRules({
  rules,
  reviewRef,
  onReview,
}: {
  rules: CleanupScheduleRule[];
  reviewRef: RefObject<HTMLButtonElement | null>;
  onReview: () => void;
}) {
  const { t } = useTranslation();
  if (rules.length === 0) return null;
  const activeRules = rules.filter((rule) => rule.enabled);
  const pausedCount = rules.length - activeRules.length;
  return (
    <div className="space-y-2" data-testid="cleanup-schedule-preserved">
      {activeRules.length > 0 && (
        <ul className="space-y-2">
          {activeRules.map((rule) => (
            <PreservedRuleRow key={rule.id} rule={rule} />
          ))}
        </ul>
      )}
      <div className="flex flex-wrap items-center gap-x-2 text-sm">
        {pausedCount > 0 && (
          <p className="text-muted-foreground" data-testid="cleanup-schedule-paused">
            {t("system:databaseCleanup.schedule.pausedCount", { count: pausedCount })}
          </p>
        )}
        <Button
          ref={reviewRef}
          variant="link"
          size="sm"
          className={settingsActionClassName("cursor-pointer px-0 md:text-sm")}
          onClick={onReview}
          data-testid="cleanup-schedule-review-preserved"
        >
          {t("system:databaseCleanup.schedule.review")}
        </Button>
      </div>
    </div>
  );
}

function SchedulePreparation({
  schedule,
}: {
  schedule: NonNullable<DatabaseCleanupStatus["schedule"]>;
}) {
  const { t } = useTranslation();
  const state = schedule.preparation_state ?? "none";
  if (state === "pending") {
    return (
      <p
        className="flex items-center gap-1.5 text-sm text-muted-foreground"
        data-testid="cleanup-schedule-preparing"
      >
        <Spinner className="size-3" aria-hidden="true" />{" "}
        {t("system:databaseCleanup.schedule.preparing")}
      </p>
    );
  }
  if (state === "failed") {
    return (
      <p className="text-xs text-destructive" data-testid="cleanup-schedule-prepare-failed">
        {t("system:databaseCleanup.schedule.preparationFailed", {
          reason:
            schedule.disabled_reason ??
            schedule.last_outcome ??
            t("system:databaseCleanup.unknown"),
        })}
      </p>
    );
  }
  if (state !== "ready") return null;
  const due = schedule.next_due_at
    ? ` ${t(NEXT_CHECK_KEY, {
        at: formatDue(schedule.next_due_at, t(PENDING_KEY)),
      })}`
    : "";
  const readyKey =
    schedule.backup_choice === "skip"
      ? "system:databaseCleanup.schedule.readySkipped"
      : "system:databaseCleanup.schedule.ready";
  return (
    <p className="text-sm text-muted-foreground" data-testid="cleanup-schedule-next">
      {t(readyKey)}
      {due}
    </p>
  );
}

function ScheduleStateBadge({ schedule }: { schedule: DatabaseCleanupStatus["schedule"] }) {
  const { t } = useTranslation();
  const preservedRuleActive =
    !schedule?.replaced && (schedule?.rules ?? []).some((rule) => rule.enabled);
  const active = schedule?.enabled === true || preservedRuleActive;
  return (
    <Badge variant={active ? "default" : "secondary"} data-testid="database-cleanup-schedule-state">
      {active ? t("system:databaseCleanup.schedule.on") : t("system:databaseCleanup.schedule.off")}
    </Badge>
  );
}

function ScheduleSummary({ status }: { status: DatabaseCleanupStatus }) {
  const { t } = useTranslation();
  const schedule = status.schedule;
  const enabled = schedule?.enabled === true;
  const summary = schedule && enabled ? summarizeSelection(scheduleDraft(schedule), t) : "";
  const adoptionBlocked = status.adoption?.status === "blocked";
  return (
    <div className="min-w-0 space-y-1">
      <div className="flex flex-wrap items-center gap-2">
        <h4 className="text-sm font-semibold">{t("system:databaseCleanup.schedule.title")}</h4>
        <ScheduleStateBadge schedule={schedule} />
      </div>
      {!enabled && (
        <p className="text-sm text-muted-foreground">
          {t("system:databaseCleanup.schedule.disabled")}
        </p>
      )}
      {enabled && summary && <p className="break-words text-sm text-muted-foreground">{summary}</p>}
      {enabled && schedule && <SchedulePreparation schedule={schedule} />}
      {adoptionBlocked && (
        <p className="text-xs text-amber-600" data-testid="cleanup-schedule-adoption-blocked">
          {t("system:databaseCleanup.schedule.adoptionBlocked", {
            reason: status.adoption?.reason ?? t("system:databaseCleanup.unknown"),
          })}
        </p>
      )}
    </div>
  );
}

function ScheduleBackupChoice({
  choice,
  disabled,
  onChange,
}: {
  choice: BackupChoice;
  disabled: boolean;
  onChange: (choice: BackupChoice) => void;
}) {
  const { t } = useTranslation();
  return (
    <fieldset className="space-y-2">
      <legend className="text-sm font-medium">
        {t("system:databaseCleanup.schedule.backupChoice")}
      </legend>
      <p className="text-xs text-muted-foreground">
        {t("system:databaseCleanup.schedule.backupChoiceHelp")}
      </p>
      <RadioGroup
        value={choice}
        disabled={disabled}
        onValueChange={(value) => {
          if (value === BACKUP || value === SKIP) onChange(value);
        }}
      >
        {([BACKUP, SKIP] as const).map((item) => (
          <label
            key={item}
            className="flex min-h-7 cursor-pointer items-center gap-2 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          >
            <RadioGroupItem
              value={item}
              className="cursor-pointer"
              data-testid={`cleanup-schedule-${item}`}
            />
            <span>{t(`system:databaseCleanup.schedule.${item}`)}</span>
          </label>
        ))}
      </RadioGroup>
      {choice === "" && (
        <p className="text-xs text-destructive" role="alert">
          {t("system:databaseCleanup.schedule.chooseBackup")}
        </p>
      )}
    </fieldset>
  );
}

function ScheduleSelectionSection({
  status,
  draft,
  saving,
  customAgesRef,
  onDraftChange,
  onOpenCustom,
}: {
  status: DatabaseCleanupStatus;
  draft: CleanupSelection;
  saving: boolean;
  customAgesRef: RefObject<HTMLButtonElement | null>;
  onDraftChange: (next: CleanupDraft) => void;
  onOpenCustom: () => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <PeriodAndScope
        draft={draft}
        onDraftChange={onDraftChange}
        onOpenCustom={onOpenCustom}
        disabled={saving}
      />
      <button
        ref={customAgesRef}
        type="button"
        className="flex min-h-7 cursor-pointer items-center text-sm text-muted-foreground underline-offset-2 hover:underline max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
        onClick={onOpenCustom}
        data-testid="cleanup-schedule-custom-ages"
      >
        {t("system:databaseCleanup.customAgesTrigger", {
          age: formatCleanupAge(draft.age, t),
        })}
      </button>
      <CategorySelection
        status={status}
        draft={draft}
        outcome={emptyOutcome()}
        disabled={saving}
        onDraftChange={onDraftChange}
      />
    </>
  );
}

function ScheduleEditorFooter({
  saving,
  disabled,
  onCancel,
  onSave,
}: {
  saving: boolean;
  disabled: boolean;
  onCancel: () => void;
  onSave: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
      <Button variant="outline" className={ACTION_CLASS} onClick={onCancel} disabled={saving}>
        {t("common:cancel")}
      </Button>
      <Button
        className={ACTION_CLASS}
        onClick={onSave}
        disabled={disabled || saving}
        data-testid="cleanup-schedule-save"
      >
        {t("system:databaseCleanup.schedule.confirm")}
      </Button>
      {saving && (
        <span role="status" className="self-center text-xs text-muted-foreground">
          {t("system:databaseCleanup.schedule.saving")}
        </span>
      )}
    </div>
  );
}

type ScheduleEditorFormProps = {
  status: DatabaseCleanupStatus;
  enabled: boolean;
  preserved: boolean;
  draft: CleanupSelection;
  backupChoice: BackupChoice;
  customAgesRef: RefObject<HTMLButtonElement | null>;
  saving: boolean;
  error: string | null;
  onEnabledChange: (enabled: boolean) => void;
  onDraftChange: (draft: CleanupSelection) => void;
  onBackupChange: (choice: BackupChoice) => void;
  onOpenCustom: () => void;
};

function ScheduleEditorForm(props: ScheduleEditorFormProps) {
  const { t } = useTranslation();
  const { enabled, preserved, draft, saving } = props;
  return (
    <div className="space-y-4">
      <label className="flex min-h-7 cursor-pointer items-center gap-2 text-sm font-medium max-md:min-h-11 [@media(pointer:coarse)]:min-h-11">
        <Checkbox
          checked={enabled}
          disabled={saving}
          onCheckedChange={(checked) => props.onEnabledChange(checked === true)}
          data-testid="cleanup-schedule-enabled"
        />
        <span>{t("system:databaseCleanup.schedule.enable")}</span>
      </label>
      {preserved && (
        <p
          role="note"
          className="rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs"
          data-testid="cleanup-schedule-replace-warning"
        >
          {t("system:databaseCleanup.schedule.replaceWarning")}
        </p>
      )}
      {enabled && (
        <>
          <ScheduleSelectionSection
            status={props.status}
            draft={draft}
            saving={saving}
            customAgesRef={props.customAgesRef}
            onDraftChange={props.onDraftChange}
            onOpenCustom={props.onOpenCustom}
          />
          <ScheduleBackupChoice
            choice={props.backupChoice}
            disabled={saving}
            onChange={props.onBackupChange}
          />
        </>
      )}
      {props.error && (
        <p
          role="alert"
          className="break-words text-sm text-destructive"
          data-testid="cleanup-schedule-error"
        >
          {props.error}
        </p>
      )}
    </div>
  );
}

function applyCustomAges(
  draft: CleanupSelection,
  ages: Record<CleanupCategoryId, { value: number; unit: "days" | "weeks" | "months" }>,
): CleanupSelection {
  return {
    ...draft,
    categories: draft.categories.map((category) => ({
      ...category,
      age: { ...ages[category.id] },
    })),
  };
}

function ScheduleEditor({
  open,
  onOpenChange,
  status,
  cleanup,
  currentDraft,
  preserved,
  offline,
  returnFocusRef,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  status: DatabaseCleanupStatus;
  cleanup: DatabaseCleanupController;
  currentDraft: CleanupSelection;
  preserved: boolean;
  offline: boolean;
  returnFocusRef?: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation();
  const customAgesRef = useRef<HTMLButtonElement>(null);
  const schedule = status.schedule;
  const [enabled, setEnabled] = useState(schedule?.enabled === true);
  const [baselineRevision] = useState(schedule?.revision ?? 0);
  const [draft, setDraft] = useState<CleanupSelection>(() =>
    schedule?.enabled ? scheduleDraft(schedule) : currentDraft,
  );
  const [backupChoice, setBackupChoice] = useState<BackupChoice>("");
  const [customOpen, setCustomOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const invalid =
    (enabled && backupChoice === "") ||
    (enabled && !draft.categories.some((category) => category.enabled));
  const save = async () => {
    if (invalid || cleanup.pending || offline) return;
    setError(null);
    try {
      const revision = baselineRevision;
      await cleanup.saveSchedule(
        enabled
          ? {
              revision,
              enabled: true,
              scope: draft.scope,
              age: draft.age,
              categories: draft.categories,
              backup_choice: backupChoice as typeof BACKUP | typeof SKIP,
            }
          : { revision, enabled: false },
      );
      onOpenChange(false);
    } catch (cause) {
      setError(scheduleErrorText(cause, t));
    }
  };
  return (
    <CleanupDialogShell
      open={open}
      onOpenChange={onOpenChange}
      title={t("system:databaseCleanup.schedule.editorTitle")}
      description={t("system:databaseCleanup.schedule.editorDescription")}
      testIdBase="cleanup-schedule-editor"
      returnFocusRef={returnFocusRef}
      footer={
        <ScheduleEditorFooter
          saving={cleanup.pending}
          disabled={offline || invalid}
          onCancel={() => onOpenChange(false)}
          onSave={() => void save()}
        />
      }
    >
      <ScheduleEditorForm
        status={status}
        enabled={enabled}
        preserved={preserved}
        draft={draft}
        backupChoice={backupChoice}
        customAgesRef={customAgesRef}
        saving={cleanup.pending}
        error={error}
        onEnabledChange={setEnabled}
        onDraftChange={setDraft}
        onBackupChange={setBackupChoice}
        onOpenCustom={() => setCustomOpen(true)}
      />
      {enabled && (
        <CleanupCustomAgesDialog
          open={customOpen}
          onOpenChange={setCustomOpen}
          draft={draft}
          returnFocusRef={customAgesRef}
          onApply={(ages) => setDraft(applyCustomAges(draft, ages))}
        />
      )}
    </CleanupDialogShell>
  );
}

export function CleanupScheduleSection({
  status,
  cleanup,
  currentDraft,
  offline,
}: {
  status: DatabaseCleanupStatus;
  cleanup: DatabaseCleanupController;
  currentDraft: CleanupSelection;
  offline: boolean;
}) {
  const { t } = useTranslation();
  const [editorOpen, setEditorOpen] = useState(false);
  const [returnFocus, setReturnFocus] = useState<"open" | "review">("open");
  const scheduleOpenRef = useRef<HTMLButtonElement>(null);
  const reviewRef = useRef<HTMLButtonElement>(null);
  const schedule = status.schedule;
  const rules = schedule?.rules ?? [];
  const preserved = rules.length > 0 && !schedule?.replaced;
  const enabled = schedule?.enabled === true;
  const openEditor = (target: "open" | "review") => {
    setReturnFocus(target);
    setEditorOpen(true);
  };
  return (
    <section className="space-y-3" data-testid="database-cleanup-schedule">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <ScheduleSummary status={status} />
        <Button
          ref={scheduleOpenRef}
          variant="outline"
          size="sm"
          className={ACTION_CLASS}
          disabled={cleanup.pending || offline}
          onClick={() => openEditor("open")}
          data-testid="cleanup-schedule-open"
        >
          {enabled || preserved
            ? t("system:databaseCleanup.schedule.edit")
            : t("system:databaseCleanup.schedule.set")}
        </Button>
      </div>
      {preserved && (
        <PreservedRules rules={rules} reviewRef={reviewRef} onReview={() => openEditor("review")} />
      )}
      {editorOpen && (
        <ScheduleEditor
          open={editorOpen}
          onOpenChange={setEditorOpen}
          status={status}
          cleanup={cleanup}
          currentDraft={currentDraft}
          preserved={preserved}
          offline={offline}
          returnFocusRef={returnFocus === "review" ? reviewRef : scheduleOpenRef}
        />
      )}
    </section>
  );
}
