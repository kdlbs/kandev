"use client";

import {
  useState,
  type ComponentPropsWithRef,
  type MouseEvent,
  type PointerEvent,
  type ReactNode,
} from "react";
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
import { useHoverPopover } from "@/components/integrations/use-hover-popover";
import { useMetricDisplay } from "@/components/system-metrics/usage-graphics";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useSessionResources } from "@/hooks/use-session-resources";
import { openTaskManager } from "@/lib/state/task-manager-dialog";
import type { ResolvedMetricDisplay } from "@/lib/system-metric-display";
import type { SessionResourceFrame } from "@/lib/types/session-resources";
import { cn } from "@/lib/utils";
import {
  SessionResourceDetails,
  SessionResourceDetailsView,
  useResourceFormat,
  type SessionResourceTrends,
} from "./session-resource-details";
import {
  CPU_TONE,
  MEMORY_TONE,
  MetricIndicatorGlyph,
  UsageRing,
  usageTone,
} from "./usage-graphics";

const HOVER_OPEN_DELAY_MS = 300;
const HOVER_CLOSE_DELAY_MS = 150;

export type SessionMeterDisplay = Pick<
  ResolvedMetricDisplay,
  "indicator" | "rings" | "labels" | "sessionDetailsTrigger"
>;

/** A ring needs a capacity; without one the absolute value is shown instead. */
function Meter({
  metricId,
  label,
  value,
  capacity,
  text,
  tone,
  indicator,
  rings,
}: {
  metricId: string;
  label: string;
  value: number | null | undefined;
  capacity: number | null | undefined;
  text: string;
  tone: string;
  indicator: SessionMeterDisplay["indicator"];
  rings: boolean;
}) {
  const shared = value != null && capacity;
  const percent = shared ? Math.round((value / capacity) * 100) : null;
  return (
    <span className="inline-flex items-center gap-1">
      <MetricIndicatorGlyph
        id={metricId}
        label={label}
        indicator={indicator}
        iconClassName="size-3.5"
      />
      {shared ? (
        <>
          {rings && <UsageRing share={value / capacity} tone={usageTone(value / capacity, tone)} />}
          <span className={cn("tabular-nums text-foreground", rings && "hidden md:inline")}>
            {percent}%
          </span>
        </>
      ) : (
        <span className="tabular-nums">{text}</span>
      )}
    </span>
  );
}

function Meters({
  frame,
  display,
}: {
  frame: SessionResourceFrame | undefined;
  display: SessionMeterDisplay;
}) {
  const { t } = useTranslation();
  const format = useResourceFormat();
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
        metricId="cpu_percent"
        label={display.labels.cpu}
        value={frame.totals.cpu_cores}
        capacity={frame.cpu_capacity_cores}
        text={format.cores(frame.totals.cpu_cores)}
        tone={CPU_TONE}
        indicator={display.indicator}
        rings={display.rings}
      />
      <Meter
        metricId="memory_percent"
        label={display.labels.memory}
        value={frame.totals.memory_bytes}
        capacity={frame.memory_limit_bytes}
        text={format.bytes(frame.totals.memory_bytes)}
        tone={MEMORY_TONE}
        indicator={display.indicator}
        rings={display.rings}
      />
    </span>
  );
}

function MeterButton({
  frame,
  display,
  className,
  ...props
}: ComponentPropsWithRef<"button"> & {
  frame: SessionResourceFrame | undefined;
  display: SessionMeterDisplay;
}) {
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
      <Meters frame={frame} display={display} />
    </button>
  );
}

function byPointer(handler: (event: PointerEvent) => void) {
  return (event: PointerEvent) => {
    if (event.pointerType !== "touch") handler(event);
  };
}

