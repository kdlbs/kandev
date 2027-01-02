"use client";

import type { MouseEvent, ReactNode } from "react";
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
import { IconArrowDown, IconArrowUp, IconChevronLeft, IconChevronRight } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import type { TokenUsageMetrics } from "@/lib/types/http";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";
import { StatValue } from "./stat-value";
import { formatMoneySubcents, formatUsageCount, formatUsageShare } from "./stats-format";
import { UsageRowIdentity } from "./token-usage-details";
import { usageRowLabel } from "./token-usage-metadata";
import { entrySortKey, TOKEN_USAGE_ENTRY_LABEL_KEYS } from "./token-usage-sort";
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
  usageCostShare,
} from "./token-usage-series";
import { usageEntryColorClass } from "./usage-entry-colors";

export type TokenUsageTablesProps = {
  rows: TokenUsageAggregate[];
  totals: TokenUsageMetrics;
  view: TokenUsageView;
  onSort: (key: TokenUsageSortKey, direction?: SortDirection) => void;
  sortKey: TokenUsageSortKey;
  sortDirection: SortDirection;
  hasMore: boolean;
  totalRows: number;
  offset: number;
  limit: number;
  onPageChange: (offset: number) => void;
  entryColors: ReadonlyMap<string, number>;
  selectedRowKey?: string | null;
  onSelectRow?: (row: TokenUsageAggregate, trigger: HTMLButtonElement) => void;
};

type UsageRowProps = {
  row: TokenUsageAggregate;
  view: TokenUsageView;
  totals: TokenUsageMetrics;
  colorIndex?: number;
  selected: boolean;
  onSelect: (trigger: HTMLButtonElement) => void;
};

/** The shares leave first when the details panel narrows the table. */
const WIDE_TABLE_CELL = "hidden @lg:table-cell";

export function TokenUsageTables(props: TokenUsageTablesProps) {
  const rowProps = (row: TokenUsageAggregate): UsageRowProps => ({
    row,
    view: props.view,
    totals: props.totals,
    colorIndex: usageRowColorIndex(row, props.view, props.entryColors),
    selected: props.selectedRowKey === row.key,
    onSelect: (trigger) => props.onSelectRow?.(row, trigger),
  });
  return (
    <div className="space-y-3">
      <div className="@container hidden min-w-0 md:block">
        <DesktopUsageTable {...props} rowProps={rowProps} />
      </div>
      <div className="divide-y border-t md:hidden">
        {props.rows.map((row) => (
          <MobileUsageRow key={row.key} {...rowProps(row)} />
        ))}
        <MobileTotals totals={props.totals} />
      </div>
      {(props.hasMore || props.offset > 0) && <UsagePagination {...props} />}
    </div>
  );
}

function DesktopUsageTable({
  rowProps,
  ...props
}: TokenUsageTablesProps & { rowProps: (row: TokenUsageAggregate) => UsageRowProps }) {
  const { t } = useTranslation();
  const sort = {
    activeKey: props.sortKey,
    direction: props.sortDirection,
    onSort: props.onSort,
  };
  return (
    <Table data-testid="token-usage-table">
      <TableHeader>
        <TableRow className="hover:bg-transparent">
          <SortableHead
            {...sort}
            label={t(TOKEN_USAGE_ENTRY_LABEL_KEYS[props.view])}
            sortKey={entrySortKey(props.view)}
          />
          <SortableHead {...sort} label={t("stats:cost")} sortKey="cost_subcents" numeric />
          <TableHead className={`w-[26%] text-right font-normal ${WIDE_TABLE_CELL}`}>
            {t("stats:costShare")}
          </TableHead>
          <TableHead className={`w-[14%] text-right font-normal ${WIDE_TABLE_CELL}`}>
            {t("stats:fromCache")}
          </TableHead>
          <SortableHead {...sort} label={t("stats:totalTokens")} sortKey="total_tokens" numeric />
        </TableRow>
      </TableHeader>
      <TableBody>
        {props.rows.map((row) => (
          <DesktopUsageRow key={row.key} {...rowProps(row)} />
        ))}
      </TableBody>
      <TableFooter className="bg-transparent font-semibold">
        <TableRow data-testid="token-usage-total-row" className="hover:bg-transparent">
          <TableCell>{t("stats:total")}</TableCell>
          <NumberCell>
            <StatValue value={costValue(props.totals)} />
          </NumberCell>
          <TableCell className={WIDE_TABLE_CELL} />
          <NumberCell wide>{formatUsageShare(cacheReadShare(props.totals))}</NumberCell>
          <NumberCell>
            <StatValue value={formatUsageCount(usageAmount(props.totals, "total_tokens"))} />
          </NumberCell>
        </TableRow>
      </TableFooter>
    </Table>
  );
}

function NumberCell({ children, wide = false }: { children: ReactNode; wide?: boolean }) {
  return (
    <TableCell className={`text-right tabular-nums ${wide ? WIDE_TABLE_CELL : ""}`}>
      {children}
    </TableCell>
  );
}

