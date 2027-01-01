"use client";

import { ToggleGroup, ToggleGroupItem } from "@kandev/ui/toggle-group";
import { cn } from "@/lib/utils";

/**
 * The painted frame of a segmented control. On touch it stays 32 pixels high
 * inside a 44 pixel target.
 */
export const SEGMENTED_FRAME_CLASS =
  "relative isolate px-[3px] before:absolute before:inset-0 before:-z-10 before:rounded-md before:border before:border-border before:bg-muted/40 before:content-[''] max-md:before:inset-y-1.5 [@media(pointer:coarse)]:before:inset-y-1.5";

/** The painted face of one segment. */
export const SEGMENT_FACE_CLASS =
  "flex h-[22px] items-center gap-1.5 rounded-[5px] px-2.5 transition-colors duration-150 motion-reduce:transition-none max-md:h-[26px] [@media(pointer:coarse)]:h-[26px]";

export const SEGMENT_SELECTED_CLASS =
  "bg-background shadow-sm ring-1 ring-border dark:bg-muted dark:ring-foreground/15";

type SettingsSegment<T extends string> = { value: T; label: string };

/** A one-line choice between two or three short options. */
export function SettingsSegmentedControl<T extends string>({
  value,
  onChange,
  options,
  ariaLabel,
  isDirty = false,
  className,
  ...aria
}: {
  value: T | null;
  onChange: (value: T) => void;
  options: readonly SettingsSegment<T>[];
  ariaLabel: string;
  isDirty?: boolean;
  className?: string;
  "aria-describedby"?: string;
}) {
  return (
    <ToggleGroup
      type="single"
      role="radiogroup"
      aria-label={ariaLabel}
      aria-describedby={aria["aria-describedby"]}
      value={value ?? ""}
      onValueChange={(next) => next && onChange(next as T)}
      data-settings-dirty={isDirty}
      className={cn(
        SEGMENTED_FRAME_CLASS,
        "h-7 max-md:h-11 [@media(pointer:coarse)]:h-11",
        className,
      )}
    >
      {options.map((option) => (
        <ToggleGroupItem
          key={option.value}
          value={option.value}
          className="h-full min-w-0 cursor-pointer bg-transparent px-0 font-normal text-muted-foreground hover:bg-transparent hover:text-foreground aria-checked:bg-transparent aria-pressed:bg-transparent data-[state=on]:bg-transparent data-[state=on]:text-foreground"
        >
          <span
            className={cn(
              SEGMENT_FACE_CLASS,
              "group-data-[state=on]/toggle:bg-background group-data-[state=on]/toggle:shadow-sm group-data-[state=on]/toggle:ring-1 group-data-[state=on]/toggle:ring-border dark:group-data-[state=on]/toggle:bg-muted dark:group-data-[state=on]/toggle:ring-foreground/15 group-data-[state=on]/toggle:font-medium",
            )}
          >
            {option.label}
          </span>
        </ToggleGroupItem>
      ))}
    </ToggleGroup>
  );
}
