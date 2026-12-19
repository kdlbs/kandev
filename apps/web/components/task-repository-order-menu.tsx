import { useState } from "react";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { IconArrowsSort } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import type { RepositoryPickerSort } from "@/lib/state/slices/settings/types";
import { cn } from "@/lib/utils";

export function TaskRepositoryOrderMenu({
  saved,
  mode,
  onChange,
}: {
  saved: RepositoryPickerSort;
  mode: RepositoryPickerSort;
  onChange: (choice: RepositoryPickerSort) => void;
}) {
  const { t } = useTranslation();
  const touch = useTouchDrawer();
  const [open, setOpen] = useState(false);
  const labels = {
    recent: t("settings:repositoryOrderRecent"),
    frequent: t("settings:repositoryOrderFrequent"),
    alphabetical: t("settings:repositoryOrderAlphabetical"),
  };
  return (
    <DropdownMenu modal={false} open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger
        asChild
        onPointerDown={touch ? (event) => event.preventDefault() : undefined}
        onClick={touch ? () => setOpen((current) => !current) : undefined}
      >
        <button
          type="button"
          aria-label={t("settings:repositoryOrder")}
          aria-description={labels[mode]}
          title={t("settings:repositoryOrder") + " · " + labels[mode]}
          onKeyDown={(event) => event.stopPropagation()}
          className={cn(
            controlSizingClassName("icon"),
            "inline-flex shrink-0 cursor-pointer items-center justify-center rounded-md hover:bg-muted hover:text-foreground data-[state=open]:bg-muted",
            mode === saved ? "text-muted-foreground" : "bg-primary/10 text-primary",
          )}
        >
          <IconArrowsSort aria-hidden className="size-3.5" />
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent
        align="end"
        className="w-max max-w-[calc(100vw-2rem)]"
        onKeyDown={(event) => event.stopPropagation()}
      >
        <DropdownMenuRadioGroup
          value={mode}
          onValueChange={(value) => onChange(value as RepositoryPickerSort)}
        >
          {(["recent", "frequent", "alphabetical"] as const).map((value) => (
            <DropdownMenuRadioItem
              key={value}
              value={value}
              className="cursor-pointer max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
            >
              {labels[value]}
              {value === saved && (
                <span className="ms-auto text-[11px] text-muted-foreground">
                  {t("common:defaultBadge")}
                </span>
              )}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