function DesktopUsageRow({ row, view, totals, colorIndex, selected, onSelect }: UsageRowProps) {
  const label = useRowLabel(row, view);
  const share = usageCostShare(row, totals);
  const selectRow = (event: MouseEvent<HTMLTableRowElement>) => {
    const trigger = event.currentTarget.querySelector("button");
    if (trigger) onSelect(trigger);
  };
  return (
    <TableRow
      data-testid="token-usage-row"
      aria-selected={selected}
      className="cursor-pointer aria-selected:bg-primary/15"
      onClick={selectRow}
    >
      <TableCell className="w-full max-w-0">
        <button
          type="button"
          className="flex min-w-0 max-w-full cursor-pointer items-center rounded-sm text-left outline-none focus-visible:ring-2 focus-visible:ring-ring pointer-coarse:min-h-11"
          aria-pressed={selected}
          aria-label={label}
        >
          <UsageRowIdentity row={row} view={view} link={false} colorIndex={colorIndex} />
        </button>
      </TableCell>
      <NumberCell>
        <StatValue value={costValue(row)} inert />
      </NumberCell>
      <NumberCell wide>
        <span className="flex items-center justify-end gap-3">
          {share !== null && <ShareBar share={share} colorIndex={colorIndex} />}
          <span className="min-w-10">{formatUsageShare(share)}</span>
        </span>
      </NumberCell>
      <NumberCell wide>{formatUsageShare(cacheReadShare(row))}</NumberCell>
      <NumberCell>
        <StatValue value={formatUsageCount(usageAmount(row, "total_tokens"))} inert />
      </NumberCell>
    </TableRow>
  );
}

function ShareBar({ share, colorIndex }: { share: number; colorIndex?: number }) {
  return (
    <span className="h-1 w-16 shrink-0 overflow-hidden rounded-full bg-muted" aria-hidden="true">
      <span
        className={`block h-full rounded-full ${colorIndex === undefined ? "bg-primary" : usageEntryColorClass(colorIndex)}`}
        style={{ width: `${Math.min(100, share * 100)}%` }}
      />
    </span>
  );
}

function useRowLabel(row: TokenUsageAggregate, view: TokenUsageView): string {
  const { t } = useTranslation();
  const unavailable = t("common:unavailable");
  return t("stats:usageRowDetailsLabel", {
    label: usageRowLabel(row, view, t),
    cost: formatCost(usageAmount(row, "cost_subcents"), row.currency, unavailable),
    tokens: formatTokens(usageAmount(row, "total_tokens"), unavailable),
  });
}

function useTokensAndCache(metrics: TokenUsageMetrics): string {
  const { t } = useTranslation();
  const tokens = t("stats:tokensAmount", {
    amount: formatUsageCount(usageAmount(metrics, "total_tokens")).short,
  });
  const share = cacheReadShare(metrics);
  if (share === null) return tokens;
  return t("stats:tokensAndCache", { tokens, share: formatUsageShare(share) });
}

function MobileUsageRow({ row, view, totals, colorIndex, selected, onSelect }: UsageRowProps) {
  const label = useRowLabel(row, view);
  const summary = useTokensAndCache(row);
  return (
    <button
      type="button"
      className="flex w-full min-w-0 cursor-pointer items-center gap-2 py-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring aria-pressed:bg-primary/15"
      data-testid="token-usage-mobile-row"
      data-agent-id={view === "agents" ? row.agent : undefined}
      aria-pressed={selected}
      aria-label={label}
      onClick={(event) => onSelect(event.currentTarget)}
    >
      <span className="min-w-0 flex-1">
        <span className="flex min-w-0 text-sm">
          <UsageRowIdentity row={row} view={view} link={false} colorIndex={colorIndex} />
        </span>
        <span
          className={`mt-0.5 block text-xs text-muted-foreground ${colorIndex === undefined ? "" : "pl-4"}`}
        >
          {summary}
        </span>
      </span>
      <span className="shrink-0 text-right tabular-nums">
        <span className="block text-sm">{costValue(row).short}</span>
        <span className="mt-0.5 block text-xs text-muted-foreground">
          {formatUsageShare(usageCostShare(row, totals))}
        </span>
      </span>
      <IconChevronRight className="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
    </button>
  );
}

function MobileTotals({ totals }: { totals: TokenUsageMetrics }) {
  const { t } = useTranslation();
  const summary = useTokensAndCache(totals);
  return (
    <div
      className="flex min-w-0 items-start justify-between gap-3 py-2.5 pr-6"
      data-testid="token-usage-mobile-totals"
    >
      <span className="min-w-0">
        <span className="block text-sm font-semibold">{t("stats:total")}</span>
        <span className="mt-0.5 block text-xs text-muted-foreground">{summary}</span>
      </span>
      <StatValue
        value={costValue(totals)}
        className="shrink-0 text-sm font-semibold tabular-nums"
      />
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
  const Arrow = direction === "asc" ? IconArrowUp : IconArrowDown;
  return (
    <TableHead
      className={`font-normal ${numeric ? "w-[15%] text-right" : ""}`}
      aria-sort={active ? `${direction}ending` : "none"}
    >
      <button
        type="button"
        className="inline-flex min-h-7 cursor-pointer items-center gap-1 rounded-sm outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring pointer-coarse:min-h-11"
        onClick={() => onSort(sortKey)}
      >
        {label}
        {active && <Arrow className="size-3" aria-hidden="true" />}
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
        className="cursor-pointer"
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
        className="cursor-pointer"
        onClick={() => onPageChange(offset + limit)}
        disabled={!hasMore}
      >
        <IconChevronRight />
      </Button>
    </div>
  );
}

function costValue(metrics: TokenUsageMetrics) {
  return formatMoneySubcents(usageAmount(metrics, "cost_subcents") ?? "", metrics.currency);
}

export function usageRowColorIndex(
  row: TokenUsageAggregate,
  view: TokenUsageView,
  colors: ReadonlyMap<string, number>,
): number | undefined {
  if (view === "agents") return colors.get(tokenUsageAgentEntryKey(row.agent));
  return view === "models" ? colors.get(tokenUsageEntryKey(row)) : undefined;
}
