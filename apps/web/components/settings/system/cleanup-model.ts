import type { TFunction } from "i18next";
import {
  CLEANUP_ADVANCED_CATEGORIES,
  CLEANUP_CATEGORY_ORDER,
  CLEANUP_STANDARD_CATEGORIES,
  type CleanupAge,
  type CleanupAgeUnit,
  type CleanupCapability,
  type CleanupCategoryEstimate,
  type CleanupCategoryId,
  type CleanupCategorySelection,
  type CleanupOperationView,
  type CleanupScheduleView,
  type CleanupScope,
  type CleanupSelection,
  type DatabaseCleanupStatus,
} from "@/lib/types/database-cleanup";

export const CLEANUP_SCOPE_OPTIONS: CleanupScope[] = ["finished_or_archived", "inactive"];
export const CLEANUP_PERIOD_PRESETS = [7, 30, 90] as const;

export const CLEANUP_CATEGORY_LABEL_KEYS: Record<CleanupCategoryId, string> = {
  tool_payloads: "system:databaseCleanup.categoryToolPayloads",
  historical_diffs: "system:databaseCleanup.categoryHistoricalDiffs",
  cleanup_jobs: "system:databaseCleanup.categoryCleanupJobs",
  plan_revisions: "system:databaseCleanup.categoryPlanRevisions",
  duplicate_snapshots: "system:databaseCleanup.categoryDuplicateSnapshots",
  orphan_payloads: "system:databaseCleanup.categoryOrphanPayloads",
  delivery_data: "system:databaseCleanup.categoryDeliveryData",
};

export const CLEANUP_UNIT_KEYS: Record<CleanupAgeUnit, string> = {
  days: "system:databaseCleanup.unitDays",
  weeks: "system:databaseCleanup.unitWeeks",
  months: "system:databaseCleanup.unitMonths",
};

export const CLEANUP_AGE_KEYS: Record<CleanupAgeUnit, string> = {
  days: "system:databaseCleanup.ageDays",
  weeks: "system:databaseCleanup.ageWeeks",
  months: "system:databaseCleanup.ageMonths",
};

export const CLEANUP_SCOPE_KEYS: Record<CleanupScope, string> = {
  finished_or_archived: "system:databaseCleanup.scopeFinished",
  inactive: "system:databaseCleanup.scopeInactive",
};

export const CLEANUP_SOURCE_KEYS: Record<string, string> = {
  database: "system:databaseCleanup.database",
  wal: "system:databaseCleanup.wal",
  backups: "system:databaseCleanup.backups",
  recovery: "system:databaseCleanup.recovery",
};

export function sourceLabelKey(key: string): string {
  return CLEANUP_SOURCE_KEYS[key] ?? "system:databaseCleanup.sourceOther";
}

export const CLEANUP_ADVANCED_SET = new Set<CleanupCategoryId>(CLEANUP_ADVANCED_CATEGORIES);

export function createCleanupDraft(): CleanupSelection {
  return {
    scope: "finished_or_archived",
    age: { value: 30, unit: "days" },
    categories: CLEANUP_CATEGORY_ORDER.map((id) => ({
      id,
      enabled: CLEANUP_STANDARD_CATEGORIES.includes(id),
    })),
  };
}

export type CleanupDraft = CleanupSelection;

export function normalizeDraft(draft: CleanupSelection): CleanupDraft {
  const byId = new Map(draft.categories.map((category) => [category.id, category]));
  return {
    scope: draft.scope,
    age: { ...draft.age },
    categories: CLEANUP_CATEGORY_ORDER.map((id) => {
      const existing = byId.get(id);
      return {
        id,
        enabled: existing?.enabled ?? false,
        ...(existing?.age ? { age: { ...existing.age } } : {}),
      };
    }),
  };
}

export function toSelectionPayload(draft: CleanupSelection): CleanupSelection {
  return {
    scope: draft.scope,
    age: { ...draft.age },
    categories: draft.categories.map((category) => ({
      id: category.id,
      enabled: category.enabled,
      ...(category.age ? { age: { ...category.age } } : {}),
    })),
  };
}

export function categorySelection(
  draft: CleanupSelection,
  id: CleanupCategoryId,
): CleanupCategorySelection {
  return draft.categories.find((category) => category.id === id) ?? { id, enabled: false };
}

