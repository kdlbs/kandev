"use client";

import type { PointerEvent } from "react";
import { useEffect, useMemo, useRef, useState } from "react";
import { IconCheck, IconCopy } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";
import { t } from "@/lib/i18n";

const COPIED_FEEDBACK_DURATION_MS = 1500;

type DebugOverlayProps = {
  title?: string;
  entries: Record<string, unknown>;
  copyKeys?: readonly string[];
  className?: string;
};

function formatValue(value: unknown): string {
  if (value === null) return "null";
  if (value === undefined) return "undefined";
  if (typeof value === "string") return value;
  if (typeof value === "number" || typeof value === "boolean") return String(value);
  try {
    return JSON.stringify(value);
  } catch {
    return String(value);
  }
}

export function formatDebugCopyText(
  entries: Record<string, unknown>,
  copyKeys: readonly string[],
): string {
  return copyKeys
    .filter((key) => Object.hasOwn(entries, key))
    .map((key) => `${key}: ${formatValue(entries[key])}`)
    .join("\n");
}

function CopyIdsButton({ copyText }: { copyText: string }) {
  const { t: translate } = useTranslation();
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!copied) return;
    const timeout = window.setTimeout(() => setCopied(false), COPIED_FEEDBACK_DURATION_MS);
    return () => window.clearTimeout(timeout);
  }, [copied]);

  const handleCopy = () => {
    void copyToClipboard(copyText).then((success) => {
      if (success) setCopied(true);
    });
  };

  const buttonText = translate(copied ? "task:copied2" : "common:copy");
  const stableLabel = translate("task:copyToClipboard");

  return (
    <>
      <button
        type="button"
        onPointerDown={(event) => event.stopPropagation()}
        onClick={handleCopy}
        aria-label={stableLabel}
        title={stableLabel}
        data-testid="debug-overlay-copy-ids"
        className="inline-flex h-5 cursor-pointer items-center gap-1 rounded border border-border/50 px-1.5 text-[10px] uppercase tracking-wide text-muted-foreground transition-colors hover:bg-muted/60 hover:text-foreground pointer-coarse:min-h-[32px]"
      >
        {copied ? (
          <IconCheck className="h-3 w-3 text-green-500" />
        ) : (
          <IconCopy className="h-3 w-3" />
        )}
        <span>{buttonText}</span>
      </button>
      <span role="status" className="sr-only">
        {copied ? translate("task:copied2") : ""}
      </span>
    </>
  );
}

export function DebugOverlay({
  title = t("common:debug"),
  entries,
  copyKeys,
  className,
}: DebugOverlayProps) {
  const [position, setPosition] = useState({ x: 0, y: 0 });
  const dragOffsetRef = useRef<{ x: number; y: number } | null>(null);

  const positionRef = useRef(position);
  useEffect(() => {
    positionRef.current = position;
  }, [position]);

  const containerRef = useRef<HTMLDivElement | null>(null);
  const [hasCentered, setHasCentered] = useState(false);

  const setContainerRef = (node: HTMLDivElement | null) => {
    containerRef.current = node;
    if (node && !hasCentered) {
      const rect = node.getBoundingClientRect();
      setPosition({
        x: Math.max(12, Math.round(window.innerWidth / 2 - rect.width / 2)),
        y: 24,
      });
      setHasCentered(true);
    }
  };

  const clampPosition = (x: number, y: number) => {
    if (!containerRef.current) {
      return { x, y };
    }
    const rect = containerRef.current.getBoundingClientRect();
    const maxX = Math.max(12, window.innerWidth - rect.width - 12);
    const maxY = Math.max(12, window.innerHeight - rect.height - 12);
    return {
      x: Math.min(Math.max(12, x), maxX),
      y: Math.min(Math.max(12, y), maxY),
    };
  };

  const displayEntries = useMemo(
    () =>
      Object.entries(entries).map(([key, value]) => ({
        key,
        value: formatValue(value),
      })),
    [entries],
  );

  const copyText = useMemo(
    () => (copyKeys?.length ? formatDebugCopyText(entries, copyKeys) : ""),
    [entries, copyKeys],
  );

  const handlePointerDown = (event: PointerEvent<HTMLDivElement>) => {
    dragOffsetRef.current = {
      x: event.clientX - positionRef.current.x,
      y: event.clientY - positionRef.current.y,
    };
    event.currentTarget.setPointerCapture(event.pointerId);
  };

  const handlePointerMove = (event: PointerEvent<HTMLDivElement>) => {
    if (!dragOffsetRef.current) return;
    const nextX = event.clientX - dragOffsetRef.current.x;
    const nextY = event.clientY - dragOffsetRef.current.y;
    setPosition(clampPosition(nextX, nextY));
  };

  const handlePointerUp = (event: PointerEvent<HTMLDivElement>) => {
    dragOffsetRef.current = null;
    event.currentTarget.releasePointerCapture(event.pointerId);
  };

  return (
    <div
      className={cn(
        "fixed z-50 min-w-[220px] max-w-[360px] rounded-lg border border-border bg-background/45 p-3 text-xs shadow-lg",
        className,
      )}
      style={{ left: position.x, top: position.y }}
      ref={setContainerRef}
    >
      <div
        className="flex items-center justify-between gap-2 cursor-move select-none border-b border-border/60 pb-2 mb-2 text-[11px] uppercase tracking-wide text-muted-foreground"
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerUp}
      >
        <span>{title}</span>
        <div className="flex items-center gap-2">
          {copyText ? <CopyIdsButton copyText={copyText} /> : null}
          <span className="text-[10px] opacity-70">drag</span>
        </div>
      </div>
      <div className="space-y-1">
        {displayEntries.map((entry) => (
          <div key={entry.key} className="flex justify-between gap-2">
            <span className="text-muted-foreground">{entry.key}</span>
            <span className="text-foreground text-right break-words">{entry.value}</span>
          </div>
        ))}
      </div>
    </div>
  );
}
