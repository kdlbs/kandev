"use client";

import { memo, useCallback, useEffect, useId, useRef, useState } from "react";
import { IconInfoCircle } from "@tabler/icons-react";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "@kandev/ui/tooltip";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { useSessionContextWindow } from "@/hooks/domains/session/use-session-context-window";
import type { ContextWindowEntry } from "@/lib/state/store";
import type { ContextCompactionReporting } from "@/lib/state/slices/session-runtime/types";
import { useClarificationEscapeGuard } from "@/hooks/use-clarification-escape-guard";

type TokenUsageDisplayProps = {
  sessionId: string | null;
  detailActive?: boolean;
  className?: string;
  variant?: "indicator" | "row";
};

/**
 * A context-window report is only trustworthy when we have a positive window
 * size and usage that does not exceed it. `used > size` is impossible for a
 * real window, so it means the agent (via the ACP bridge) reported a stale or
 * wrong `size` (for example, usage and window metadata from different turns).
 * In that case we hide the indicator instead of showing a confusing >100%.
 * `used === size` (exactly full) is valid and still renders.
 */
export function isContextWindowReliable(size: number, used: number): boolean {
  return size > 0 && used <= size;
}

function formatNumber(num: number): string {
  if (num >= 1_000_000) {
    return `${(num / 1_000_000).toFixed(1)}M`;
  }
  if (num >= 1_000) {
    return `${(num / 1_000).toFixed(1)}K`;
  }
  return num.toLocaleString();
}

function getCircleColor(efficiency: number): string {
  if (efficiency >= 90) return "text-yellow-500";
  if (efficiency >= 75) return "text-yellow-300";
  if (efficiency >= 50) return "text-blue-500";
  return "text-blue-300";
}

function usePinnableTooltip() {
  const [open, setOpen] = useState(false);
  const pinnedRef = useRef(false);
  const triggerRef = useRef<HTMLButtonElement>(null);

  const escapeGuard = useCallback(
    (event: KeyboardEvent) => event.key === "Escape" && pinnedRef.current,
    [],
  );
  // Radix dialogs inspect Escape during document capture, before the
  // document-bubble listener below can close the pinned tooltip.
  useClarificationEscapeGuard(escapeGuard);

  useEffect(() => {
    const closePinnedTooltip = () => {
      pinnedRef.current = false;
      setOpen(false);
    };
    const closeOnOutsidePointer = (event: PointerEvent) => {
      if (!pinnedRef.current || !(event.target instanceof Node)) return;
      if (
        triggerRef.current?.contains(event.target) ||
        (event.target instanceof Element && event.target.closest('[data-slot="tooltip-content"]'))
      ) {
        return;
      }
      closePinnedTooltip();
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key !== "Escape" || !pinnedRef.current) return;
      // Claim the key here: once the pinned tooltip is closed, nothing
      // further up the tree (e.g. a clarification panel's own
      // Escape-collapses handler) should also react to the same keypress.
      event.preventDefault();
      event.stopPropagation();
      closePinnedTooltip();
    };

    document.addEventListener("pointerdown", closeOnOutsidePointer);
    document.addEventListener("keydown", closeOnEscape);
    return () => {
      document.removeEventListener("pointerdown", closeOnOutsidePointer);
      document.removeEventListener("keydown", closeOnEscape);
    };
  }, []);

  return {
    open,
    triggerRef,
    onOpenChange: (nextOpen: boolean) => {
      if (!nextOpen && pinnedRef.current) return;
      setOpen(nextOpen);
    },
    onTriggerClick: () => {
      pinnedRef.current = !pinnedRef.current;
      setOpen(pinnedRef.current);
    },
  };
}

function ContextWindowRing({ usagePercent }: { usagePercent: number }) {
  const radius = 10;
  const strokeWidth = 2.5;
  const circumference = 2 * Math.PI * radius;
  const strokeDashoffset = circumference * (1 - usagePercent / 100);

  return (
    <svg viewBox="0 0 24 24" className="size-5 -rotate-90" aria-hidden="true">
      <circle
        cx="12"
        cy="12"
        r={radius}
        fill="none"
        stroke="currentColor"
        strokeWidth={strokeWidth}
        className="text-muted"
      />
      <circle
        cx="12"
        cy="12"
        r={radius}
        fill="none"
        stroke="currentColor"
        strokeWidth={strokeWidth}
        strokeLinecap="round"
        strokeDasharray={circumference}
        strokeDashoffset={strokeDashoffset}
        className={cn(
          getCircleColor(usagePercent),
          "transition-[stroke-dashoffset] duration-300 ease-out",
        )}
      />
    </svg>
  );
}

