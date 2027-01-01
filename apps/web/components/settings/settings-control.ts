import { cn } from "@/lib/utils";
import { controlSizingClassName } from "@kandev/ui/control-sizing";
import { SETTINGS_TYPOGRAPHY } from "./settings-typography";

/** Editable/select settings controls use the shared responsive size contract. */
export function settingsControlClassName(className?: string) {
  return cn(controlSizingClassName("standard"), SETTINGS_TYPOGRAPHY.control, className);
}

/** Profile and model selectors share the same field face and alignment. */
export const settingsSelectTriggerClassName = cn(
  controlSizingClassName("standard"),
  SETTINGS_TYPOGRAPHY.control,
  "min-w-0 items-center gap-1.5 overflow-hidden rounded-md border border-input bg-background px-2 py-1.5 text-xs/relaxed font-normal whitespace-nowrap transition-colors hover:bg-secondary/50 focus-visible:border-ring focus-visible:ring-ring/35 focus-visible:ring-[2px] aria-invalid:border-destructive aria-invalid:ring-destructive/25 disabled:cursor-not-allowed disabled:bg-muted disabled:opacity-55 [&_svg]:pointer-events-none [&_svg]:shrink-0",
);

/** Credential and secret fields share the technical value treatment. */
export function settingsCredentialClassName(className?: string) {
  return settingsControlClassName(cn("font-mono", className));
}

/** Settings actions use the same responsive size contract as editable controls. */
export function settingsActionClassName(className?: string) {
  return cn(controlSizingClassName("standard"), SETTINGS_TYPOGRAPHY.mobileAction, className);
}

export const SETTINGS_SWITCH_CLASS_NAME =
  "data-[state=checked]:bg-transparent data-[state=unchecked]:bg-transparent dark:data-[state=unchecked]:bg-transparent data-[size=default]:h-7 data-[size=default]:w-9 max-md:data-[size=default]:h-11 max-md:data-[size=default]:w-11 [@media(pointer:coarse)]:data-[size=default]:h-11 [@media(pointer:coarse)]:data-[size=default]:w-11 cursor-pointer shrink-0 p-1 max-md:p-2 [@media(pointer:coarse)]:p-2 after:inset-x-0 after:inset-y-0 before:absolute before:left-1 max-md:before:left-2 [@media(pointer:coarse)]:before:left-2 before:top-1/2 before:h-[16.6px] before:w-7 before:-translate-y-1/2 before:rounded-full before:bg-input before:content-[''] data-[state=checked]:before:bg-primary dark:data-[state=unchecked]:before:bg-input/80 [&_[data-slot=switch-thumb]]:z-10";
