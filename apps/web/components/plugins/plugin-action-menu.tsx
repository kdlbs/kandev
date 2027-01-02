import { IconChevronDown } from "@tabler/icons-react";
import type { PluginActionMenuProps } from "@kdlbs/plugin-sdk";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "@kandev/ui/dropdown-menu";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";

function hasText(value: unknown): boolean {
  return typeof value === "string" && value.trim().length > 0;
}

function hasValidItems(items: PluginActionMenuProps["items"]): boolean {
  if (!Array.isArray(items) || items.length === 0) return false;

  const ids = new Set<string>();
  for (const item of items) {
    if (
      item == null ||
      !hasText(item.id) ||
      !hasText(item.label) ||
      typeof item.onSelect !== "function" ||
      ids.has(item.id)
    ) {
      return false;
    }
    ids.add(item.id);
  }
  return true;
}

export function PluginActionMenu({ label, items }: PluginActionMenuProps) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touchLayout = isMobile || !isFinePointer;
  const triggerLabel = typeof label === "string" ? label : "";
  const valid = triggerLabel.trim().length > 0 && hasValidItems(items);

  return (
    <DropdownMenu modal={touchLayout ? undefined : false}>
      <DropdownMenuTrigger asChild disabled={!valid}>
        <Button type="button" variant="outline" className="phone-action max-w-full">
          <span className="truncate">{triggerLabel}</span>
          <IconChevronDown aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      {valid && (
        <DropdownMenuContent aria-label={triggerLabel} className="w-max max-w-[min(20rem,90vw)]">
          {items.map((item) => (
            <DropdownMenuItem
              key={item.id}
              disabled={item.disabled}
              className={touchLayout ? "min-h-[44px]" : undefined}
              onSelect={() => item.onSelect()}
            >
              <span className="wrap-anywhere">{item.label}</span>
            </DropdownMenuItem>
          ))}
        </DropdownMenuContent>
      )}
    </DropdownMenu>
  );
}
