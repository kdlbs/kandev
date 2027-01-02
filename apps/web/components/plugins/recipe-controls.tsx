"use client";

import {
  Children,
  createContext,
  isValidElement,
  useContext,
  useId,
  type ComponentProps,
  type FormEvent,
  type ReactNode,
} from "react";
import { useTranslation } from "react-i18next";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@kandev/ui/alert-dialog";
import { Badge as BadgePrimitive } from "@kandev/ui/badge";
import { Button as ButtonPrimitive } from "@kandev/ui/button";
import { Checkbox as CheckboxPrimitive } from "@kandev/ui/checkbox";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@kandev/ui/empty";
import { Input as InputPrimitive } from "@kandev/ui/input";
import { Label } from "@kandev/ui/label";
import { Progress as ProgressPrimitive } from "@kandev/ui/progress";
import {
  Select as SelectPrimitive,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@kandev/ui/select";
import { Switch as SwitchPrimitive } from "@kandev/ui/switch";
import { Textarea as TextareaPrimitive } from "@kandev/ui/textarea";
import { cn } from "@kandev/ui/utils";
import { RecipeButtonScope } from "./recipe-control-context";
import { useTouchTargets } from "./use-touch-targets";

type RecipeFormLayout = "none" | "inline" | "stacked";

const RecipeFormLayoutContext = createContext<RecipeFormLayout>("none");

function shouldStackForm(children: ReactNode): boolean {
  let fields = 0;
  let stacked = false;

  function visit(node: ReactNode): void {
    if (stacked) return;
    for (const child of Children.toArray(node)) {
      if (stacked || !isValidElement<{ children?: ReactNode }>(child)) continue;
      if (child.type === Textarea) {
        stacked = true;
        return;
      }
      if (
        child.type === Input ||
        child.type === Select ||
        child.type === Checkbox ||
        child.type === Switch
      ) {
        fields += 1;
        if (fields >= 2) {
          stacked = true;
          return;
        }
        continue;
      }
      if (child.props.children !== undefined) {
        visit(child.props.children);
      }
    }
  }

  visit(children);
  return stacked;
}

export type FormProps = { onSubmit: () => void; children?: ReactNode };

export function Form({ onSubmit, children }: FormProps) {
  const stacked = shouldStackForm(children);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onSubmit();
  }

  return (
    <form
      onSubmit={handleSubmit}
      data-layout={stacked ? "stacked" : "inline"}
      className={
        stacked
          ? "flex min-w-0 flex-col gap-3 [&>button]:self-start"
          : "flex min-w-0 flex-row flex-wrap items-end gap-2"
      }
    >
      <RecipeFormLayoutContext.Provider value={stacked ? "stacked" : "inline"}>
        {children}
      </RecipeFormLayoutContext.Provider>
    </form>
  );
}

export type InputProps = {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  type?: "text" | "number" | "date";
  placeholder?: string;
  disabled?: boolean;
};

export function Input({
  label,
  value,
  onValueChange,
  type = "text",
  placeholder,
  disabled,
}: InputProps) {
  const id = useId();
  const touchTargets = useTouchTargets();
  const layout = useContext(RecipeFormLayoutContext);
  return (
    <div
      className={
        layout === "stacked"
          ? "flex w-full min-w-0 flex-col gap-1.5"
          : "flex min-w-36 flex-1 flex-col gap-1.5"
      }
    >
      <Label htmlFor={id} className="text-xs font-medium">
        {label}
      </Label>
      <InputPrimitive
        id={id}
        type={type}
        disabled={disabled}
        value={value}
        onChange={(event) => onValueChange(event.currentTarget.value)}
        placeholder={placeholder}
        className={cn(type === "date" && "dark:[color-scheme:dark]", touchTargets && "min-h-11")}
      />
    </div>
  );
}

export type TextareaProps = {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  placeholder?: string;
  disabled?: boolean;
};

export function Textarea({ label, value, onValueChange, placeholder, disabled }: TextareaProps) {
  const id = useId();
  const layout = useContext(RecipeFormLayoutContext);
  return (
    <div className={cn("flex min-w-0 flex-col gap-1.5", layout === "stacked" && "w-full")}>
      <Label htmlFor={id} className="text-xs font-medium">
        {label}
      </Label>
      <TextareaPrimitive
        id={id}
        disabled={disabled}
        value={value}
        onChange={(event) => onValueChange(event.currentTarget.value)}
        placeholder={placeholder}
        className="min-h-20 resize-y"
      />
    </div>
  );
}

export type CheckboxProps = {
  label: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
};

export function Checkbox({ label, checked, onCheckedChange, disabled }: CheckboxProps) {
  const id = useId();
  const touchTargets = useTouchTargets();
  const layout = useContext(RecipeFormLayoutContext);
  return (
    <div
      className={cn(
        "flex min-w-0 items-center gap-2",
        layout === "stacked" && "w-full",
        layout === "inline" && "flex-1 self-center",
        touchTargets && "min-h-11",
      )}
    >
      <CheckboxPrimitive
        id={id}
        checked={checked}
        disabled={disabled}
        onCheckedChange={(next) => onCheckedChange(next === true)}
        aria-labelledby={`${id}-label`}
      />
      <Label
        id={`${id}-label`}
        htmlFor={id}
        className={cn(
          "min-w-0 cursor-pointer text-sm",
          touchTargets && "flex min-h-11 items-center",
        )}
      >
        {label}
      </Label>
    </div>
  );
}

export type SwitchProps = {
  label: string;
  checked: boolean;
  onCheckedChange: (checked: boolean) => void;
  disabled?: boolean;
};

