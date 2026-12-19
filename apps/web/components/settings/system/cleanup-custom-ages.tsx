"use client";

import { useEffect, useState, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Input } from "@kandev/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import {
  CLEANUP_CATEGORY_ORDER,
  type CleanupAge,
  type CleanupAgeUnit,
  type CleanupCategoryId,
  type CleanupSelection,
} from "@/lib/types/database-cleanup";
import { CLEANUP_UNIT_KEYS, categoryLabel, effectiveAge, validCleanupAge } from "./cleanup-model";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";
import { CleanupDialogShell } from "./cleanup-dialog-shell";

const UNIT_OPTIONS: CleanupAgeUnit[] = ["days", "weeks", "months"];

function maxForUnit(unit: CleanupAgeUnit): number {
  if (unit === "days") return 3650;
  if (unit === "weeks") return 520;
  return 120;
}

function initialAges(draft: CleanupSelection): Record<CleanupCategoryId, CleanupAge> {
  const out = {} as Record<CleanupCategoryId, CleanupAge>;
  for (const id of CLEANUP_CATEGORY_ORDER) out[id] = { ...effectiveAge(draft, id) };
  return out;
}

function AgeRow({
  id,
  age,
  onChange,
}: {
  id: CleanupCategoryId;
  age: CleanupAge;
  onChange: (age: CleanupAge) => void;
}) {
  const { t } = useTranslation();
  const invalid = !validCleanupAge(age);
  const label = categoryLabel(id, t);
  return (
    <div className="space-y-1">
      <p className="text-sm font-medium">{label}</p>
      <div className="flex min-w-0 items-center gap-2">
        <Input
          type="number"
          min={1}
          max={maxForUnit(age.unit)}
          inputMode="numeric"
          aria-label={t("system:databaseCleanup.ageValue", { category: label })}
          aria-invalid={invalid}
          value={Number.isFinite(age.value) ? age.value : ""}
          onChange={(event) => onChange({ ...age, value: Number(event.target.value) })}
          className={settingsControlClassName("w-24 shrink-0")}
          data-testid={`database-cleanup-custom-age-${id}`}
        />
        <Select
          value={age.unit}
          onValueChange={(unit) => {
            if (unit === "days" || unit === "weeks" || unit === "months") {
              onChange({ ...age, unit });
            }
          }}
        >
          <SelectTrigger
            aria-label={t("system:databaseCleanup.ageUnit", { category: label })}
            className={settingsControlClassName("w-32 cursor-pointer")}
            data-testid={`database-cleanup-custom-age-unit-${id}`}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {UNIT_OPTIONS.map((unit) => (
              <SelectItem key={unit} value={unit}>
                {t(CLEANUP_UNIT_KEYS[unit])}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      {invalid && (
        <p className="text-xs text-destructive" role="alert">
          {t("system:databaseCleanup.invalidAge")}
        </p>
      )}
    </div>
  );
}

function CustomAgesFooter({
  canApply,
  onCancel,
  onApply,
}: {
  canApply: boolean;
  onCancel: () => void;
  onApply: () => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
      <Button
        variant="outline"
        className={settingsActionClassName("cursor-pointer")}
        onClick={onCancel}
      >
        {t("common:cancel")}
      </Button>
      <Button
        className={settingsActionClassName("cursor-pointer")}
        disabled={!canApply}
        onClick={onApply}
        data-testid="database-cleanup-custom-ages-apply"
      >
        {t("common:apply")}
      </Button>
    </div>
  );
}

export function CleanupCustomAgesDialog({
  open,
  onOpenChange,
  draft,
  onApply,
  returnFocusRef,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  draft: CleanupSelection;
  onApply: (ages: Record<CleanupCategoryId, CleanupAge>) => void;
  returnFocusRef?: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation();
  const [ages, setAges] = useState<Record<CleanupCategoryId, CleanupAge>>(() => initialAges(draft));
  useEffect(() => {
    if (open) setAges(initialAges(draft));
  }, [draft, open]);
  const allValid = CLEANUP_CATEGORY_ORDER.every((id) => validCleanupAge(ages[id]));
  const apply = () => {
    onApply(ages);
    onOpenChange(false);
  };
  return (
    <CleanupDialogShell
      open={open}
      onOpenChange={onOpenChange}
      title={t("system:databaseCleanup.customAgesTitle")}
      description={t("system:databaseCleanup.customAgesHelp")}
      testIdBase="database-cleanup-custom-ages"
      returnFocusRef={returnFocusRef}
      footer={
        <CustomAgesFooter
          canApply={allValid}
          onCancel={() => onOpenChange(false)}
          onApply={apply}
        />
      }
      desktopClassName="sm:max-w-xl"
    >
      <div className="space-y-3">
        {CLEANUP_CATEGORY_ORDER.map((id) => (
          <AgeRow
            key={id}
            id={id}
            age={ages[id]}
            onChange={(age) => setAges((current) => ({ ...current, [id]: age }))}
          />
        ))}
      </div>
    </CleanupDialogShell>
  );
}
