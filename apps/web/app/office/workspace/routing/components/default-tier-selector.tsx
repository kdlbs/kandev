"use client";

import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import { IconChevronDown, IconX } from "@tabler/icons-react";
import { useState } from "react";
import { Button } from "@kandev/ui/button";
import { Drawer, DrawerClose, DrawerContent, DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { Tier } from "@/lib/state/slices/office/types";
import { useTranslation } from "react-i18next";

// Catalog keys, not copy — module scope freezes a `t()` at the boot locale. The
// `value`s are the wire `Tier` ids.
const TIER_OPTIONS: Array<{ value: Tier; labelKey: string; hintKey: string }> = [
  { value: "frontier", labelKey: "office:tierFrontier", hintKey: "office:tierFrontierHint" },
  { value: "balanced", labelKey: "office:tierBalanced", hintKey: "office:tierBalancedHint" },
  { value: "economy", labelKey: "office:tierEconomy", hintKey: "office:tierEconomyHint" },
];
const DEFAULT_TIER_LABEL_KEY = "office:defaultTier";

type Props = {
  value: Tier;
  onChange: (v: Tier) => void;
  disabled?: boolean;
};

export function DefaultTierSelector({ value, onChange, disabled }: Props) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [open, setOpen] = useState(false);
  const selectedOption = TIER_OPTIONS.find((option) => option.value === value);

  if (isMobile) {
    return (
      <div className="rounded-lg border border-border p-4 space-y-3">
        <div>
          <p className="text-sm font-medium">{t(DEFAULT_TIER_LABEL_KEY)}</p>
          <p className="text-xs text-muted-foreground mt-0.5">
            {t("office:agentsInheritThisTierUnlessThey")}
          </p>
        </div>
        <Drawer open={open} onOpenChange={setOpen}>
          <Button
            type="button"
            variant="outline"
            disabled={disabled}
            aria-label={t(DEFAULT_TIER_LABEL_KEY)}
            data-testid="default-tier-mobile-trigger"
            onClick={() => setOpen(true)}
            className="w-full justify-between"
          >
            <span>{selectedOption ? t(selectedOption.labelKey) : t("office:tierBalanced")}</span>
            <IconChevronDown className="h-4 w-4" />
          </Button>
          <DrawerContent
            data-testid="default-tier-picker"
            aria-describedby={undefined}
            className="max-h-[calc(80dvh-env(safe-area-inset-bottom,0px))] overflow-hidden"
          >
            <div className="flex min-h-0 flex-col overflow-hidden rounded-xl bg-background">
              <DrawerHeader className="shrink-0 !flex-row items-center justify-between border-b px-4 py-3 text-left">
                <DrawerTitle>{t(DEFAULT_TIER_LABEL_KEY)}</DrawerTitle>
                <DrawerClose asChild>
                  <Button variant="ghost" size="icon" aria-label={t("common:close")}>
                    <IconX className="size-4" />
                  </Button>
                </DrawerClose>
              </DrawerHeader>
              <div className="min-h-0 overflow-y-auto p-4">
                <TierOptions
                  value={value}
                  disabled={disabled}
                  onChange={(next) => {
                    onChange(next);
                    setOpen(false);
                  }}
                  mobile
                />
              </div>
            </div>
          </DrawerContent>
        </Drawer>
      </div>
    );
  }

  return (
    <div className="rounded-lg border border-border p-4 space-y-3">
      <div>
        <p className="text-sm font-medium">{t(DEFAULT_TIER_LABEL_KEY)}</p>
        <p className="text-xs text-muted-foreground mt-0.5">
          {t("office:agentsInheritThisTierUnlessThey")}
        </p>
      </div>
      <TierOptions value={value} disabled={disabled} onChange={onChange} />
    </div>
  );
}

function TierOptions({
  value,
  disabled,
  onChange,
  mobile = false,
}: {
  value: Tier;
  disabled?: boolean;
  onChange: (tier: Tier) => void;
  mobile?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <ToggleGroup
      type="single"
      value={value}
      onValueChange={(next) => next && onChange(next as Tier)}
      disabled={disabled}
      className={mobile ? "flex flex-col items-stretch gap-2" : "justify-start"}
    >
      {TIER_OPTIONS.map((option) => (
        <ToggleGroupItem
          key={option.value}
          value={option.value}
          className={
            mobile
              ? "flex h-auto min-h-11 w-full flex-col items-start px-3 py-2 text-left"
              : "cursor-pointer flex h-auto flex-col items-center px-4 py-2"
          }
          title={t(option.hintKey)}
        >
          <span className="text-sm">{t(option.labelKey)}</span>
          <span className="text-[10px] text-muted-foreground">{t(option.hintKey)}</span>
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}
