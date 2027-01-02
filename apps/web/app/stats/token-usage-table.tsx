"use client";

import { Button } from "@kandev/ui/button";
import {
  Table,
  TableBody,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from "@kandev/ui/table";
import {
  IconChevronDown,
  IconChevronLeft,
  IconChevronRight,
  IconChevronUp,
} from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TokenUsageMetrics } from "@/lib/types/http";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";
import { intlLocale } from "@/lib/i18n/formats";
import { UsageRowIdentity } from "./token-usage-details";
import { usageRowLabel } from "./token-usage-metadata";
import {
  formatCost,
  formatTokens,
  type SortDirection,
  type TokenUsageAggregate,
  type TokenUsageSortKey,
  type TokenUsageView,
} from "./token-usage-utils";
import {
  cacheReadShare,
  tokenUsageAgentEntryKey,
  tokenUsageEntryKey,
  usageShare,
} from "./token-usage-series";

export type TokenUsageTablesProps = {
  rows: TokenUsageAggregate[];
  totals: TokenUsageMetrics;
  view: TokenUsageView;
  unavailable: string;
  onSort: (key: TokenUsageSortKey, direction?: SortDirection) => void;
  sortKey: TokenUsageSortKey;
  sortDirection: SortDirection;
  viewLabels: Record<TokenUsageView, string>;
  hasMore: boolean;
  totalRows: number;
  offset: number;
  limit: number;
  onPageChange: (offset: number) => void;
  entryColors: ReadonlyMap<string, number>;
  selectedRowKey?: string | null;
  onSelectRow?: (row: TokenUsageAggregate, trigger: HTMLButtonElement) => void;
};

export function TokenUsageTables(props: TokenUsageTablesProps) {
  return (
    <div className="space-y-3">
      <div className="hidden min-w-0 overflow-x-auto md:block">
        <DesktopUsageTable {...props} />
      </div>
      <div className="space-y-2 md:hidden">
        <MobileSortControl
          view={props.view}
          sortKey={props.sortKey}
          sortDirection={props.sortDirection}
          onSort={props.onSort}
        />
        {props.rows.map((row) => (
          <MobileUsageRow
            key={row.key}
            row={row}
            view={props.view}
            totals={props.totals}
            unavailable={props.unavailable}
            colorIndex={entryColorIndex(row, props.view, props.entryColors)}
            selected={props.selectedRowKey === row.key}
            onSelect={(trigger) => props.onSelectRow?.(row, trigger)}
          />
        ))}
        <MobileTotals row={props.totals} unavailable={props.unavailable} />
      </div>
      <UsagePagination {...props} />
    </div>
  );
}

