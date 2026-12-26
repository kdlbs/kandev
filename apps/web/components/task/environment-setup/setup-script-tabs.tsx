"use client";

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
    <div className="flex min-w-0 flex-wrap items-end gap-x-2 border-b border-border/70 sm:flex-nowrap">
      <div role="tablist" className="flex min-w-0 flex-1 gap-1 overflow-x-auto" aria-label={label}>
        {tabs.map((tab) => (
          <button
            key={tab.value}
            type="button"
            role="tab"
            aria-selected={activeTab === tab.value}
            className={cn(
              "min-h-8 max-w-48 shrink-0 cursor-pointer truncate rounded-t-md px-3 text-xs max-md:min-h-11",
              activeTab === tab.value
                ? "bg-muted font-medium text-foreground"
                : "text-muted-foreground hover:bg-muted/50",
            )}
            onClick={() => onSelect(tab.value)}
            data-testid={`${testIdPrefix}-${tab.value}`}
          >
            {tab.label}
          </button>
        ))}
      </div>
      {children}
    </div>
  );
}
