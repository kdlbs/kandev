"use client";
import { useTranslation } from "react-i18next";
import { IconCheck, IconCopy } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { useCopyToClipboard } from "@/hooks/use-copy-to-clipboard";

/** A monospace value with a copy action that wraps instead of scrolling. */
export function CopyValue({
  value,
  label,
  testId,
}: {
  value: string;
  label: string;
  testId?: string;
}) {
  const { t } = useTranslation();
  const { copied, copy } = useCopyToClipboard();
  return (
    <div className="flex min-w-0 items-start gap-2 rounded-md border border-border bg-muted/40 p-2">
      <code data-testid={testId} className="min-w-0 flex-1 break-all font-mono text-xs leading-6">
        {value}
      </code>
      <Button
        type="button"
        variant="ghost"
        size="icon"
        aria-label={label}
        className="size-7 shrink-0 cursor-pointer max-md:size-11 [@media(pointer:coarse)]:size-11"
        onClick={() => void copy(value)}
      >
        {copied ? (
          <IconCheck aria-hidden className="size-3.5" />
        ) : (
          <IconCopy aria-hidden className="size-3.5" />
        )}
      </Button>
      <span role="status" className="sr-only">
        {copied ? t("executors:remoteMachinesCopied") : ""}
      </span>
    </div>
  );
}
