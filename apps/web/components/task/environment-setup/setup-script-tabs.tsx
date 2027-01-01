"use client";

import {
  SEGMENTED_FRAME_CLASS,
  SEGMENT_FACE_CLASS,
  SEGMENT_SELECTED_CLASS,
} from "@/components/settings/settings-segmented-control";
import { cn } from "@/lib/utils";

export type SetupScriptTab = { value: string; label: string };

/** Switches between the shared script and each repository script. */
export function SetupScriptTabs({
  tabs,
  activeTab,
  onSelect,
  label,
  testIdPrefix,
  children,
}: {
  tabs: SetupScriptTab[];
  activeTab: string;
  onSelect: (value: string) => void;
  label: string;
  testIdPrefix: string;
  /** Controls placed after the tabs. */
  children?: React.ReactNode;
}) {
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-2 sm:flex-nowrap">
      <div className="min-w-0 flex-1 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        <div
          role="tablist"
          className={cn(
            SEGMENTED_FRAME_CLASS,
            "flex h-8 w-max max-md:h-11 [@media(pointer:coarse)]:h-11",
          )}
          aria-label={label}
        >
          {tabs.map((tab) => (
            <button
              key={tab.value}
              type="button"
              role="tab"
              aria-selected={activeTab === tab.value}
              className={cn(
                "flex shrink-0 cursor-pointer items-center rounded-md text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring",
                activeTab === tab.value
                  ? "font-medium text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
              onClick={() => onSelect(tab.value)}
              data-testid={`${testIdPrefix}-${tab.value}`}
            >
              <span
                className={cn(
                  SEGMENT_FACE_CLASS,
                  "h-[26px] max-w-48",
                  activeTab === tab.value && SEGMENT_SELECTED_CLASS,
                )}
              >
                <span className="truncate">{tab.label}</span>
              </span>
            </button>
          ))}
        </div>
      </div>
      {children}
    </div>
  );
}