function DesktopUsageTable(props: TokenUsageTablesProps) {
  const { t } = useTranslation();
  return (
    <Table data-testid="token-usage-table">
      <TableHeader>
        <TableRow>
          <SortableHead
            label={props.viewLabels[props.view]}
            sortKey={props.view === "daily" || props.view === "monthly" ? "period" : "label"}
            activeKey={props.sortKey}
            direction={props.sortDirection}
            onSort={props.onSort}
          />
          {props.view === "agents" && <TableHead>{t("stats:modelCount")}</TableHead>}
          <SortableHead
            label={t("stats:cost")}
            sortKey="cost_subcents"
            activeKey={props.sortKey}
            direction={props.sortDirection}
            onSort={props.onSort}
            numeric
          />
          <TableHead className="text-right">{t("stats:costShare")}</TableHead>
          <TableHead className="text-right">{t("stats:cacheReadShare")}</TableHead>
          <SortableHead
            label={t("stats:totalTokens")}
            sortKey="total_tokens"
            activeKey={props.sortKey}
            direction={props.sortDirection}
            onSort={props.onSort}
            numeric
          />
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.rows.map((row) => (
          <DesktopUsageRow
            key={row.key}
            row={row}
            view={props.view}
            totals={props.totals}
            unavailable={props.unavailable}
            colorIndex={entryColorIndex(row, props.view, props.entryColors)}
            selected={props.selectedRowKey === row.key}
            onSelect={(trigger) => props.onSelectRow?.(row, trigger)}
          />
        ))}
      </TableBody>
      <TableFooter>
        <TableRow data-testid="token-usage-total-row">
          <TableCell className="font-medium" colSpan={props.view === "agents" ? 2 : 1}>
            {t("stats:allFilteredRecords")}
          </TableCell>
          <TableCell className="text-right tabular-nums">
            {formatCost(
              usageAmount(props.totals, "cost_subcents"),
              props.totals.currency,
              props.unavailable,
            )}
          </TableCell>
          <TableCell className="text-right tabular-nums">
            {formatShare(
              usageShare(
                usageAmount(props.totals, "cost_subcents"),
                usageAmount(props.totals, "cost_subcents"),
              ),
              props.unavailable,
            )}
          </TableCell>
          <TableCell className="text-right tabular-nums">
            {formatShare(cacheReadShare(props.totals), props.unavailable)}
          </TableCell>
          <TableCell className="text-right tabular-nums">
            {formatTokens(usageAmount(props.totals, "total_tokens"), props.unavailable)}
          </TableCell>
        </TableRow>
      </TableFooter>
    </Table>
  );
}

function DesktopUsageRow({
  row,
  view,
  totals,
  unavailable,
  colorIndex,
  selected,
  onSelect,
}: {
  row: TokenUsageAggregate;
  view: TokenUsageView;
  totals: TokenUsageMetrics;
  unavailable: string;
  colorIndex?: number;
  selected: boolean;
  onSelect: (trigger: HTMLButtonElement) => void;
}) {
  const { t } = useTranslation();
  return (
    <TableRow data-testid="token-usage-row" aria-selected={selected}>
      <TableCell>
        <button
          type="button"
          className="flex min-h-11 min-w-0 cursor-pointer items-center gap-2 text-left font-medium underline-offset-2 hover:underline md:min-h-7"
          aria-pressed={selected}
          aria-label={t("stats:usageRowDetailsLabel", {
            label: usageRowLabel(row, view, t),
            cost: formatCost(usageAmount(row, "cost_subcents"), row.currency, unavailable),
            tokens: formatTokens(usageAmount(row, "total_tokens"), unavailable),
          })}
          onClick={(event) => onSelect(event.currentTarget)}
        >
          <UsageRowIdentity row={row} view={view} link={false} colorIndex={colorIndex} />
        </button>
      </TableCell>
      {view === "agents" && (
        <TableCell className="tabular-nums">
          {formatTokens(row.model_count ?? null, unavailable)}
        </TableCell>
      )}
      <TableCell className="text-right tabular-nums">
        {formatCost(usageAmount(row, "cost_subcents"), row.currency, unavailable)}
      </TableCell>
      <TableCell className="text-right tabular-nums">
        {formatShare(costShare(row, totals), unavailable)}
      </TableCell>
      <TableCell className="text-right tabular-nums">
        {formatShare(cacheReadShare(row), unavailable)}
      </TableCell>
      <TableCell className="text-right tabular-nums">
        {formatTokens(usageAmount(row, "total_tokens"), unavailable)}
      </TableCell>
    </TableRow>
  );
}

