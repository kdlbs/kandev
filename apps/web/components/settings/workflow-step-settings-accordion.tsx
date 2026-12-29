"use client";

import { useEffect, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { cn } from "@/lib/utils";
import type { CustomizedSetting, StepSettingsGroupId } from "./workflow-step-summary";

export type StepSettingsItem = { id: StepSettingsGroupId; title: string; content: ReactNode };

export type StepSettingsOpenState = {
  expanded: boolean;
  group: StepSettingsGroupId | null;
  /** Moves focus to the group after a shortcut outside it was used. */
  reveal?: boolean;
};

const CHIP_CLASS =
  "rounded-full border border-primary/30 bg-primary/10 px-2 py-0.5 text-xs font-normal text-foreground";

function Chevron({ open }: { open: boolean }) {
  return (
    <span aria-hidden="true" className={cn("transition-transform", open && "rotate-90")}>
      ›
    </span>
  );
}

type StepSettingsAccordionProps = {
  items: StepSettingsItem[];
  customized: CustomizedSetting[];
  open: StepSettingsOpenState;
  onOpenChange: (next: StepSettingsOpenState) => void;
};

export function StepSettingsAccordion({
  items,
  customized,
  open,
  onOpenChange,
}: StepSettingsAccordionProps) {
  const { t } = useTranslation();
  const groupToggles = useRef(new Map<StepSettingsGroupId, HTMLButtonElement>());

  useEffect(() => {
    if (open.reveal && open.group) groupToggles.current.get(open.group)?.focus();
  }, [open]);

  return (
    <section className="border-t border-border" data-testid="workflow-step-settings">
      <div className="flex min-h-12 flex-wrap items-center gap-x-3 gap-y-1.5 px-3.5 py-2 sm:px-5">
        <button
          type="button"
          className="flex min-h-7 cursor-pointer items-center gap-2 text-left text-[13px] font-medium max-md:min-h-11 max-md:w-full [@media(pointer:coarse)]:min-h-11"
          aria-expanded={open.expanded}
          aria-controls="workflow-step-settings-content"
          onClick={() => onOpenChange({ expanded: !open.expanded, group: open.group })}
        >
          <Chevron open={open.expanded} />
          {t("workflows:stepSettings")}
        </button>
        {!open.expanded &&
          customized.map(({ group, label }) => (
            <button
              key={group + label}
              type="button"
              data-testid="step-setting-chip"
              className={cn(
                CHIP_CLASS,
                "min-h-6 cursor-pointer hover:border-primary max-md:min-h-11 max-md:px-3 [@media(pointer:coarse)]:min-h-11",
              )}
              onClick={() => onOpenChange({ expanded: true, group, reveal: true })}
            >
              {label}
            </button>
          ))}
        {!open.expanded && customized.length === 0 && (
          <span className="text-xs text-muted-foreground">
            {t("workflows:stepSummaryAllDefaults")}
          </span>
        )}
      </div>
      <div
        id="workflow-step-settings-content"
        className="border-t border-border px-3.5 sm:px-5"
        hidden={!open.expanded}
      >
        {items.map((item) => (
          <StepSettingsGroup
            key={item.id}
            item={item}
            labels={customized.filter(({ group }) => group === item.id).map(({ label }) => label)}
            isOpen={open.group === item.id}
            onToggle={() =>
              onOpenChange({ expanded: true, group: open.group === item.id ? null : item.id })
            }
            toggleRef={(element) => {
              if (element) groupToggles.current.set(item.id, element);
              else groupToggles.current.delete(item.id);
            }}
          />
        ))}
      </div>
    </section>
  );
}

function StepSettingsGroup({
  item,
  labels,
  isOpen,
  onToggle,
  toggleRef,
}: {
  item: StepSettingsItem;
  labels: string[];
  isOpen: boolean;
  onToggle: () => void;
  toggleRef: (element: HTMLButtonElement | null) => void;
}) {
  const { t } = useTranslation();
  const contentId = `workflow-step-settings-${item.id}`;
  return (
    <section className="border-b border-border/70 last:border-b-0">
      <button
        ref={toggleRef}
        type="button"
        className="flex min-h-12 w-full cursor-pointer flex-wrap items-center gap-x-3 gap-y-1 py-2 text-left text-sm font-medium"
        aria-expanded={isOpen}
        aria-controls={contentId}
        onClick={onToggle}
      >
        <span className="flex items-center gap-2">
          <Chevron open={isOpen} />
          {item.title}
        </span>
        {labels.map((label) => (
          <span key={label} className={CHIP_CLASS}>
            {label}
          </span>
        ))}
        {labels.length === 0 && (
          <span className="text-xs font-normal text-muted-foreground">
            {t("workflows:stepSummaryDefault")}
          </span>
        )}
      </button>
      <div id={contentId} className="pt-1 pb-3" hidden={!isOpen}>
        {item.content}
      </div>
    </section>
  );
}
