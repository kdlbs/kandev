"use client";

import { IconChartBar, IconChevronDown, IconDotsVertical } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { PageShell } from "@/components/page-shell";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useTranslation } from "react-i18next";
import type { RangeKey } from "./stats-utils";
import { RANGE_KEYS } from "./stats-utils";
import { RANGE_LABEL_KEYS, StatsNavigation, StatsRangeToggle } from "./stats-navigation";

type StatsShellProps = {
  range: RangeKey;
  copied: boolean;
  copyDisabled: boolean;
  onRangeChange: (range: RangeKey) => void;
  onCopy: () => void;
  topbarTestId?: string;
  children: React.ReactNode;
};

function StatsRangeMenu({
  range,
  onChange,
}: {
  range: RangeKey;
  onChange: (range: RangeKey) => void;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="outline"
          className="phone-action cursor-pointer text-xs pointer-coarse:min-h-11 pointer-coarse:min-w-11"
          aria-label={`${t("stats:dateRange")}: ${t(RANGE_LABEL_KEYS[range])}`}
          data-testid="stats-range-menu-trigger"
        >
          {t(RANGE_LABEL_KEYS[range])}
          <IconChevronDown className="ml-1 h-3.5 w-3.5" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuLabel>{t("stats:dateRange")}</DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuRadioGroup
          value={range}
          onValueChange={(value) => {
            if (RANGE_KEYS.includes(value as RangeKey)) onChange(value as RangeKey);
          }}
        >
          {RANGE_KEYS.map((key) => (
            <DropdownMenuRadioItem
              key={key}
              value={key}
              className="min-h-11 cursor-pointer"
              data-testid={`stats-range-option-${key}`}
            >
              {t(RANGE_LABEL_KEYS[key])}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function StatsActionsMenu({
  copied,
  copyDisabled,
  onCopy,
}: {
  copied: boolean;
  copyDisabled: boolean;
  onCopy: () => void;
}) {
  const { t } = useTranslation();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="phone-action cursor-pointer pointer-coarse:min-h-11 pointer-coarse:min-w-11"
          aria-label={t("stats:statisticsActions")}
          data-testid="stats-actions-menu-trigger"
        >
          <IconDotsVertical className="h-4 w-4" aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem
          className="min-h-11 cursor-pointer"
          disabled={copyDisabled}
          onSelect={onCopy}
          data-testid="stats-copy-menu-item"
        >
          {copied ? t("stats:copied") : t("stats:copyStats")}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

export function StatsShell({
  range,
  copied,
  copyDisabled,
  onRangeChange,
  onCopy,
  topbarTestId = "stats-topbar",
  children,
}: StatsShellProps) {
  const { t } = useTranslation();
  const { isFullDesktop } = useResponsiveBreakpoint();

  return (
    <PageShell
      title={t("stats:statistics")}
      icon={<IconChartBar className="h-4 w-4" />}
      scroll="none"
      className="[@media(pointer:coarse)]:!h-12 [@media(pointer:coarse)]:!min-h-12"
      topbarTestId={topbarTestId}
      leftActions={isFullDesktop ? <StatsNavigation /> : undefined}
      actions={
        isFullDesktop ? (
          <>
            <StatsRangeToggle range={range} onChange={onRangeChange} />
            <Button
              type="button"
              variant="outline"
              className="cursor-pointer"
              onClick={onCopy}
              disabled={copyDisabled}
              data-testid="stats-copy-button"
            >
              {copied ? t("stats:copied") : t("stats:copyStats")}
            </Button>
          </>
        ) : (
          <>
            <StatsRangeMenu range={range} onChange={onRangeChange} />
            <StatsActionsMenu copied={copied} copyDisabled={copyDisabled} onCopy={onCopy} />
          </>
        )
      }
    >
      {!isFullDesktop && (
        <div className="shrink-0 border-b" data-testid="stats-mobile-navigation">
          <div className="mx-auto flex h-11 w-full max-w-7xl items-center px-3">
            <StatsNavigation />
          </div>
        </div>
      )}
      <div className="mx-auto flex min-h-0 min-w-0 w-full max-w-7xl flex-1 flex-col">
        {children}
      </div>
    </PageShell>
  );
}
