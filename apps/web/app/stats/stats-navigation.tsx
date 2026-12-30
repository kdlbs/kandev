"use client";

import { Tabs, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import { useTranslation } from "react-i18next";
import { usePathname, useRouter, useSearchParams } from "@/lib/routing/client-router";
import { cn } from "@kandev/ui/lib/utils";
import { RANGE_KEYS, type RangeKey } from "./stats-utils";
import { useOptionalAppStore } from "@/components/state-provider";

export const RANGE_LABEL_KEYS: Record<RangeKey, string> = {
  week: "stats:rangeLastWeek",
  month: "stats:rangeLastMonth",
  all: "stats:rangeAllTime",
};

const SECTION_PATHS: Record<string, string> = {
  overview: "/stats",
  "token-usage": "/stats/token-usage",
  workflows: "/stats/workflows",
};

const TAB_CLASS = "h-11 cursor-pointer px-3 text-xs md:h-6 md:px-2 pointer-coarse:min-h-11";

type StatsNavigationProps = {
  className?: string;
};

export function StatsNavigation({ className }: StatsNavigationProps) {
  const { t } = useTranslation();
  const pathname = usePathname();
  const router = useRouter();
  const searchParams = useSearchParams();
  const usageHistoryEnabled = useOptionalAppStore((state) => state.features.usageHistory, false);
  const activeSection =
    Object.keys(SECTION_PATHS).find((section) => SECTION_PATHS[section] === pathname) ?? "overview";

  const navigate = (section: string) => {
    const href = SECTION_PATHS[section] ?? "/stats";
    const query = searchParams.toString();
    router.push(query ? `${href}?${query}` : href, { scroll: false });
  };

  return (
    <Tabs
      value={activeSection}
      onValueChange={navigate}
      className={className}
      aria-label={t("stats:statisticsSections")}
    >
      <TabsList
        className="h-11 shrink-0 max-md:min-h-11 md:h-7 pointer-coarse:min-h-11"
        variant="line"
      >
        <TabsTrigger value="overview" className={TAB_CLASS}>
          {t("stats:overview")}
        </TabsTrigger>
        {usageHistoryEnabled ? (
          <TabsTrigger value="token-usage" className={TAB_CLASS}>
            {t("stats:tokenUsage")}
          </TabsTrigger>
        ) : null}
        <TabsTrigger value="workflows" className={TAB_CLASS}>
          {t("stats:workflows.tab")}
        </TabsTrigger>
      </TabsList>
    </Tabs>
  );
}

type StatsRangeToggleProps = {
  range: RangeKey;
  onChange: (range: RangeKey) => void;
  className?: string;
};

export function StatsRangeToggle({ range, onChange, className }: StatsRangeToggleProps) {
  const { t } = useTranslation();
  return (
    <ToggleGroup
      type="single"
      value={range}
      onValueChange={(value) => {
        if (value) onChange(value as RangeKey);
      }}
      variant="outline"
      className={cn("shrink-0 max-md:items-stretch md:h-7 pointer-coarse:min-h-11", className)}
      aria-label={t("stats:dateRange")}
    >
      {RANGE_KEYS.map((key) => (
        <ToggleGroupItem
          key={key}
          value={key}
          className="cursor-pointer px-3 text-xs data-[state=on]:bg-muted data-[state=on]:text-foreground max-md:h-auto max-md:min-h-11 max-md:min-w-11 max-md:shrink max-md:whitespace-normal md:h-7 md:px-2 pointer-coarse:min-h-11 pointer-coarse:min-w-11"
        >
          {t(RANGE_LABEL_KEYS[key])}
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}
