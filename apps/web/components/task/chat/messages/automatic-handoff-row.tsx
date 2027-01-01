"use client";

import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconArrowsExchange } from "@tabler/icons-react";
import { automaticHandoffTextKey, readAutomaticHandoff } from "@/lib/automatic-handoff";
import { sanitizeSessionErrorDetails } from "@/lib/session-error-details";
import type { Message } from "@/lib/types/http";
import type { ActionMeta } from "./action-message-details";
import { ExpandableRow } from "./expandable-row";

/** One quiet transcript row for a provider failure that Kandev already handled. */
export function AutomaticHandoffRow({ comment }: { comment: Message }) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const handoff = readAutomaticHandoff(comment.metadata);
  if (!handoff) return null;
  const metadata = comment.metadata as ActionMeta | undefined;
  const details = sanitizeSessionErrorDetails(metadata?.error_output || comment.content);
  const toggle = () => setExpanded((open) => !open);
  return (
    <div className="min-w-0 max-w-full" data-testid="automatic-handoff-row">
      <ExpandableRow
        icon={<IconArrowsExchange className="size-4 text-muted-foreground" aria-hidden="true" />}
        header={
          <div className="flex min-w-0 items-center justify-between gap-2 text-xs text-muted-foreground">
            <span className="min-w-0 wrap-anywhere font-medium">
              {t(automaticHandoffTextKey(handoff), { from: handoff.from, to: handoff.to })}
            </span>
            {details && (
              <button
                type="button"
                aria-expanded={expanded}
                data-testid="automatic-handoff-toggle"
                className="min-h-11 shrink-0 cursor-pointer whitespace-nowrap underline-offset-4 hover:underline md:min-h-0 pointer-coarse:min-h-11"
                onClick={(event) => {
                  event.stopPropagation();
                  toggle();
                }}
              >
                {expanded ? t("task:hideDetails") : t("task:showDetails")}
              </button>
            )}
          </div>
        }
        hasExpandableContent={Boolean(details)}
        isExpanded={expanded}
        onToggle={toggle}
      >
        <p
          className="wrap-anywhere whitespace-pre-wrap border-l-2 border-border pl-3 text-xs text-muted-foreground"
          data-testid="automatic-handoff-details"
        >
          {details}
        </p>
      </ExpandableRow>
    </div>
  );
}
