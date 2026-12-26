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

export function PluginActionMenu({ label, items }: PluginActionMenuProps) {
  const { isMobile, isFinePointer } = useResponsiveBreakpoint();
  const touchLayout = isMobile || !isFinePointer;
  const valid =
    label.trim() &&
    items.length > 0 &&
    items.every((item) => item.id.trim() && item.label.trim()) &&
    new Set(items.map((item) => item.id)).size === items.length;

  return (
    <DropdownMenu modal={touchLayout ? undefined : false}>
      <DropdownMenuTrigger asChild disabled={!valid}>
        <Button type="button" variant="outline" className="phone-action max-w-full">
          <span className="truncate">{label}</span>
          <IconChevronDown aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      {valid && (
        <DropdownMenuContent aria-label={label} className="w-max max-w-[min(20rem,90vw)]">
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
