import { useTranslation } from "react-i18next";
import { useContext, useState, type ReactNode } from "react";
import { IconChevronRight } from "@tabler/icons-react";
import { formatPromptDuration } from "@/lib/turn-duration";
import { TranscriptInspectionContext } from "./chat-motion";
import type { CompletedSpan } from "./completed-turns";

export function CompletedTurnDetails({
  span,
  children,
  initiallyOpen,
}: {
  span: CompletedSpan;
  children: ReactNode;
  initiallyOpen: boolean;
}) {
  const { t } = useTranslation();
  const inspect = useContext(TranscriptInspectionContext);
  const [open, setOpen] = useState(initiallyOpen);
  const duration =
    span.seconds === null
      ? null
      : formatPromptDuration(span.seconds, {
          s: t("task:durationUnitSeconds"),
          m: t("task:durationUnitMinutes"),
          h: t("task:durationUnitHours"),
        });
  return (
    <details
      className="group/turn"
      data-completed-turn={span.id}
      open={open}
      onToggle={(event) => setOpen(event.currentTarget.open)}
    >
      <summary
        data-testid="completed-turn-toggle"
        onClick={(event) => inspect?.({ anchor: event.currentTarget })}
        className="mb-2 flex w-full cursor-pointer list-none items-center gap-1 rounded py-1 text-muted-foreground hover:text-foreground focus-visible:text-foreground max-md:min-h-11 [@media(pointer:coarse)]:min-h-11 [&::-webkit-details-marker]:hidden"
      >
        {duration ? t("chat:workedFor", { duration }) : t("chat:viewActivity")}
        <IconChevronRight
          aria-hidden
          className="size-4 group-open/turn:rotate-90 motion-safe:transition-transform"
        />
      </summary>
      {children}
    </details>
  );
}