export function effectiveAge(draft: CleanupSelection, id: CleanupCategoryId): CleanupAge {
  return categorySelection(draft, id).age ?? draft.age;
}

export function setCategoryEnabled(
  draft: CleanupSelection,
  id: CleanupCategoryId,
  enabled: boolean,
): CleanupSelection {
  return {
    ...draft,
    categories: CLEANUP_CATEGORY_ORDER.map((categoryId) =>
      categoryId === id
        ? { ...categorySelection(draft, categoryId), enabled }
        : categorySelection(draft, categoryId),
    ),
  };
}

export function setCategoryAge(
  draft: CleanupSelection,
  id: CleanupCategoryId,
  age: CleanupAge | undefined,
): CleanupSelection {
  return {
    ...draft,
    categories: CLEANUP_CATEGORY_ORDER.map((categoryId) => {
      const current = categorySelection(draft, categoryId);
      if (categoryId !== id) return current;
      return age ? { ...current, age } : { id: current.id, enabled: current.enabled };
    }),
  };
}

export function setBaseAge(draft: CleanupSelection, age: CleanupAge): CleanupSelection {
  return {
    ...draft,
    age: { ...age },
    categories: CLEANUP_CATEGORY_ORDER.map((id) => ({
      id,
      enabled: categorySelection(draft, id).enabled,
    })),
  };
}

export function setScope(draft: CleanupSelection, scope: CleanupScope): CleanupSelection {
  return { ...draft, scope };
}

export function validCleanupAge(age: CleanupAge): boolean {
  if (!Number.isInteger(age.value) || age.value < 1) return false;
  if (age.unit === "days") return age.value <= 3650;
  if (age.unit === "weeks") return age.value <= 520;
  if (age.unit === "months") return age.value <= 120;
  return false;
}

export function enabledCategoryIds(draft: CleanupSelection): CleanupCategoryId[] {
  return draft.categories.filter((category) => category.enabled).map((category) => category.id);
}

export function canAnalyzeDraft(
  draft: CleanupSelection,
  capabilities: CleanupCapability[],
): boolean {
  const enabled = enabledCategoryIds(draft);
  if (enabled.length === 0) return false;
  const available = new Set(
    capabilities.filter((capability) => capability.available).map((capability) => capability.id),
  );
  if (enabled.some((id) => !available.has(id))) return false;
  return draft.categories.every((category) => !category.age || validCleanupAge(category.age));
}

export function selectionMatchesOperation(
  draft: CleanupSelection,
  operation: CleanupOperationView,
): boolean {
  if (!operation.scope || operation.scope !== draft.scope) return false;
  const draftEnabled = draft.categories.filter((category) => category.enabled);
  const operationEnabled = (operation.categories ?? []).filter((category) => category.enabled);
  if (draftEnabled.length !== operationEnabled.length) return false;
  const byId = new Map(operationEnabled.map((category) => [category.id, category]));
  return draftEnabled.every((category) => {
    const matched = byId.get(category.id);
    if (!matched) return false;
    const age = category.age ?? draft.age;
    return matched.age.value === age.value && matched.age.unit === age.unit;
  });
}

export type CleanupAnalysisKind =
  | "none"
  | "awaiting"
  | "running"
  | "ready"
  | "empty"
  | "partial"
  | "stale"
  | "expired"
  | "selection_changed"
  | "consumed"
  | "failed"
  | "cancelled";

export type CleanupAnalysisOutcome = {
  operation?: CleanupOperationView;
  analysis?: CleanupOperationView;
  kind: CleanupAnalysisKind;
  fresh: boolean;
  previewId?: string;
  selectedBytes: number;
  totalRows: number;
  estimates: Partial<Record<CleanupCategoryId, CleanupCategoryEstimate>>;
  consumed: boolean;
  expired: boolean;
  checked: number;
};

export function analysisOperation(status: DatabaseCleanupStatus): CleanupOperationView | undefined {
  if (status.active?.kind === "analysis") return status.active;
  if (status.last?.kind === "analysis") return status.last;
  return undefined;
}

export function previewConsumed(status: DatabaseCleanupStatus): boolean {
  const operation = analysisOperation(status);
  const previewId = status.preview_id ?? operation?.preview_id ?? operation?.id;
  return Boolean(previewId && status.run?.preview_id === previewId);
}

