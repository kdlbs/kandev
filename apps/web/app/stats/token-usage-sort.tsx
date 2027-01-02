"use client";

import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { useTranslation } from "react-i18next";
import type { SortDirection, TokenUsageSortKey, TokenUsageView } from "./token-usage-utils";

type SortControlProps = {
  view: TokenUsageView;
  sortKey: TokenUsageSortKey;
  sortDirection: SortDirection;
  onSort: (key: TokenUsageSortKey, direction?: SortDirection) => void;
};

/** The column name of the first table column. */
export const TOKEN_USAGE_ENTRY_LABEL_KEYS: Record<TokenUsageView, string> = {
  models: "stats:modelColumn",
  agents: "stats:agentFilter",
  tasks: "stats:taskColumn",
  sessions: "stats:sessionColumn",
  daily: "stats:bucketDay",
  monthly: "stats:bucketMonth",
};

export function entrySortKey(view: TokenUsageView): TokenUsageSortKey {
  return view === "daily" || view === "monthly" ? "period" : "label";
}

/** Phones have no column headers, so the sort order is a select beside the filters. */
export function MobileSortControl({ view, sortKey, sortDirection, onSort }: SortControlProps) {
  const { t } = useTranslation();
  const options: Array<{ key: TokenUsageSortKey; label: string }> = [
    { key: "cost_subcents", label: t("stats:cost") },
    { key: "total_tokens", label: t("stats:totalTokens") },
    { key: entrySortKey(view), label: t(TOKEN_USAGE_ENTRY_LABEL_KEYS[view]) },
  ];
  return (
    <Select
      value={`${sortKey}:${sortDirection}`}
      onValueChange={(value) => {
        const [key, direction] = value.split(":") as [TokenUsageSortKey, SortDirection];
        onSort(key, direction);
      }}
    >
      <SelectTrigger className="max-w-36 md:hidden" aria-label={t("stats:usageSort")}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {(["desc", "asc"] as const).flatMap((direction) =>
          options.map((option) => (
            <SelectItem key={`${option.key}:${direction}`} value={`${option.key}:${direction}`}>
              {option.label} {direction === "desc" ? "↓" : "↑"}
            </SelectItem>
          )),
        )}
      </SelectContent>
    </Select>
  );
}
