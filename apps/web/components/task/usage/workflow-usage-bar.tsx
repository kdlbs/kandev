"use client";

import { useState, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { cn } from "@/lib/utils";

/** One colored part of a bar or chart, with the words that say the same. */
export type UsageMark = {
  key: string;
  name: string;
  /** The formatted amount. */
  text: string;
  note?: string;
  value: number;
  className: string;
};

type MarkRendering = { className?: string; style?: CSSProperties; children?: ReactNode };

function moveFocus(event: KeyboardEvent<HTMLElement>) {
  const { currentTarget: mark, key } = event;
  const next = key === "ArrowRight" ? mark.nextElementSibling : mark.previousElementSibling;
  if ((key !== "ArrowRight" && key !== "ArrowLeft") || !(next instanceof HTMLElement)) return;
  event.preventDefault();
  next.focus();
}

/**
 * Marks that name themselves on hover, focus and tap. A group is one tab stop;
 * the arrow keys move between its marks.
 */
export function UsageMarks({
  label,
  marks,
  className,
  renderMark,
}: {
  label: string;
  marks: UsageMark[];
  className?: string;
  renderMark: (mark: UsageMark) => MarkRendering;
}) {
  const [active, setActive] = useState<string | null>(null);
  const [focused, setFocused] = useState<string | null>(null);
  const tabStop = marks.some((mark) => mark.key === focused) ? focused : marks[0]?.key;
  return (
    <div role="group" aria-label={label} className={className} data-testid="usage-marks">
      {marks.map((mark) => {
        const rendering = renderMark(mark);
        const dimmed = active !== null && active !== mark.key;
        return (
          <Tooltip
            key={mark.key}
            open={active === mark.key}
            onOpenChange={(open) =>
              setActive((current) => {
                if (open) return mark.key;
                return current === mark.key ? null : current;
              })
            }
          >
            <TooltipTrigger asChild>
              <span
                role="img"
                aria-label={[`${mark.name}: ${mark.text}`, mark.note].filter(Boolean).join(", ")}
                tabIndex={mark.key === tabStop ? 0 : -1}
                onFocus={() => setFocused(mark.key)}
                onKeyDown={moveFocus}
                onClick={(event) => {
                  event.preventDefault();
                  setActive(mark.key);
                }}
                className={cn(
                  "relative outline-none transition-opacity focus-visible:ring-2 focus-visible:ring-ring",
                  dimmed && "opacity-50",
                  rendering.className,
                )}
                style={rendering.style}
              >
                {rendering.children}
              </span>
            </TooltipTrigger>
            <TooltipContent side="top" sideOffset={4}>
              <span className="block">
                <span className="font-semibold">{mark.name}</span>{" "}
                <span className="tabular-nums">{mark.text}</span>
              </span>
              {mark.note && <span className="block text-muted-foreground">{mark.note}</span>}
            </TooltipContent>
          </Tooltip>
        );
      })}
    </div>
  );
}

const BAR_CLASS = "flex h-3.5 w-full gap-0.5";

/** Splits a total into parts. Every bar has the same height, gaps and corners. */
export function UsageSplitBar({
  label,
  marks,
  share = 1,
}: {
  label: string;
  marks: UsageMark[];
  /** The part of the full width this bar fills. */
  share?: number;
}) {
  const visible = marks.filter((mark) => mark.value > 0);
  if (visible.length === 0) {
    return <div className={cn(BAR_CLASS, "rounded-sm bg-muted")} aria-hidden="true" />;
  }
  return (
    <div style={{ width: `${Math.min(1, share) * 100}%` }}>
      <UsageMarks
        label={label}
        marks={visible}
        className={BAR_CLASS}
        renderMark={(mark) => ({
          className: cn(
            // The pseudo-element gives a thin bar a taller pointer target.
            "h-full min-w-[3px] shrink first:rounded-l-sm last:rounded-r-sm after:absolute after:inset-x-0 after:-inset-y-1.5",
            mark.className,
          ),
          style: { flexGrow: mark.value, flexBasis: 0 },
        })}
      />
    </div>
  );
}

/** Upright columns on a shared baseline. A column without a value stays a stub. */
export function UsageColumns({
  label,
  marks,
  className,
}: {
  label: string;
  marks: UsageMark[];
  className?: string;
}) {
  const max = Math.max(0, ...marks.map((mark) => mark.value));
  return (
    <UsageMarks
      label={label}
      marks={marks}
      className={cn("flex h-16 items-end gap-1 border-b", className)}
      renderMark={(mark) => ({
        className: "flex h-full min-w-0 max-w-12 flex-1 items-end rounded-t-sm",
        children: (
          <span
            className={cn("block min-h-0.5 w-full rounded-t-sm", mark.className)}
            style={{ height: `${max > 0 ? (mark.value / max) * 100 : 0}%` }}
          />
        ),
      })}
    />
  );
}
