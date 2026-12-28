"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import type { RoutingFieldError, RoutingOverrideGroup } from "../use-routing-save";

export function RoutingFieldErrors({
  errors,
  onOpenOverrides,
}: {
  errors: RoutingFieldError[];
  onOpenOverrides: (group?: RoutingOverrideGroup) => void;
}) {
  const { t } = useTranslation();
  if (errors.length === 0) return null;
  return (
    <ul className="rounded-lg border border-destructive bg-destructive/10 p-3 text-xs space-y-1">
      {errors.map(({ message, group }, index) => (
        <li key={index} className="flex flex-wrap items-center justify-between gap-2">
          <span>{message}</span>
          {group && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => onOpenOverrides(group)}
            >
              {t("office:openOverrides")}
            </Button>
          )}
        </li>
      ))}
    </ul>
  );
}
