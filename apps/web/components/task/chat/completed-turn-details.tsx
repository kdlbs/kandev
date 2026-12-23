import { useTranslation } from "react-i18next";
import { useContext, useLayoutEffect } from "react";
import { IconChevronRight } from "@tabler/icons-react";
import { formatPromptDuration } from "@/lib/turn-duration";
import { TranscriptInspectionContext } from "./chat-motion";
import type { CompletedSpan } from "./completed-turns";

export function CompletedTurnDetails({
  span,
  disclosureKey,
  open,
  rowIds,
  onOpenChange,
}: {
  span: CompletedSpan;
  disclosureKey: string;
  open: boolean;
  rowIds: string[];
  onOpenChange: (key: string, open: boolean) => void;
}) {
  const { t } = useTranslation();
  const inspect = useContext(TranscriptInspectionContext);
  useLayoutEffect(() => {
    onOpenChange(disclosureKey, open);
  }, [disclosureKey, onOpenChange, open]);
  const duration =
    span.seconds === null
      ? null
      : formatPromptDuration(span.seconds, {
          s: t("task:durationUnitSeconds"),
          m: t("task:durationUnitMinutes"),
          h: t("task:durationUnitHours"),
        });
  return (
    <div className="group/turn" data-completed-turn={span.id}>
      <button
        type="button"
        data-testid="completed-turn-toggle"
        aria-expanded={open}
        aria-controls={rowIds.join(" ") || undefined}
        onClick={(event) => {
          inspect?.({ anchor: event.currentTarget });
          onOpenChange(disclosureKey, !open);
        }}
        className="mb-2 flex w-full cursor-pointer items-center gap-1 rounded border-0 bg-transparent py-1 text-left text-muted-foreground hover:text-foreground focus-visible:text-foreground max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
      >
        {duration ? t("chat:workedFor", { duration }) : t("chat:viewActivity")}
        <IconChevronRight
          aria-hidden
          className={`size-4 -translate-y-0.5 motion-safe:transition-transform${open ? " rotate-90" : ""}`}
        />
      </button>
    </div>
  );
}
