import {
  cloneElement,
  isValidElement,
  useId,
  type ComponentProps,
  type ReactElement,
  type ReactNode,
} from "react";
import { Label } from "@kandev/ui/label";

import { cn } from "@/lib/utils";
import { SettingsFieldError } from "./settings-error";

/**
 * The settings role scale. Keep domain-specific code, status, and badge styles
 * outside this map so compact technical UI remains intentional.
 */
export const SETTINGS_TYPOGRAPHY = {
  pageTitle: "text-2xl font-bold leading-tight",
  pageDescription: "mt-1 text-sm text-muted-foreground",
  sectionTitle: "text-sm font-semibold leading-5",
  sectionDescription: "mt-1 text-sm text-muted-foreground",
  cardTitle: "text-sm font-semibold leading-5",
  rowLabel: "text-sm font-medium text-foreground",
  cardDescription: "text-sm/relaxed text-muted-foreground",
  fieldLabel: "text-xs/relaxed font-medium text-foreground",
  fieldDescription: "text-xs/relaxed text-muted-foreground",
  error: "text-sm/relaxed text-destructive",
  meta: "text-[10px]/relaxed text-muted-foreground",
  control: "text-sm md:text-xs",
  mobileAction: "text-sm md:text-xs",
} as const;

type SettingsFieldDescriptionProps = ComponentProps<"p">;

export function SettingsFieldLabel({ className, ...props }: ComponentProps<typeof Label>) {
  return <Label className={cn(SETTINGS_TYPOGRAPHY.fieldLabel, className)} {...props} />;
}

export function SettingsFieldDescription({ className, ...props }: SettingsFieldDescriptionProps) {
  return <p className={cn(SETTINGS_TYPOGRAPHY.fieldDescription, className)} {...props} />;
}

export const SettingsErrorText = SettingsFieldError;

export type SettingsFieldProps = {
  label: ReactNode;
  helper?: ReactNode;
  error?: ReactNode;
  labelProps?: ComponentProps<typeof Label>;
  className?: string;
  children: ReactNode;
};

/** Shared field composition keeps label, helper, and validation roles together. */
export function SettingsField({
  label,
  helper,
  error,
  labelProps,
  className,
  children,
}: SettingsFieldProps) {
  const errorId = useId();
  const describedControl =
    error && isValidElement(children)
      ? cloneElement(
          children as ReactElement<{ "aria-describedby"?: string; "aria-invalid"?: boolean }>,
          {
            "aria-invalid": true,
            "aria-describedby": [
              (children as ReactElement<{ "aria-describedby"?: string }>).props["aria-describedby"],
              errorId,
            ]
              .filter(Boolean)
              .join(" "),
          },
        )
      : children;
  return (
    <div className={cn("space-y-2", className)}>
      <SettingsFieldLabel {...labelProps}>{label}</SettingsFieldLabel>
      {describedControl}
      {helper && <SettingsFieldDescription>{helper}</SettingsFieldDescription>}
      {error && <SettingsFieldError id={errorId}>{error}</SettingsFieldError>}
    </div>
  );
}

export type SettingsPageHeaderProps = {
  title: ReactNode;
  description?: ReactNode;
  tabs?: ReactNode;
  actions?: ReactNode;
  titleTestId?: string;
  className?: string;
};

export function SettingsPageHeader({
  title,
  description,
  tabs,
  actions,
  titleTestId,
  className,
}: SettingsPageHeaderProps) {
  return (
    <div
      className={cn("flex flex-col gap-3 md:flex-row md:items-start md:justify-between", className)}
    >
      <div className="min-w-0 flex-1">
        <h2 className={SETTINGS_TYPOGRAPHY.pageTitle} data-testid={titleTestId}>
          {title}
        </h2>
        {description && <div className={SETTINGS_TYPOGRAPHY.pageDescription}>{description}</div>}
      </div>
      {(tabs || actions) && (
        <div className="flex w-full min-w-0 shrink-0 flex-col gap-2 md:w-auto md:items-end">
          {tabs}
          {actions}
        </div>
      )}
    </div>
  );
}
