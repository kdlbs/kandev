"use client";

import { useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import type { ContextItem, PlanContextItem } from "@/lib/types/context";
import type { ChatInputEditorAreaProps } from "./chat-input-body";
import { PlanItem } from "./context-items/plan-item";
import { ImplementPlanButton } from "./implement-plan-button";
import "./phone-composer-context.css";

type Implement = NonNullable<ChatInputEditorAreaProps["onImplementPlan"]>;

export function usePhoneContext(items: ContextItem[], editor: ChatInputEditorAreaProps) {
  const { isMobile } = useResponsiveBreakpoint();
  const [overflow, setOverflow] = useState(false);
  const compact =
    isMobile && !editor.hideAgentControls && (editor.toolbarVariant ?? "standard") === "standard";
  const implement = editor.onImplementPlan;
  const plan =
    compact && editor.planModeEnabled && !editor.isAgentBusy && implement
      ? items.find((item) => item.kind === "plan")
      : undefined;
  if (!plan || !implement) return { context: { compact }, toolbarImplement: implement };
  return {
    context: {
      compact,
      allItems: items.filter((item) => item !== plan),
      leadingContent: (
        <PhonePlanRow
          item={plan}
          implement={implement}
          pending={editor.hasPendingAttachmentUploads}
          overflow={overflow}
          onOverflow={setOverflow}
        />
      ),
    },
    toolbarImplement: overflow ? implement : undefined,
  };
}

function PhonePlanRow({
  item,
  implement,
  pending,
  overflow,
  onOverflow,
}: {
  item: PlanContextItem;
  implement: Implement;
  pending: boolean;
  overflow: boolean;
  onOverflow: (value: boolean) => void;
}) {
  const { t } = useTranslation();
  const row = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const node = row.current;
    if (!node || typeof ResizeObserver === "undefined") return;
    // Keep both intrinsic widths measurable while More owns the commands.
    const measure = () => onOverflow(node.scrollWidth > node.clientWidth);
    const observer = new ResizeObserver(measure);
    observer.observe(node);
    for (const child of node.children) observer.observe(child);
    measure();
    return () => observer.disconnect();
  }, [onOverflow]);
  return (
    <div
      ref={row}
      className="phone-plan-row sticky top-0 z-10 flex w-full items-center justify-between gap-1 overflow-clip bg-background"
    >
      <PlanItem item={item} />
      <div className={overflow ? "invisible shrink-0" : "shrink-0"} inert={overflow}>
        <ImplementPlanButton
          presentation="phone-context"
          disabled={pending}
          disabledReason={pending ? t("chat:attachmentUploadPendingSubmit") : undefined}
          onClick={implement}
        />
      </div>
    </div>
  );
}
