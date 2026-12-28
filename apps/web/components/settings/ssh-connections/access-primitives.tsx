"use client";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconAlertTriangle, IconCheck, IconLoader2, IconInfoCircle } from "@tabler/icons-react";
import { cn } from "@/lib/utils";
import { CopyValue } from "@/components/copy-value";

export const SSH_REVEAL_CLASS =
  "motion-safe:animate-in motion-safe:fade-in-0 duration-150 ease-out";

export function AccessHeading({ title, description }: { title: string; description?: ReactNode }) {
  return (
    <div className="space-y-2">
      <h3
        tabIndex={-1}
        data-ssh-step-heading
        className="text-base font-semibold tracking-tight outline-none"
      >
        {title}
      </h3>
      {description && (
        <p className="max-w-prose text-sm leading-relaxed text-muted-foreground">{description}</p>
      )}
    </div>
  );
}
export function AccessStatus({
  tone = "neutral",
  title,
  children,
  pending = false,
  staticMessage = false,
}: {
  tone?: "neutral" | "success" | "warning" | "error";
  title: string;
  children?: ReactNode;
  pending?: boolean;
  staticMessage?: boolean;
}) {
  let Icon = tone === "neutral" ? IconInfoCircle : IconAlertTriangle;
  if (pending) Icon = IconLoader2;
  else if (tone === "success") Icon = IconCheck;
  const role = tone === "error" ? "alert" : "status";
  return (
    <div role={staticMessage ? undefined : role} className="flex min-w-0 items-start gap-2">
      <span
        className={cn(
          "flex size-5 shrink-0 items-center justify-center text-muted-foreground",
          tone === "success" && "text-green-800 dark:text-green-300",
          tone === "warning" && "text-amber-700 dark:text-amber-300",
          tone === "error" && "text-destructive",
        )}
      >
        <Icon aria-hidden className={cn("size-4", pending && "motion-safe:animate-spin")} />
      </span>
      <div className="min-w-0 space-y-1">
        <p className="text-sm font-medium leading-5">{title}</p>
        {children && (
          <div className="text-sm leading-relaxed text-muted-foreground">{children}</div>
        )}
      </div>
    </div>
  );
}
export function EvidenceRow({
  label,
  value,
  copy = false,
}: {
  label: string;
  value: string;
  copy?: boolean;
}) {
  const { t } = useTranslation();
  return (
    <div className="grid min-w-0 gap-1.5 py-3 md:grid-cols-[9rem_minmax(0,1fr)] md:gap-4">
      <dt className="text-xs font-medium text-muted-foreground md:pt-1">{label}</dt>
      <dd className="min-w-0">
        {copy ? (
          <CopyValue value={value} label={t("common:copyNamed", { label })} framed={false} />
        ) : (
          <span className="block min-w-0 break-all font-mono text-xs leading-6">{value}</span>
        )}
      </dd>
    </div>
  );
}