function ContextWindowSource({ source }: { source: "acp" | "api" | undefined }) {
  const { t } = useTranslation();
  const helpId = useId();
  const [helpOpen, setHelpOpen] = useState(false);
  const [touchMode, setTouchMode] = useState(false);
  const pointerDownRef = useRef(false);

  if (!source) return null;
  const description =
    source === "acp"
      ? "ACP is the active session's effective window, reported by the agent."
      : "API is the model's advertised maximum from the catalogue and is used when ACP omits the window.";

  return (
    <div className="group relative flex shrink-0 items-center gap-1 text-[10px] text-muted-foreground">
      <span>{t("task:source")}</span>
      <span className="font-medium text-foreground">{source.toUpperCase()}</span>
      <button
        type="button"
        aria-label={t("task:aboutContextWindowSource")}
        aria-describedby={helpId}
        aria-expanded={helpOpen}
        className="inline-flex size-6 cursor-help items-center justify-center text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring sm:size-4"
        onPointerDown={(event) => {
          pointerDownRef.current = true;
          if (event.pointerType !== "touch") setTouchMode(false);
        }}
        onTouchStart={() => {
          setTouchMode(true);
        }}
        onFocus={() => {
          if (!pointerDownRef.current) setHelpOpen(true);
        }}
        onBlur={() => {
          pointerDownRef.current = false;
          setHelpOpen(false);
        }}
        onClick={() => {
          pointerDownRef.current = false;
          setHelpOpen((open) => !open);
        }}
      >
        <IconInfoCircle className="h-3 w-3" />
      </button>
      <span
        id={helpId}
        role="tooltip"
        className={cn(
          "pointer-events-none absolute right-0 bottom-[calc(100%+0.375rem)] z-10 w-60 rounded-md border border-border bg-popover px-3 py-1.5 text-xs text-popover-foreground opacity-0 shadow-sm transition-opacity",
          !touchMode && "group-hover:opacity-100",
          helpOpen && "opacity-100",
        )}
      >
        {description}
      </span>
    </div>
  );
}

function compactionHelpKey(reporting: ContextCompactionReporting | undefined): string {
  if (!reporting || reporting.source !== "copilot_native") {
    return "common:contextCompactionCountHelp";
  }
  if (reporting.availability === "unavailable") {
    return "common:contextCompactionCountHelpUnavailable";
  }
  if (reporting.coverage === "partial") {
    return "common:contextCompactionCountHelpPartial";
  }
  return "common:contextCompactionCountHelpNative";
}

function compactionStatusKey(
  reporting: ContextCompactionReporting | undefined,
): string | undefined {
  if (!reporting || reporting.source !== "copilot_native") return undefined;
  if (reporting.availability === "unavailable") return "common:contextCompactionStatusUnavailable";
  if (reporting.coverage === "partial") return "common:contextCompactionStatusPartial";
  return undefined;
}

function ContextCompactionCount({
  count,
  reporting,
}: {
  count: number;
  reporting: ContextCompactionReporting | undefined;
}) {
  const { t } = useTranslation();
  const helpId = useId();
  const [helpOpen, setHelpOpen] = useState(false);
  const [touchMode, setTouchMode] = useState(false);
  const pointerDownRef = useRef(false);
  const statusKey = compactionStatusKey(reporting);

  return (
    <div
      className="flex min-h-6 items-center justify-between gap-3"
      data-testid="context-window-compactions-row"
    >
      <span className="text-[11px] text-muted-foreground">{t("common:contextCompactions")}</span>
      <div className="group relative flex shrink-0 items-center gap-1 text-[11px] text-muted-foreground">
        {statusKey && (
          <span
            className="rounded-sm border border-border px-1 text-[10px] uppercase tracking-wide"
            data-testid="context-window-compactions-status"
          >
            {t(statusKey)}
          </span>
        )}
        <span className="font-medium tabular-nums text-foreground">{count}</span>
        <button
          type="button"
          aria-label={t("common:aboutContextCompactionCount")}
          aria-describedby={helpId}
          aria-expanded={helpOpen}
          className="inline-flex size-6 cursor-help items-center justify-center text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring sm:size-4"
          onPointerDown={(event) => {
            pointerDownRef.current = true;
            if (event.pointerType !== "touch") setTouchMode(false);
          }}
          onTouchStart={() => {
            setTouchMode(true);
          }}
          onFocus={() => {
            if (!pointerDownRef.current) setHelpOpen(true);
          }}
          onBlur={() => {
            pointerDownRef.current = false;
            setHelpOpen(false);
          }}
          onClick={() => {
            pointerDownRef.current = false;
            setHelpOpen((open) => !open);
          }}
        >
          <IconInfoCircle className="h-3 w-3" />
        </button>
        <span
          id={helpId}
          role="tooltip"
          className={cn(
            "pointer-events-none absolute right-0 bottom-[calc(100%+0.375rem)] z-10 w-60 rounded-md border border-border bg-popover px-3 py-1.5 text-xs text-popover-foreground opacity-0 shadow-sm transition-opacity",
            !touchMode && "group-hover:opacity-100",
            helpOpen && "opacity-100",
          )}
        >
          {t(compactionHelpKey(reporting))}
        </span>
      </div>
    </div>
  );
}

