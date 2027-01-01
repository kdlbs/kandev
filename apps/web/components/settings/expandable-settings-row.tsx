"use client";

import { useId, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { settingsActionClassName } from "./settings-control";
import {
  SETTINGS_INLINE_CONTROL_CLASS,
  SETTINGS_INLINE_ROW_CLASS,
  SettingsRow,
} from "./settings-group";

/** A summary row whose Edit button opens the full editor directly below it. */
export function ExpandableSettingsRow({
  label,
  name,
  description,
  open,
  onOpenChange,
  isDirty = false,
  testId,
  children,
}: {
  label: ReactNode;
  /** Plain name of the edited thing, used to tell repeated Edit buttons apart. */
  name: string;
  description: ReactNode;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  isDirty?: boolean;
  testId?: string;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const contentId = useId();
  return (
    <div data-testid={testId} data-settings-dirty={isDirty} data-settings-dirty-level="container">
      <SettingsRow
        label={label}
        description={description}
        className={SETTINGS_INLINE_ROW_CLASS}
        controlWrapperClassName={SETTINGS_INLINE_CONTROL_CLASS}
        control={
          <Button
            type="button"
            variant="outline"
            aria-expanded={open}
            aria-controls={contentId}
            aria-label={
              open ? t("executors:closeNamedEditor", { name }) : t("executors:editNamed", { name })
            }
            className={settingsActionClassName("cursor-pointer")}
            onClick={() => onOpenChange(!open)}
          >
            {open ? t("common:close") : t("common:edit")}
          </Button>
        }
      />
      <div id={contentId} hidden={!open} className="pb-4">
        {open && children}
      </div>
    </div>
  );
}