export function cleanupAnalysisOutcome(
  status: DatabaseCleanupStatus | null,
  draft: CleanupSelection,
  acceptedOperationId: string | null,
  acceptedKind: "analysis" | "run" | "shrink" | null,
): CleanupAnalysisOutcome {
  const empty = emptyAnalysisOutcome();
  if (!status) return empty;
  if (isAwaitingAnalysis(status, acceptedOperationId, acceptedKind)) {
    return {
      ...empty,
      kind: "awaiting",
      previewId: acceptedOperationId ?? undefined,
      checked: status.active?.checked ?? 0,
    };
  }
  const operation = analysisOperation(status);
  if (!operation) return empty;
  const estimates = estimateMap(operation);
  const selectedBytes = selectedEstimateBytes(operation, estimates);
  const totalRows = selectedRowCount(estimates);
  const flags = operationFlags(status, operation);
  const base: CleanupAnalysisOutcome = {
    operation,
    analysis: operation,
    kind: "none",
    fresh: false,
    previewId: flags.previewId,
    selectedBytes,
    totalRows,
    estimates,
    consumed: flags.consumed,
    expired: flags.expired,
    checked: operation.checked ?? operation.coverage?.checked ?? 0,
  };
  const kind = classifyOperation(base, operation, draft, flags);
  return { ...base, kind, fresh: kind === "ready" };
}