export function Switch({ label, checked, onCheckedChange, disabled }: SwitchProps) {
  const id = useId();
  const touchTargets = useTouchTargets();
  const layout = useContext(RecipeFormLayoutContext);
  return (
    <div
      className={cn(
        "flex min-w-0 items-center justify-between gap-3",
        layout === "stacked" && "w-full",
        layout === "inline" && "flex-1 self-center",
        touchTargets && "min-h-11",
      )}
    >
      <Label
        id={`${id}-label`}
        htmlFor={id}
        className={cn(
          "min-w-0 flex-1 break-words text-sm",
          disabled ? "cursor-not-allowed opacity-50" : "cursor-pointer",
          touchTargets && "flex min-h-11 items-center",
        )}
      >
        {label}
      </Label>
      <SwitchPrimitive
        id={id}
        checked={checked}
        disabled={disabled}
        onCheckedChange={(next) => onCheckedChange(next === true)}
        aria-labelledby={`${id}-label`}
      />
    </div>
  );
}

export type ConfirmButtonProps = {
  label: string;
  title: string;
  description?: string;
  confirmLabel?: string;
  variant?: ComponentProps<typeof ButtonPrimitive>["variant"];
  disabled?: boolean;
  onConfirm: () => void;
};

export function ConfirmButton({
  label,
  title,
  description,
  confirmLabel,
  variant = "destructive",
  disabled,
  onConfirm,
}: ConfirmButtonProps) {
  const { t } = useTranslation();
  const touchTargets = useTouchTargets();
  const actionVariant = variant === "destructive" ? "destructive" : "default";
  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>
        <Button type="button" variant={variant} disabled={disabled}>
          {label}
        </Button>
      </AlertDialogTrigger>
      <AlertDialogContent {...(description ? {} : { "aria-describedby": undefined })}>
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          {description ? <AlertDialogDescription>{description}</AlertDialogDescription> : null}
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel className={cn(touchTargets && "min-h-11")}>
            {t("plugins:cancel")}
          </AlertDialogCancel>
          <AlertDialogAction
            variant={actionVariant}
            className={cn(touchTargets && "min-h-11")}
            onClick={onConfirm}
          >
            {confirmLabel ?? t("plugins:chatCardConfirm")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export type SelectProps = {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  options: readonly { value: string; label: string }[];
};

export function Select({ label, value, onValueChange, options }: SelectProps) {
  const id = useId();
  const touchTargets = useTouchTargets();
  const layout = useContext(RecipeFormLayoutContext);
  return (
    <div
      className={cn(
        "flex min-w-0 flex-col gap-1.5",
        layout === "stacked" && "w-full",
        layout === "inline" && "min-w-32 flex-1",
      )}
    >
      <Label id={`${id}-label`} htmlFor={id} className="text-xs font-medium">
        {label}
      </Label>
      <SelectPrimitive value={value} onValueChange={onValueChange}>
        <SelectTrigger
          id={id}
          aria-labelledby={`${id}-label`}
          className={cn("w-full min-w-0", touchTargets && "min-h-11")}
        >
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {options.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
        </SelectContent>
      </SelectPrimitive>
    </div>
  );
}

/** value is the current amount and max is the total; fill is value / max. */
export type ProgressProps = { label: string; value: number; max: number };

export function Progress({ label, value, max }: ProgressProps) {
  const safeMax = Number.isFinite(max) && max > 0 ? max : 1;
  const safeValue = Number.isFinite(value) ? Math.min(safeMax, Math.max(0, value)) : 0;
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <Label className="text-xs font-medium">{label}</Label>
      <ProgressPrimitive
        value={(safeValue / safeMax) * 100}
        aria-valuenow={safeValue}
        aria-valuemax={safeMax}
        aria-label={label}
      />
    </div>
  );
}

export type EmptyStateProps = { title: string; description?: string };

export function EmptyState({ title, description }: EmptyStateProps) {
  return (
    <Empty className="min-w-0 px-3 py-4 text-left">
      <EmptyHeader>
        <EmptyTitle className="text-sm">{title}</EmptyTitle>
        {description ? <EmptyDescription>{description}</EmptyDescription> : null}
      </EmptyHeader>
    </Empty>
  );
}

export type ListItemProps = { children?: ReactNode };

export function ListItem({ children }: ListItemProps) {
  return (
    <div
      role="listitem"
      className="min-w-0 break-words rounded-md border border-border bg-card px-3 py-2 text-sm"
    >
      <RecipeButtonScope.Provider value="list-item">{children}</RecipeButtonScope.Provider>
    </div>
  );
}

export function Button({
  variant,
  size,
  className,
  ...props
}: ComponentProps<typeof ButtonPrimitive>) {
  const scope = useContext(RecipeButtonScope);
  const touchTargets = useTouchTargets();
  let defaultVariant: NonNullable<ComponentProps<typeof ButtonPrimitive>["variant"]> = "default";
  let defaultSize: NonNullable<ComponentProps<typeof ButtonPrimitive>["size"]> = "default";
  if (scope === "list-item") {
    defaultVariant = "ghost";
    defaultSize = "xs";
  } else if (scope === "task-row") {
    defaultVariant = "outline";
    defaultSize = "sm";
  }
  return (
    <ButtonPrimitive
      variant={variant ?? defaultVariant}
      size={size ?? defaultSize}
      className={cn(className, touchTargets && "control-face min-h-11")}
      {...props}
    />
  );
}

export function Badge({ variant = "secondary", ...props }: ComponentProps<typeof BadgePrimitive>) {
  return <BadgePrimitive variant={variant} {...props} />;
}

export type StackProps = { children?: ReactNode };

export function Stack({ children }: StackProps) {
  return (
    <div role="list" className={cn("flex min-w-0 flex-col gap-2")}>
      {children}
    </div>
  );
}
