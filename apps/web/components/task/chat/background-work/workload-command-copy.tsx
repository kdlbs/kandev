"use client";

import { useState } from "react";
import { IconCopy } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import { copyToClipboard } from "@/lib/utils/copy-to-clipboard";

type WorkloadCommandCopyProps = {
  command: string;
  variant: "desktop" | "mobile";
};

export function WorkloadCommandCopy({ command, variant }: WorkloadCommandCopyProps) {
  const { t } = useTranslation();
  const [expanded, setExpanded] = useState(false);
  const [copyFeedback, setCopyFeedback] = useState<"copied" | "failed" | null>(null);
  const isMobile = variant === "mobile";

  const copyCommand = async () => {
    setCopyFeedback((await copyToClipboard(command)) ? "copied" : "failed");
  };

  const copyButton = (
    <Button
      type="button"
      variant="outline"
      size="sm"
      onClick={() => void copyCommand()}
      aria-label={t("task:copyCommand")}
      className={
        isMobile
          ? "h-11 shrink-0 cursor-pointer px-3 text-xs"
          : "h-7 shrink-0 cursor-pointer px-2 text-[11px]"
      }
      data-testid="background-work-copy-command"
    >
      <IconCopy className="mr-1 h-3.5 w-3.5" aria-hidden="true" />
      {t("task:copyCommand")}
    </Button>
  );

  const feedback = copyFeedback && (
    <span role="status" className="text-[11px] text-muted-foreground">
      {copyFeedback === "copied" ? t("task:commandCopied") : t("task:commandCopyFailed")}
    </span>
  );

  if (isMobile) {
    return (
      <div className="border-b border-border bg-background p-3">
        <div className="mb-2 flex min-w-0 flex-wrap items-center justify-between gap-2">
          <span className="text-[11px] font-medium text-muted-foreground">
            {t("task:commandLabel")}
          </span>
          <div className="flex min-w-0 flex-wrap items-center justify-end gap-2">
            {feedback}
            {copyButton}
          </div>
        </div>
        <pre
          className="whitespace-pre-wrap break-words font-mono text-[11px] text-foreground [overflow-wrap:anywhere]"
          data-testid="background-work-detail-command"
        >
          {command}
        </pre>
      </div>
    );
  }

  return (
    <div className="border-b border-border bg-background p-3">
      <div className="flex min-w-0 flex-wrap items-center gap-2">
        {expanded ? (
          <span className="min-w-0 flex-1 text-[11px] font-medium text-muted-foreground">
            {t("task:commandLabel")}
          </span>
        ) : (
          <p
            className="min-w-0 flex-1 truncate whitespace-nowrap font-mono text-[11px] text-foreground"
            title={command}
            data-testid="background-work-detail-command-preview"
          >
            {command}
          </p>
        )}
        <div className="flex min-w-0 max-w-full flex-wrap items-center justify-end gap-1.5">
          {feedback}
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => setExpanded(!expanded)}
            aria-expanded={expanded}
            className="h-7 shrink-0 cursor-pointer px-2 text-[11px]"
            data-testid="background-work-command-toggle"
          >
            {expanded ? t("task:hideCommand") : t("task:showCommand")}
          </Button>
          {copyButton}
        </div>
      </div>
      {expanded && (
        <pre
          className="mt-2 whitespace-pre-wrap break-words font-mono text-[11px] text-foreground [overflow-wrap:anywhere]"
          data-testid="background-work-detail-command"
        >
          {command}
        </pre>
      )}
    </div>
  );
}
