"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

export function EntryCategory({
  category,
  children,
}: {
  category?: "warning" | "breaking";
  children: ReactNode;
}) {
  const { t } = useTranslation("system");
  if (!category) return <p className="break-words">{children}</p>;
  const breaking = category === "breaking";
  return (
    <div
      className={
        breaking
          ? "space-y-1 rounded-md border-2 border-destructive bg-destructive/10 p-3"
          : "space-y-1 rounded-md border-l-2 border-border bg-muted/50 px-3 py-2"
      }
    >
      <strong className={breaking ? "text-base" : "text-sm"}>
        {t(breaking ? "changelogBreaking" : "changelogWarning")}
      </strong>
      <p className="break-words">{children}</p>
    </div>
  );
}
