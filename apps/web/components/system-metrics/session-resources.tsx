"use client";

import { useState, type ComponentPropsWithRef } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import {
  Drawer,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@kandev/ui/drawer";
import { Popover, PopoverContent, PopoverTrigger } from "@kandev/ui/popover";
import { COMPOSER_STATUS_ACTION_CLASS } from "@/components/task/chat/composer-status-item";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useSessionResources } from "@/hooks/use-session-resources";
import type { SessionResourceFrame } from "@/lib/types/session-resources";
import { cn } from "@/lib/utils";
import { SessionResourceDetails, useResourceFormat } from "./session-resource-details";
import { CPU_TONE, MEMORY_TONE, UsageRing, usageTone, useMetricLabels } from "./usage-graphics";

/** A ring needs a capacity; without one the absolute value is shown instead. */
function Meter({
  label,
  value,
  capacity,
  text,
  className,
}: {
  label: string;
  value: number | null | undefined;
  capacity: number | null | undefined;
  text: string;
  className: string;
}) {
  return (
    <span className="inline-flex items-center gap-1">
      {label && <span className="text-muted-foreground">{label}</span>}
      {value != null && capacity ? (
        <>
          <UsageRing share={value / capacity} tone={usageTone(value / capacity, className)} />
          <span className="hidden tabular-nums text-foreground md:inline">
            {Math.round((value / capacity) * 100)}%
          </span>
        </>
      ) : (
        <span className="tabular-nums">{text}</span>
      )}
    </span>
  );
}

function Meters({ frame }: { frame: SessionResourceFrame | undefined }) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  const labels = useMetricLabels();
  if (!frame?.available) {
    return (
      <span>
        {frame ? t("task:sessionResourcesUnavailable") : t("task:sessionResourcesWaiting")}
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-2.5">
      <Meter
        label={labels.cpu}
        value={frame.totals.cpu_cores}
        capacity={frame.cpu_capacity_cores}
        text={format.cores(frame.totals.cpu_cores)}
        className={CPU_TONE}
      />
      <Meter
        label={labels.memory}
        value={frame.totals.memory_bytes}
        capacity={frame.memory_limit_bytes}
        text={format.bytes(frame.totals.memory_bytes)}
        className={MEMORY_TONE}
      />
    </span>
  );
}

function MeterButton({
  frame,
  className,
  ...props
}: ComponentPropsWithRef<"button"> & { frame: SessionResourceFrame | undefined }) {
  const { t } = useTranslation();
  const format = useResourceFormat();
  const label = frame?.available
    ? t("task:sessionResourcesSummary", {
        cpu: format.cores(frame.totals.cpu_cores),
        ram: format.bytes(frame.totals.memory_bytes),
      })
    : t("task:sessionResources");
  return (
    <button
      type="button"
      aria-label={label}
      data-testid="session-resources"
      className={cn(COMPOSER_STATUS_ACTION_CLASS, className)}
      {...props}
    >
      <Meters frame={frame} />
    </button>
  );
}

export function SessionResources({
  sessionId,
  detailActive,
}: {
  sessionId: string;
  detailActive: boolean;
}) {
  const { t } = useTranslation();
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const [open, setOpen] = useState(false);
  const [hovered, setHovered] = useState(false);
  const [focused, setFocused] = useState(false);
  const { shown, frame } = useSessionResources({
    sessionId,
    detailActive,
    inspecting: open,
    holding: hovered || focused,
  });
  if (!shown) return null;
  const trigger = (
    <MeterButton
      frame={frame}
      onPointerEnter={() => setHovered(true)}
      onPointerLeave={() => setHovered(false)}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
    />
  );
  if (isMobile || !isFinePointer) {
    return (
      <Drawer open={open} onOpenChange={setOpen}>
        <DrawerTrigger asChild>{trigger}</DrawerTrigger>
        <DrawerContent>
          <DrawerHeader>
            <DrawerTitle>{t("task:sessionResourcesThisSession")}</DrawerTitle>
            <DrawerDescription className="sr-only">{t("task:sessionResources")}</DrawerDescription>
          </DrawerHeader>
          <div className="min-h-0 overflow-y-auto px-4">
            <SessionResourceDetails frame={frame} />
          </div>
          <DrawerFooter>
            <DrawerClose asChild>
              <Button variant="outline" className="min-h-11 cursor-pointer">
                {t("task:sessionResourcesClose")}
              </Button>
            </DrawerClose>
          </DrawerFooter>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent
        align="start"
        className="w-auto min-w-72 max-w-[min(50rem,calc(100vw-2rem))] gap-2.5 p-3"
      >
        <div className="flex items-center justify-between">
          <p className="text-sm font-medium">{t("task:sessionResourcesThisSession")}</p>
          <span className="text-xs text-muted-foreground">
            {t("task:sessionResourcesLastMinutes", { minutes: 5 })}
          </span>
        </div>
        <SessionResourceDetails frame={frame} />
      </PopoverContent>
    </Popover>
  );
}
