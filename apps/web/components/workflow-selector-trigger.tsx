import type { Ref } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconLogicBuffer } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { PopoverTrigger } from "@kandev/ui/popover";

// The compact frame matches the phone repository control beside it.
const COMPACT = {
  button:
    "phone-action h-11 min-h-11 w-full justify-start gap-2 rounded-md border border-input bg-muted/50 px-2.5 text-sm font-medium hover:bg-muted dark:bg-muted/50 dark:hover:bg-muted",
  icon: "size-4 shrink-0 text-muted-foreground",
  chevron: "ml-auto size-4 shrink-0 text-muted-foreground",
};

const INLINE = {
  button: "w-auto justify-between",
  icon: "h-3.5 w-3.5 shrink-0 text-muted-foreground",
  chevron: "ml-2 h-4 w-4 shrink-0 opacity-50",
};

export function WorkflowSelectorTrigger({
  selectedWorkflow,
  placeholder,
  triggerRef,
  compact = false,
  id,
}: {
  selectedWorkflow: { name: string } | undefined;
  placeholder?: string;
  triggerRef: Ref<HTMLButtonElement>;
  compact?: boolean;
  id?: string;
}) {
  const { t } = useTranslation();
  const look = compact ? COMPACT : INLINE;
  return (
    <PopoverTrigger asChild>
      <Button
        ref={triggerRef}
        id={id}
        type="button"
        variant={compact ? "outline" : "ghost"}
        className={`${controlSizingClassName("standard")} min-w-0 max-w-full cursor-pointer ${look.button}`}
        data-testid="workflow-selector-trigger"
      >
        <IconLogicBuffer className={look.icon} />
        <span className="min-w-0 truncate">
          {selectedWorkflow?.name ?? placeholder ?? t("workflows:selectWorkflow")}
        </span>
        <IconChevronDown className={look.chevron} />
      </Button>
    </PopoverTrigger>
  );
}