function MobileSortControl({
  view,
  sortKey,
  sortDirection,
  onSort,
}: {
  view: TokenUsageView;
  sortKey: TokenUsageSortKey;
  sortDirection: SortDirection;
  onSort: (key: TokenUsageSortKey, direction?: SortDirection) => void;
}) {
  const { t } = useTranslation();
  let sortLabelKey: string = view;
  if (view === "daily") sortLabelKey = "days";
  if (view === "monthly") sortLabelKey = "months";
  const sortLabel = t(`stats:${sortLabelKey}`);
  const sortField: TokenUsageSortKey = view === "daily" || view === "monthly" ? "period" : "label";
  const options: Array<{ key: TokenUsageSortKey; label: string }> = [
    { key: sortField, label: sortLabel },
    { key: "total_tokens", label: t("stats:totalTokens") },
    { key: "cost_subcents", label: t("stats:cost") },
  ];
  return (
    <div className="flex items-center justify-end gap-2">
      <label htmlFor="token-usage-mobile-sort" className="text-xs text-muted-foreground">
        {t("stats:usageSort")}
      </label>
      <select
        id="token-usage-mobile-sort"
        className="h-11 rounded-sm border bg-background px-2 text-xs"
        value={`${sortKey}:${sortDirection}`}
        onChange={(event) => {
          const [key, direction] = event.target.value.split(":") as [
            TokenUsageSortKey,
            SortDirection,
          ];
          onSort(key, direction);
        }}
      >
        {options.map((option) => (
          <option key={`${option.key}:desc`} value={`${option.key}:desc`}>
            {option.label} ↓
          </option>
        ))}
        {options.map((option) => (
          <option key={`${option.key}:asc`} value={`${option.key}:asc`}>
            {option.label} ↑
          </option>
        ))}
      </select>
    </div>
  );
}

function MobileUsageRow({
  row,
  view,
  totals,
  unavailable,
  colorIndex,
  selected,
  onSelect,
}: {
  row: TokenUsageAggregate;
  view: TokenUsageView;
  totals: TokenUsageMetrics;
  unavailable: string;
  colorIndex?: number;
  selected: boolean;
  onSelect: (trigger: HTMLButtonElement) => void;
}) {
  const { t } = useTranslation();
  return (
    <button
      type="button"
      className={`block min-w-0 w-full cursor-pointer rounded-sm border p-3 text-left ${selected ? "border-primary bg-muted/40" : ""}`}
      data-testid="token-usage-mobile-row"
      aria-pressed={selected}
      aria-label={t("stats:usageRowDetailsLabel", {
        label: usageRowLabel(row, view, t),
        cost: formatCost(usageAmount(row, "cost_subcents"), row.currency, unavailable),
        tokens: formatTokens(usageAmount(row, "total_tokens"), unavailable),
      })}
      onClick={(event) => onSelect(event.currentTarget)}
    >
      <div className="flex min-w-0 items-start justify-between gap-3">
        <span className="flex min-w-0 items-center gap-2 text-sm font-medium">
          <UsageRowIdentity row={row} view={view} link={false} colorIndex={colorIndex} />
        </span>
        <span className="shrink-0 text-right text-xs tabular-nums">
          <span className="block font-medium">
            {formatCost(usageAmount(row, "cost_subcents"), row.currency, unavailable)}
          </span>
          <span className="block text-muted-foreground">
            {formatTokens(usageAmount(row, "total_tokens"), unavailable)}
          </span>
        </span>
      </div>
      {view === "agents" && (
        <div className="mt-2 text-xs text-muted-foreground">
          {t("stats:modelCount")}: {formatTokens(row.model_count ?? null, unavailable)}
        </div>
      )}
      <div className="mt-2 grid grid-cols-2 gap-2 text-xs text-muted-foreground">
        <span>
          {t("stats:costShare")}: {formatShare(costShare(row, totals), unavailable)}
        </span>
        <span>
          {t("stats:cacheReadShare")}: {formatShare(cacheReadShare(row), unavailable)}
        </span>
      </div>
      <span className="mt-1 block text-xs text-muted-foreground">{t("stats:usageDetails")}</span>
    </button>
  );
}

