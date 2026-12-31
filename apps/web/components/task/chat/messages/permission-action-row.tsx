"use client";

import { memo } from "react";
import { IconCheck, IconChecks, IconX } from "@tabler/icons-react";
import { GridSpinner } from "@/components/grid-spinner";
import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import type { PermissionActionChoice } from "./use-permission-handlers";

type PermissionActionRowProps = {
  onApprove: () => void;
  onReject: () => void;
  // onAllowAlways is provided only when the agent offers an allow_always
  // option (e.g. Cursor). When undefined the "Always allow" button is hidden,
  // preserving the plain Approve/Deny row for agents without it.
  onAllowAlways?: () => void;
  offeredChoices?: PermissionActionChoice[];
  onChooseOfferedChoice?: (optionId: string) => void;
  isResponding?: boolean;
  // Approve stays visible but sends nothing when the request offers no allow option.
  approveDisabled?: boolean;
};

const ACTION_BUTTON_CLASS =
  "control-face phone-action h-6 px-3 text-foreground border-border bg-background hover:bg-muted hover:border-foreground/40 transition-colors cursor-pointer md:pointer-coarse:h-auto md:pointer-coarse:min-h-11";
const OFFERED_CHOICE_BUTTON_CLASS =
  "control-face phone-action h-7 min-h-7 px-3 leading-tight text-foreground border-border bg-background hover:bg-muted hover:border-foreground/40 transition-colors cursor-pointer max-w-full whitespace-normal md:pointer-coarse:h-auto md:pointer-coarse:min-h-11";

export const PermissionActionRow = memo(function PermissionActionRow({
  onApprove,
  onReject,
  onAllowAlways,
  offeredChoices,
  onChooseOfferedChoice,
  isResponding = false,
  approveDisabled = false,
}: PermissionActionRowProps) {
  const { t } = useTranslation();
  if (offeredChoices?.length && onChooseOfferedChoice) {
    return (
      <div
        className="flex flex-wrap items-center gap-2 px-3 py-2 rounded-sm bg-amber-500/10"
        data-testid="permission-action-row"
      >
        {offeredChoices.map((choice, index) => (
          <Button
            key={choice.option_id}
            size="sm"
            variant="outline"
            onClick={() => onChooseOfferedChoice(choice.option_id)}
            disabled={isResponding}
            data-testid={`permission-choice-${index}`}
            className={OFFERED_CHOICE_BUTTON_CLASS}
          >
            {choice.label}
          </Button>
        ))}
      </div>
    );
  }
  return (
    <div
      className="flex flex-wrap items-center gap-2 px-3 py-2  rounded-sm bg-amber-500/10"
      data-testid="permission-action-row"
    >
      <span className="text-xs text-amber-600 dark:text-amber-400 flex-1 min-w-0">
        {t("task:approveThisAction")}
      </span>
      <Button
        size="xs"
        variant="outline"
        onClick={onReject}
        disabled={isResponding}
        data-testid="permission-reject"
        className={ACTION_BUTTON_CLASS}
      >
        <IconX className="h-4 w-4 mr-1 text-red-500" />
        {t("task:deny")}
      </Button>
      <Button
        size="xs"
        variant="outline"
        onClick={onApprove}
        disabled={isResponding || approveDisabled}
        data-testid="permission-approve"
        className={ACTION_BUTTON_CLASS}
      >
        {isResponding ? (
          <GridSpinner className="text-foreground mr-1" />
        ) : (
          <IconCheck className="h-4 w-4 mr-1 text-green-500" />
        )}
        {t("task:approve")}
      </Button>
      {onAllowAlways && (
        <Button
          size="xs"
          variant="outline"
          onClick={onAllowAlways}
          disabled={isResponding}
          data-testid="permission-allow-always"
          className={ACTION_BUTTON_CLASS}
        >
          <IconChecks className="h-4 w-4 mr-1 text-green-500" />
          {t("task:alwaysAllow")}
        </Button>
      )}
    </div>
  );
});
