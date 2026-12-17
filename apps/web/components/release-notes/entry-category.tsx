"use client";

import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

type Category = "warning" | "breaking";

export function EntryCategoryLabel({ category }: { category: Category }) {
  const { t } = useTranslation("system");
  const breaking = category === "breaking";
  return (
    <span
      className={
        breaking
          ? "rounded-sm border border-destructive/35 bg-destructive/10 px-1.5 py-0.5 text-xs font-semibold whitespace-nowrap text-foreground"
          : "rounded-sm border border-warning/40 bg-warning/30 px-1.5 py-0.5 text-xs font-medium whitespace-nowrap text-foreground"
      }
    >
      {t(breaking ? "changelogBreaking" : "changelogWarning")}
    </span>
  );
}

export function EntryCategory({
  category,
  children,
}: {
  category?: Category;
  children: ReactNode;
}) {
  return (
    <p className="leading-relaxed break-words">
      {category && (
        <>
          <EntryCategoryLabel category={category} />{" "}
        </>
      )}
      <span>{children}</span>
    </p>
  );
}