function emptyAnalysisOutcome(): CleanupAnalysisOutcome {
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

function isAwaitingAnalysis(
  status: DatabaseCleanupStatus,
  acceptedOperationId: string | null,
  acceptedKind: "analysis" | "run" | "shrink" | null,
): boolean {
  if (acceptedKind !== "analysis" || acceptedOperationId === null) return false;
  return (
    status.active?.id !== acceptedOperationId &&
    status.last?.id !== acceptedOperationId &&
    status.operation_id !== acceptedOperationId
  );
}

function estimateMap(
  operation: CleanupOperationView,
): Partial<Record<CleanupCategoryId, CleanupCategoryEstimate>> {
  const estimates: Partial<Record<CleanupCategoryId, CleanupCategoryEstimate>> = {};
  for (const estimate of operation.categories ?? []) estimates[estimate.id] = estimate;
  return estimates;
}

function selectedEstimateBytes(
  operation: CleanupOperationView,
  estimates: Partial<Record<CleanupCategoryId, CleanupCategoryEstimate>>,
): number {
  if (operation.selected_estimate_bytes !== undefined) return operation.selected_estimate_bytes;
  return Object.values(estimates)
    .filter((estimate) => estimate?.enabled && estimate.available)
    .reduce((sum, estimate) => sum + (estimate?.logical_removal_bytes ?? 0), 0);
}

function selectedRowCount(
  estimates: Partial<Record<CleanupCategoryId, CleanupCategoryEstimate>>,
): number {
  return Object.values(estimates)
    .filter((estimate) => estimate?.enabled)
    .reduce((sum, estimate) => sum + (estimate?.rows ?? 0), 0);
}

type OperationFlags = {
  previewId?: string;
  consumed: boolean;
  expired: boolean;
  stale: boolean;
};

function operationFlags(
  status: DatabaseCleanupStatus,
  operation: CleanupOperationView,
): OperationFlags {
  const previewId = status.preview_id ?? operation.preview_id ?? operation.id;
  const expiresAt = Date.parse(operation.expires_at ?? status.preview_expires_at ?? "");
  return {
    previewId,
    consumed: previewConsumed(status),
    expired:
      Boolean(status.preview_expired || operation.expired) ||
      (Number.isFinite(expiresAt) && expiresAt <= Date.now()),
    stale: Boolean(operation.stale || status.preview_stale),
  };
}

function classifyOperation(
  base: CleanupAnalysisOutcome,
  operation: CleanupOperationView,
  draft: CleanupSelection,
  flags: OperationFlags,
): CleanupAnalysisKind {
  if (operation.state === "running") return "running";
  if (operation.state === "failed") return "failed";
  if (operation.state === "cancelled") return "cancelled";
  if (base.consumed && !selectionMatchesOperation(draft, operation)) return "selection_changed";
  if (base.consumed) return "consumed";
  if (flags.expired) return "expired";
  if (flags.stale) return "stale";
  if (!selectionMatchesOperation(draft, operation)) return "selection_changed";
  if (isPartialOperation(operation)) return "partial";
  if (operation.state !== "succeeded") return "failed";
  if (base.totalRows === 0 && base.selectedBytes === 0) return "empty";
  return "ready";
}

function isPartialOperation(operation: CleanupOperationView): boolean {
  return (
    operation.state === "partial" ||
    operation.coverage?.partial === true ||
    operation.coverage?.complete === false
  );
}

export function formatCleanupAge(age: CleanupAge, t: TFunction): string {
  return t(CLEANUP_AGE_KEYS[age.unit], { count: age.value });
}

export function categoryLabel(id: CleanupCategoryId, t: TFunction): string {
  return t(CLEANUP_CATEGORY_LABEL_KEYS[id]);
}

export function scopeLabel(scope: CleanupScope, t: TFunction): string {
  return t(CLEANUP_SCOPE_KEYS[scope]);
}

export function summarizeSelection(draft: CleanupSelection, t: TFunction): string {
  const enabled = draft.categories.filter((category) => category.enabled);
  const ages = new Set(
    enabled.map(
      (category) => `${(category.age ?? draft.age).value}:${(category.age ?? draft.age).unit}`,
    ),
  );
  const ageText =
    ages.size === 1
      ? formatCleanupAge(enabled[0]?.age ?? draft.age, t)
      : t("system:databaseCleanup.customAges");
  const names = enabled.map((category) => categoryLabel(category.id, t)).join(", ");
  return t("system:databaseCleanup.scheduleRuleSummary", {
    scope: scopeLabel(draft.scope, t),
    age: ageText,
    categories: names,
  });
}

/** Describes how the draft differs from the defaults, or null when it does not. */
export function optionsSummary(draft: CleanupSelection, t: TFunction): string | null {
  const defaults = createCleanupDraft();
  const parts: string[] = [];
  if (draft.scope !== defaults.scope) parts.push(scopeLabel(draft.scope, t));
  const enabled = enabledCategoryIds(draft);
  if (enabled.join() !== enabledCategoryIds(defaults).join()) {
    parts.push(t("system:databaseCleanup.optionsTypes", { count: enabled.length }));
  }
  if (draft.categories.some((category) => category.age)) {
    parts.push(t("system:databaseCleanup.customAges"));
  }
  return parts.length > 0 ? parts.join(", ") : null;
}

export function scheduleDraft(schedule: CleanupScheduleView | undefined): CleanupSelection {
  if (!schedule?.enabled || !schedule.scope || !schedule.age) return createCleanupDraft();
  return normalizeDraft({
    scope: schedule.scope,
    age: { ...schedule.age },
    categories: (schedule.categories ?? []).map((category) => ({
      id: category.id,
      enabled: category.enabled,
      ...(category.age ? { age: { ...category.age } } : {}),
    })),
  });
}

export function scheduleRuleDraft(
  rule: NonNullable<CleanupScheduleView["rules"]>[number],
): CleanupSelection {
  return normalizeDraft({
    scope: rule.scope,
    age: rule.age ? { ...rule.age } : { value: 30, unit: "days" },
    categories: rule.categories.map((category) => ({
      id: category.id,
      enabled: category.enabled,
      age: { ...category.age },
    })),
  });
}

export function scheduleRuleSummary(
  rule: NonNullable<CleanupScheduleView["rules"]>[number],
  t: TFunction,
): string {
  const categories = rule.categories
    .filter((category) => category.enabled)
    .map((category) => {
      const age = formatCleanupAge(category.age, t);
      return `${categoryLabel(category.id, t)} (${age})`;
    })
    .join(", ");
  return t("system:databaseCleanup.scheduleRuleSummary", {
    scope: scopeLabel(rule.scope, t),
    age: rule.age ? formatCleanupAge(rule.age, t) : "",
    categories,
  });
}

export function scheduleRuleSourceKey(source: string): string {
  if (source === "tool_payload_retention") return "system:databaseCleanup.scheduleSourceTool";
  if (source === "archived_data_retention") return "system:databaseCleanup.scheduleSourceArchived";
  return "system:databaseCleanup.scheduleSourceLegacy";
}
