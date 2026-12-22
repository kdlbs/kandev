"use client";

import { Checkbox } from "@kandev/ui/checkbox";
import { DropdownMenuLabel } from "@kandev/ui/dropdown-menu";
import { useTranslation } from "react-i18next";

export const MAX_FILTER_SELECTIONS = 500;

export type FilterOption = { id: string; name: string };

type MultiSelectFilterSectionProps = {
  label: string;
  allLabel: string;
  /** Prefix of the test IDs: `<prefix>`, `<prefix>-all`, `<prefix>-option-<id>`. */
  testIdPrefix: string;
  options: FilterOption[];
  selectedIds: readonly string[];
  emptyLabel?: string;
  rowClassName?: string;
  onToggle: (id: string) => void;
  onClear: () => void;
};

/** Checkbox list where an empty selection means "all". */
export function MultiSelectFilterSection({
  label,
  allLabel,
  testIdPrefix,
  options,
  selectedIds,
  emptyLabel,
  rowClassName = "flex items-center gap-2 cursor-pointer",
  onToggle,
  onClear,
}: MultiSelectFilterSectionProps) {
  const { t } = useTranslation();
  const known = new Set(options.map((option) => option.id));
  const unavailable = selectedIds.filter((id) => !known.has(id));
  const atLimit = selectedIds.length >= MAX_FILTER_SELECTIONS;
  const selected = new Set(selectedIds);
  return (
    <div className="space-y-1.5" data-testid={testIdPrefix}>
      <DropdownMenuLabel className="px-0 text-foreground">{label}</DropdownMenuLabel>
      {options.length === 0 && emptyLabel ? (
        <p className="text-sm text-muted-foreground">{emptyLabel}</p>
      ) : (
        <div className="space-y-1">
          <label className={rowClassName}>
            <Checkbox
              data-testid={`${testIdPrefix}-all`}
              checked={selectedIds.length === 0}
              onCheckedChange={onClear}
            />
            <span className="text-sm text-foreground">{allLabel}</span>
          </label>
          {options.map((option) => (
            <label key={option.id} className={rowClassName}>
              <Checkbox
                data-testid={`${testIdPrefix}-option-${option.id}`}
                checked={selected.has(option.id)}
                disabled={atLimit && !selected.has(option.id)}
                onCheckedChange={() => onToggle(option.id)}
              />
              <span className="text-sm text-foreground">{option.name}</span>
            </label>
          ))}
          {unavailable.map((id) => (
            <label key={id} className={rowClassName}>
              <Checkbox
                data-testid={`${testIdPrefix}-option-${id}`}
                checked
                onCheckedChange={() => onToggle(id)}
              />
              <span className="text-sm text-muted-foreground">{t("common:unavailable")}</span>
            </label>
          ))}
        </div>
      )}
    </div>
  );
}
