"use client";

import type { ComponentProps, ReactNode } from "react";
import { IconAlertCircle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";

import { Button } from "@kandev/ui/button";

import { cn } from "@/lib/utils";

export function SettingsFieldError({ className, children, ...props }: ComponentProps<"p">) {
  return (
    <p
      role="alert"
      className={cn("flex min-w-0 items-start gap-1.5 text-xs/relaxed text-destructive", className)}
      {...props}
    >
      <IconAlertCircle className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
      <span className="min-w-0 break-words">{children}</span>
    </p>
  );
}

export type SettingsOperationErrorProps = {
  title: ReactNode;
  cause?: ReactNode;
  retryLabel?: ReactNode;
  onRetry?: () => void;
  className?: string;
};

export function SettingsOperationError({
  title,
  cause,
  retryLabel,
  onRetry,
  className,
}: SettingsOperationErrorProps) {
  const { t } = useTranslation();
  return (
    <div
      role="alert"
      className={cn(
        "flex min-w-0 items-start gap-2 rounded-md border border-destructive/40 bg-destructive/10 p-3 text-sm",
        className,
      )}
    >
      <IconAlertCircle className="mt-0.5 size-4 shrink-0 text-destructive" aria-hidden="true" />
      <div className="min-w-0 flex-1 space-y-0.5 break-words">
        <p className="font-medium text-destructive">{title}</p>
        {cause && <p className="text-muted-foreground">{cause}</p>}
      </div>
      {onRetry && (
        <Button type="button" variant="outline" onClick={onRetry}>
          {retryLabel ?? t("agents:retry")}
        </Button>
      )}
    </div>
  );
}
