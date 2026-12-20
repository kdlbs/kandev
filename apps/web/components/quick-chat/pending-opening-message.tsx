"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import type { OpeningMessageHandoff } from "./opening-message-handoff";

export function PendingOpeningMessage({
  handoff,
  onEdit,
  editDisabled = false,
}: {
  handoff: OpeningMessageHandoff;
  onEdit: () => void | Promise<void>;
  editDisabled?: boolean;
}) {
  const { t } = useTranslation();
  const failed = handoff.status === "failed";
  return (
    <div className="flex justify-end px-3 py-2" data-testid="pending-opening-message">
      <div
        className={cn(
          "max-w-[85%] min-w-0 rounded-2xl px-4 py-3",
          failed ? "border border-destructive/40 bg-destructive/5" : "bg-primary/10",
        )}
      >
        {handoff.text && <div className="whitespace-pre-wrap break-words">{handoff.text}</div>}
        {handoff.attachments.length > 0 && (
          <ul className="mt-2 flex flex-wrap gap-2">
            {handoff.attachments.map((attachment, index) => (
              <li
                className="max-w-full truncate rounded-md border bg-background/70 px-2 py-1 text-xs"
                key={`${attachment.attachment_id ?? attachment.name ?? "attachment"}-${index}`}
              >
                {attachment.name ?? attachment.mime_type}
              </li>
            ))}
          </ul>
        )}
        <div className="mt-2 flex min-w-0 items-center justify-between gap-3 text-xs text-muted-foreground">
          <span role="status" aria-live="polite">
            {failed
              ? t("chat:quickChatOpeningMessageFailed")
              : t("chat:quickChatOpeningMessagePending")}
          </span>
          {failed && (
            <Button
              type="button"
              size="sm"
              variant="ghost"
              className="min-h-11 shrink-0 px-3 md:min-h-8"
              disabled={editDisabled}
              title={editDisabled ? t("chat:quickChatOpeningMessageEditBlocked") : undefined}
              onClick={() => void onEdit()}
            >
              {t("chat:quickChatOpeningMessageEdit")}
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
