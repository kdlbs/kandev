import { forwardRef, type ComponentPropsWithoutRef } from "react";
import { IconChevronDown } from "@tabler/icons-react";
import { settingsControlClassName } from "./settings-control";

export const SettingsNativeSelect = forwardRef<
  HTMLSelectElement,
  Omit<ComponentPropsWithoutRef<"select">, "className">
>(function SettingsNativeSelect(props, ref) {
  return (
    <div className="relative min-w-0">
      <select
        {...props}
        ref={ref}
        className={settingsControlClassName(
          "w-full appearance-none rounded-md border border-input bg-background pl-2 pr-8 text-sm outline-none hover:bg-secondary/50 focus-visible:border-ring focus-visible:ring-2 focus-visible:ring-ring/35 md:text-xs/relaxed",
        )}
      />
      <IconChevronDown
        aria-hidden
        className="pointer-events-none absolute right-2 top-1/2 size-3.5 -translate-y-1/2 text-muted-foreground"
      />
    </div>
  );
});
