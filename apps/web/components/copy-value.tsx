"use client";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { IconCheck, IconCopy } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useCopyToClipboard } from "@/hooks/use-copy-to-clipboard";
import { cn } from "@/lib/utils";

/**
 * A monospace value with a copy action that wraps instead of scrolling.
 * `label` is the copy button's accessible name. A refused copy stays visible
 * until the next copy succeeds, so the user knows to select the text by hand.
 */
export function CopyValue({
  value,
  label,
  testId,
  framed = true,
}: {
  value: string;
  label: string;
  testId?: string;
  framed?: boolean;
}) {
  const { t } = useTranslation();
  const { copied, copy } = useCopyToClipboard();
  const [failed, setFailed] = useState(false);
  let status = "";
  if (failed) status = t("common:copyFailedCopyManually");
  else if (copied) status = t("common:copied");
  return (
    <div className="min-w-0 space-y-1">
      <div
        className={cn(
          "flex min-w-0 items-start gap-2",
          framed && "rounded-md border border-border bg-muted/40 p-2",
        )}
      >
        <code data-testid={testId} className="min-w-0 flex-1 break-all font-mono text-xs leading-6">
          {value}
        </code>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          aria-label={label}
          className="size-7 shrink-0 cursor-pointer max-md:size-11 [@media(pointer:coarse)]:size-11"
          onClick={() => void copy(value).then((success) => setFailed(!success))}
        >
          {copied ? (
            <IconCheck aria-hidden className="size-3.5" />
          ) : (
            <IconCopy aria-hidden className="size-3.5" />
          )}
        </Button>
      </div>
      <p role="status" className={failed ? "text-xs text-muted-foreground" : "sr-only"}>
        {status}
      </p>
    </div>
  );
}
