"use client";

import { useId, type FormEvent, type ReactNode } from "react";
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
import { Textarea as TextareaPrimitive } from "@kandev/ui/textarea";
import { cn } from "@kandev/ui/utils";
import { useTouchTargets } from "./use-touch-targets";

export type FormProps = { onSubmit: () => void; children?: ReactNode };

export function Form({ onSubmit, children }: FormProps) {
  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onSubmit();
  }

  return (
    <form onSubmit={handleSubmit} className="flex min-w-0 flex-col gap-3">
      {children}
    </form>
  );
}

export type InputProps = {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  type?: "text" | "number";
  placeholder?: string;
};

export function Input({ label, value, onValueChange, type = "text", placeholder }: InputProps) {
  const id = useId();
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <Label htmlFor={id} className="text-xs font-medium">
        {label}
      </Label>
      <InputPrimitive
        id={id}
        type={type}
        value={value}
        onChange={(event) => onValueChange(event.currentTarget.value)}
        placeholder={placeholder}
      />
    </div>
  );
}

export type TextareaProps = {
  label: string;
  value: string;
  onValueChange: (value: string) => void;
  placeholder?: string;
};

export function Textarea({ label, value, onValueChange, placeholder }: TextareaProps) {
  const id = useId();
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <Label htmlFor={id} className="text-xs font-medium">
        {label}
      </Label>
      <TextareaPrimitive
        id={id}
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
};

export function Checkbox({ label, checked, onCheckedChange }: CheckboxProps) {
  const id = useId();
  const touchTargets = useTouchTargets();
  return (
    <div className={cn("flex min-w-0 items-center gap-2", touchTargets && "min-h-11")}>
      <CheckboxPrimitive
        id={id}
        checked={checked}
        onCheckedChange={(next) => onCheckedChange(next === true)}
        aria-labelledby={`${id}-label`}
      />
      <Label id={`${id}-label`} htmlFor={id} className="min-w-0 cursor-pointer text-sm">
        {label}
      </Label>
    </div>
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
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <Label id={`${id}-label`} htmlFor={id} className="text-xs font-medium">
        {label}
      </Label>
      <SelectPrimitive value={value} onValueChange={onValueChange}>
        <SelectTrigger id={id} aria-labelledby={`${id}-label`} className="w-full min-w-0">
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

export type ProgressProps = { label: string; value: number; max: number };

export function Progress({ label, value, max }: ProgressProps) {
  const safeMax = Number.isFinite(max) && max > 0 ? max : 1;
  const safeValue = Number.isFinite(value) ? Math.min(safeMax, Math.max(0, value)) : 0;
  return (
    <div className="flex min-w-0 flex-col gap-1.5">
      <Label className="text-xs font-medium">{label}</Label>
      <ProgressPrimitive value={safeValue} max={safeMax} aria-label={label} />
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
      {children}
    </div>
  );
}

export type StackProps = { children?: ReactNode };

export function Stack({ children }: StackProps) {
  return (
    <div role="list" className={cn("flex min-w-0 flex-col gap-2")}>
      {children}
    </div>
  );
}