function SessionDetailsDrawer({
  open,
  onOpenChange,
  trigger,
  details,
  onOpenProcesses,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger: ReactNode;
  details: ReactNode;
  onOpenProcesses?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Drawer open={open} onOpenChange={onOpenChange}>
      <DrawerTrigger asChild>{trigger}</DrawerTrigger>
      <DrawerContent>
        <DrawerHeader>
          <DrawerTitle>{t("task:sessionResourcesThisSession")}</DrawerTitle>
          <DrawerDescription className="sr-only">{t("task:sessionResources")}</DrawerDescription>
        </DrawerHeader>
        <div className="min-h-0 overflow-y-auto px-4">{details}</div>
        <DrawerFooter>
          {onOpenProcesses && (
            <Button
              type="button"
              variant="outline"
              className="min-h-11 cursor-pointer"
              onClick={onOpenProcesses}
            >
              {t("system:taskManagerOpen")}
            </Button>
          )}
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

function SessionDetailsPopover({
  open,
  onOpenChange,
  trigger,
  details,
  contentHoverProps,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  trigger: ReactNode;
  details: ReactNode;
  contentHoverProps: ComponentPropsWithRef<typeof PopoverContent>;
}) {
  const { t } = useTranslation();
  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>{trigger}</PopoverTrigger>
      <PopoverContent
        align="start"
        className="w-auto min-w-72 max-w-[min(50rem,calc(100vw-2rem))] gap-2.5 p-3"
        {...contentHoverProps}
      >
        <div className="flex items-center justify-between">
          <p className="text-sm font-medium">{t("task:sessionResourcesThisSession")}</p>
          <span className="text-xs text-muted-foreground">
            {t("task:sessionResourcesLastMinutes", { minutes: 5 })}
          </span>
        </div>
        {details}
      </PopoverContent>
    </Popover>
  );
}

function sessionTriggerHoverProps(
  hoverEnabled: boolean,
  hover: ReturnType<typeof useHoverPopover>,
) {
  if (!hoverEnabled) return {};
  return {
    onPointerEnter: byPointer(hover.onTriggerEnter),
    onPointerLeave: byPointer(hover.onTriggerLeave),
    onBlur: hover.onTriggerLeave,
  };
}

/** Shared by the live composer control and the Appearance sample preview. */
export function SessionResourceMeter({
  frame,
  display,
  open,
  onOpenChange,
  onHoverChange,
  onFocusChange,
  detailTrends,
  onOpenProcesses,
}: {
  frame: SessionResourceFrame | undefined;
  display: SessionMeterDisplay;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onHoverChange?: (hovered: boolean) => void;
  onFocusChange?: (focused: boolean) => void;
  detailTrends?: SessionResourceTrends;
  onOpenProcesses?: () => void;
}) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touchDrawer = isMobile || !isFinePointer;
  const hoverEnabled = display.sessionDetailsTrigger === "hover" && !touchDrawer;
  const hover = useHoverPopover({
    openDelayMs: HOVER_OPEN_DELAY_MS,
    closeDelayMs: HOVER_CLOSE_DELAY_MS,
    disabled: !hoverEnabled,
    open,
    onOpenChange,
  });
  const hoverProps = sessionTriggerHoverProps(hoverEnabled, hover);
  const contentHoverProps = hoverEnabled
    ? { onPointerEnter: hover.onContentEnter, onPointerLeave: hover.onContentLeave }
    : {};
  const openFromClick = hoverEnabled
    ? (event: MouseEvent<HTMLButtonElement>) => {
        event.preventDefault();
        const touch = (event.nativeEvent as globalThis.PointerEvent).pointerType === "touch";
        hover.onOpenChange(touch ? !open : true);
      }
    : undefined;
  const trigger = (
    <MeterButton
      frame={frame}
      display={display}
      onClick={openFromClick}
      onPointerEnter={(event) => {
        onHoverChange?.(true);
        hoverProps.onPointerEnter?.(event);
      }}
      onPointerLeave={(event) => {
        onHoverChange?.(false);
        hoverProps.onPointerLeave?.(event);
      }}
      onFocus={() => onFocusChange?.(true)}
      onBlur={(event) => {
        onFocusChange?.(false);
        hoverProps.onBlur?.(event);
      }}
    />
  );
  const renderDetails = (showAction: boolean) =>
    detailTrends ? (
      <SessionResourceDetailsView
        frame={frame}
        trends={detailTrends}
        onOpenProcesses={showAction ? onOpenProcesses : undefined}
      />
    ) : (
      <SessionResourceDetails
        frame={frame}
        onOpenProcesses={showAction ? onOpenProcesses : undefined}
      />
    );
  if (touchDrawer) {
    return (
      <SessionDetailsDrawer
        open={open}
        onOpenChange={onOpenChange}
        trigger={trigger}
        details={renderDetails(false)}
        onOpenProcesses={onOpenProcesses}
      />
    );
  }
  return (
    <SessionDetailsPopover
      open={open}
      onOpenChange={hoverEnabled ? hover.onOpenChange : onOpenChange}
      trigger={trigger}
      details={renderDetails(true)}
      contentHoverProps={contentHoverProps}
    />
  );
}

export function SessionResources({
  sessionId,
  detailActive,
}: {
  sessionId: string;
  detailActive: boolean;
}) {
  const display = useMetricDisplay();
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
  return (
    <SessionResourceMeter
      frame={frame}
      display={display}
      open={open}
      onOpenChange={setOpen}
      onHoverChange={setHovered}
      onFocusChange={setFocused}
      onOpenProcesses={() => openTaskManager({ tab: "processes", sessionId })}
    />
  );
}

const SAMPLE_FRAME: SessionResourceFrame = {
  generation: 0,
  session_id: "sample-session",
  observed_at: "2026-12-30T12:00:00Z",
  interval_seconds: 5,
  available: true,
  cpu_capacity_cores: 4,
  memory_limit_bytes: 8 * 1024 ** 3,
  totals: {
    cpu_cores: 0.48,
    memory_bytes: 2.4 * 1024 ** 3,
    read_bytes_per_second: 0,
    write_bytes_per_second: 0,
  },
  workload: { cpu_cores: 0.48, memory_bytes: 2.4 * 1024 ** 3 },
};

const SAMPLE_END = Date.parse(SAMPLE_FRAME.observed_at);
const SAMPLE_TRENDS: SessionResourceTrends = {
  cpu: {
    points: [0.32, 0.4, 0.44, 0.48].map((value, index, all) => ({
      time: SAMPLE_END - (all.length - index) * 20_000,
      value,
    })),
    end: SAMPLE_END,
  },
  memory: {
    points: [2.0, 2.16, 2.28, 2.4].map((value, index, all) => ({
      time: SAMPLE_END - (all.length - index) * 20_000,
      value: value * 1024 ** 3,
    })),
    end: SAMPLE_END,
  },
};

/** Fixed sample readings using the live composer meter and details components. */
export function SessionResourcePreview({ display }: { display: SessionMeterDisplay }) {
  const [open, setOpen] = useState(false);
  return (
    <SessionResourceMeter
      frame={SAMPLE_FRAME}
      display={display}
      open={open}
      onOpenChange={setOpen}
      detailTrends={SAMPLE_TRENDS}
    />
  );
}
