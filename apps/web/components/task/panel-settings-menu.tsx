"use client";

import { forwardRef, type ComponentProps, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { IconRefresh, IconSettings } from "@tabler/icons-react";
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";

export const PANEL_MENU_ITEM_CLASS =
  "min-h-8 cursor-pointer gap-2 max-md:min-h-11 [@media(pointer:coarse)]:min-h-11";

export type PanelSettingsMenuProps = {
  testId: string;
  showIgnored: boolean;
  saving: boolean;
  onShowIgnoredChange: (checked: boolean) => void;
  /** Offered when the latest ignored-files read failed. */
  onRetry?: () => void;
  /** Panel actions rendered above the view settings. */
  actions?: ReactNode;
  /** Extra panel actions, rendered below a separator. */
  children?: ReactNode;
  onCloseAutoFocus?: ComponentProps<typeof DropdownMenuContent>["onCloseAutoFocus"];
};

export const PanelSettingsMenu = forwardRef<HTMLButtonElement, PanelSettingsMenuProps>(
  function PanelSettingsMenu(
    {
      testId,
      showIgnored,
      saving,
      onShowIgnoredChange,
      onRetry,
      actions,
      children,
      onCloseAutoFocus,
    },
    ref,
  ) {
    const { t } = useTranslation();
    return (
      <DropdownMenu>
        <Tooltip>
          <TooltipTrigger asChild>
            <DropdownMenuTrigger asChild>
              <button
                ref={ref}
                type="button"
                aria-label={t("task:viewSettings")}
                data-testid={testId}
                className="inline-flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground cursor-pointer max-md:size-11 [@media(pointer:coarse)]:size-11"
              >
                <IconSettings className="h-3.5 w-3.5" />
              </button>
            </DropdownMenuTrigger>
          </TooltipTrigger>
          <TooltipContent>{t("task:viewSettings")}</TooltipContent>
        </Tooltip>
        <DropdownMenuContent align="end" className="w-56" onCloseAutoFocus={onCloseAutoFocus}>
          {actions}
          {actions && <DropdownMenuSeparator />}
          <DropdownMenuLabel>{t("task:viewSettingsHeading")}</DropdownMenuLabel>
          <DropdownMenuCheckboxItem
            className={PANEL_MENU_ITEM_CLASS}
            checked={showIgnored}
            disabled={saving}
            onSelect={(event) => event.preventDefault()}
            onCheckedChange={(checked) => onShowIgnoredChange(checked === true)}
          >
            {t("task:showIgnoredFiles")}
          </DropdownMenuCheckboxItem>
          {onRetry && (
            <DropdownMenuItem className={PANEL_MENU_ITEM_CLASS} onSelect={onRetry}>
              <IconRefresh className="h-3.5 w-3.5" aria-hidden />
              {t("task:retryIgnoredFiles")}
            </DropdownMenuItem>
          )}
          {children && <DropdownMenuSeparator />}
          {children}
        </DropdownMenuContent>
      </DropdownMenu>
    );
  },
);