export const TokenUsageDisplay = memo(function TokenUsageDisplay({
  sessionId,
  detailActive = true,
  className,
  variant,
}: TokenUsageDisplayProps) {
  const { t } = useTranslation();
  const contextWindow = useSessionContextWindow(sessionId, detailActive);

  if (!contextWindow) return null;

  const { size, used, state } = contextWindow;

  // Hide when there's no data yet (size 0), capacity is explicitly unknown,
  // or the report is impossible (used > size) — see isContextWindowReliable.
  if (state === "size_unknown" || !isContextWindowReliable(size, used)) return null;

  const usagePercent = (used / size) * 100;
  const pendingUsage = used === 0 || state === "used_unknown";

  const label = pendingUsage
    ? t("task:contextWindowNotMeasured")
    : t("task:contextWindowUsed", { percent: usagePercent.toFixed(0) });
  if (variant === "indicator") {
    return (
      <span className="pointer-events-none absolute inset-0 flex items-center justify-center [&>svg]:size-8">
        <ContextWindowRing usagePercent={usagePercent} />
        <span className="sr-only">{label}</span>
      </span>
    );
  }
  const ring = <ContextWindowRing usagePercent={usagePercent} />;
  const details = <UsageDetails contextWindow={contextWindow} />;
  if (variant === "row") {
    return <UsageRow className={className} label={label} ring={ring} details={details} />;
  }
  return <UsageButton className={className} label={label} ring={ring} details={details} />;
});

type UsageControlProps = {
  className?: string;
  label: string;
  ring: React.ReactNode;
  details: React.ReactNode;
};

function UsageRow({ className, label, ring, details }: UsageControlProps) {
  const [expanded, setExpanded] = useState(false);
  return (
    <>
      <button
        className={cn("flex cursor-pointer items-center rounded-md hover:bg-muted", className)}
        type="button"
        aria-expanded={expanded}
        onClick={() => setExpanded(!expanded)}
      >
        {ring}
        {label}
      </button>
      {expanded && <div className="rounded-md bg-muted/40 p-3 text-xs">{details}</div>}
    </>
  );
}

function UsageButton({ className, label, ring, details }: UsageControlProps) {
  const tooltip = usePinnableTooltip();
  return (
    // The UI wrapper defaults this to true; the source control must remain reachable inside.
    <TooltipProvider disableHoverableContent={false}>
      <Tooltip open={tooltip.open} onOpenChange={tooltip.onOpenChange}>
        <TooltipTrigger asChild>
          <button
            ref={tooltip.triggerRef}
            type="button"
            aria-label={label}
            aria-expanded={tooltip.open}
            onClick={tooltip.onTriggerClick}
            className={cn(
              "flex size-7 cursor-help items-center justify-center rounded-sm focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-ring sm:size-5",
              className,
            )}
          >
            {ring}
          </button>
        </TooltipTrigger>
        <TooltipContent side="top" className="pointer-events-auto">
          <div className="min-w-64 text-xs">{details}</div>
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}

function UsageDetails({ contextWindow }: { contextWindow: ContextWindowEntry }) {
  const { t } = useTranslation();
  const { size, used, state, source, compactionCount, compactionReporting } = contextWindow;
  const usagePercent = (used / size) * 100;
  const pendingUsage = used === 0 || state === "used_unknown";
  const usagePercentLabel = pendingUsage
    ? t("task:contextWindowUsagePendingPercent")
    : `${usagePercent.toFixed(0)}%`;
  const usageTokenLabel = pendingUsage
    ? t("task:contextWindowUsagePendingTokens", { size: formatNumber(size) })
    : t("task:contextWindowUsedTokens", {
        used: formatNumber(used),
        size: formatNumber(size),
      });

  return (
    <div className="space-y-2" data-testid="context-window-usage">
      <div className="flex items-baseline justify-between gap-6">
        <span className="text-[10px] font-medium uppercase text-muted-foreground">
          {t("task:contextWindow")}
        </span>
        <span className="text-base font-semibold tabular-nums text-foreground">
          {usagePercentLabel}
        </span>
      </div>
      <div
        className={cn("h-1.5 overflow-hidden rounded-full bg-muted", getCircleColor(usagePercent))}
      >
        <div
          className="h-full rounded-full bg-current transition-all duration-300 ease-out"
          style={{ width: `${usagePercent}%` }}
        />
      </div>
      <div
        className="flex min-h-6 items-center justify-between gap-3"
        data-testid="context-window-token-row"
      >
        <span className="text-[11px] tabular-nums text-muted-foreground">{usageTokenLabel}</span>
        <ContextWindowSource source={source} />
      </div>
      {pendingUsage && (
        <p className="text-[11px] text-muted-foreground" data-testid="context-window-usage-pending">
          {t("task:contextWindowUsagePendingExplain")}
        </p>
      )}
      <ContextCompactionCount count={compactionCount} reporting={compactionReporting} />
    </div>
  );
}