function MobileTotals({ row, unavailable }: { row: TokenUsageMetrics; unavailable: string }) {
  const { t } = useTranslation();
  return (
    <div
      className="grid grid-cols-2 gap-2 border-t px-1 pt-3 text-xs"
      data-testid="token-usage-mobile-totals"
    >
      <span className="col-span-2 font-medium">{t("stats:allFilteredRecords")}</span>
      <span>
        {t("stats:cost")}:{" "}
        {formatCost(usageAmount(row, "cost_subcents"), row.currency, unavailable)}
      </span>
      <span>
        {t("stats:cacheReadShare")}: {formatShare(cacheReadShare(row), unavailable)}
      </span>
      <span>
        {t("stats:totalTokens")}: {formatTokens(usageAmount(row, "total_tokens"), unavailable)}
      </span>
      <span>
        {t("stats:costShare")}:{" "}
        {formatShare(
          usageShare(usageAmount(row, "cost_subcents"), usageAmount(row, "cost_subcents")),
          unavailable,
        )}
      </span>
    </div>
  );
}

function SortableHead({
  label,
  sortKey,
  activeKey,
  direction,
  onSort,
  numeric = false,
}: {
  label: string;
  sortKey: TokenUsageSortKey;
  activeKey: TokenUsageSortKey;
  direction: SortDirection;
  onSort: (key: TokenUsageSortKey, direction?: SortDirection) => void;
  numeric?: boolean;
}) {
  const active = activeKey === sortKey;
  return (
    <TableHead
      className={numeric ? "text-right" : undefined}
      aria-sort={active ? `${direction}ending` : "none"}
    >
      <button
        type="button"
        className="inline-flex min-h-7 cursor-pointer items-center gap-1 [@media(pointer:coarse)]:min-h-11"
        onClick={() => onSort(sortKey)}
      >
        {label}
        {active &&
          (direction === "asc" ? (
            <IconChevronUp className="size-3" />
          ) : (
            <IconChevronDown className="size-3" />
          ))}
      </button>
    </TableHead>
  );
}

function UsagePagination({
  hasMore,
  totalRows,
  offset,
  limit,
  onPageChange,
}: Pick<TokenUsageTablesProps, "hasMore" | "totalRows" | "offset" | "limit" | "onPageChange">) {
  const { t } = useTranslation();
  const first = totalRows === 0 ? 0 : offset + 1;
  const last = Math.min(offset + limit, totalRows);
  return (
    <div className="flex items-center justify-end gap-2 text-xs text-muted-foreground">
      <span aria-live="polite">
        {t("stats:tokenUsagePageRange", { first, last, total: totalRows })}
      </span>
      <Button
        type="button"
        variant="outline"
        size="icon"
        aria-label={t("stats:previousPage")}
        className="h-11 w-11 cursor-pointer md:h-7 md:w-7"
        onClick={() => onPageChange(Math.max(0, offset - limit))}
        disabled={offset <= 0}
      >
        <IconChevronLeft />
      </Button>
      <Button
        type="button"
        variant="outline"
        size="icon"
        aria-label={t("stats:nextPage")}
        className="h-11 w-11 cursor-pointer md:h-7 md:w-7"
        onClick={() => onPageChange(offset + limit)}
        disabled={!hasMore}
      >
        <IconChevronRight />
      </Button>
    </div>
  );
}

function costShare(row: TokenUsageAggregate, totals: TokenUsageMetrics): number | null {
  if (!row.currency || row.currency === "mixed" || row.currency !== totals.currency) return null;
  return usageShare(usageAmount(row, "cost_subcents"), usageAmount(totals, "cost_subcents"));
}

function formatShare(value: number | null, unavailable: string): string {
  return value === null
    ? unavailable
    : new Intl.NumberFormat(intlLocale(), { style: "percent", maximumFractionDigits: 1 }).format(
        value,
      );
}

function entryColorIndex(
  row: TokenUsageAggregate,
  view: TokenUsageView,
  colors: ReadonlyMap<string, number>,
): number | undefined {
  if (view === "agents") return colors.get(tokenUsageAgentEntryKey(row.agent));
  return view === "models" ? colors.get(tokenUsageEntryKey(row)) : undefined;
}
