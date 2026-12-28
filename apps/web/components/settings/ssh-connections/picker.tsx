"use client";
import { useState } from "react";
import { Button } from "@kandev/ui/button";
import { Label } from "@kandev/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Drawer, DrawerContent, DrawerHeader, DrawerTitle, DrawerTrigger } from "@kandev/ui/drawer";
import { useTouchDrawer } from "@/hooks/use-compact-task-chrome";
import { settingsControlClassName } from "../settings-control";
export function ConnectionPicker({
  id,
  label,
  value,
  options,
  onChange,
  disabled = false,
}: {
  id: string;
  label: string;
  value: string;
  options: {
    value: string;
    label: string;
    description?: string;
    disabled?: boolean;
    reason?: string;
  }[];
  onChange: (value: string) => void;
  disabled?: boolean;
}) {
  const touch = useTouchDrawer();
  const [open, setOpen] = useState(false);
  return (
    <div className="space-y-1 min-w-0">
      <Label htmlFor={id}>{label}</Label>
      {touch ? (
        <Drawer open={open} onOpenChange={setOpen}>
          <DrawerTrigger asChild>
            <Button
              id={id}
              type="button"
              variant="outline"
              disabled={disabled}
              className="min-h-11 w-full justify-between text-left"
            >
              <span className="truncate">
                {options.find((option) => option.value === value)?.label ?? options[0]?.label}
              </span>
            </Button>
          </DrawerTrigger>
          <DrawerContent aria-describedby={undefined}>
            <DrawerHeader>
              <DrawerTitle>{label}</DrawerTitle>
            </DrawerHeader>
            <div
              role="listbox"
              aria-label={label}
              className="max-h-[60dvh] overflow-y-auto overscroll-contain px-4 pb-[max(1rem,env(safe-area-inset-bottom))]"
            >
              {options.map((option) => (
                <Button
                  key={option.value}
                  data-connection-value={option.value}
                  type="button"
                  role="option"
                  aria-selected={option.value === value}
                  disabled={option.disabled}
                  variant={option.value === value ? "secondary" : "ghost"}
                  className="min-h-11 w-full justify-start whitespace-normal text-left"
                  onClick={() => {
                    onChange(option.value);
                    setOpen(false);
                  }}
                >
                  <span>
                    <span className="block">{option.label}</span>
                    <span className="block text-xs text-muted-foreground">
                      {[option.description, option.reason].filter(Boolean).join(" · ")}
                    </span>
                  </span>
                </Button>
              ))}
            </div>
          </DrawerContent>
        </Drawer>
      ) : (
        <DesktopConnectionPicker {...{ id, value, options, disabled, open, setOpen, onChange }} />
      )}
    </div>
  );
}

function DesktopConnectionPicker({
  id,
  value,
  options,
  disabled,
  open,
  setOpen,
  onChange,
}: Omit<Parameters<typeof ConnectionPicker>[0], "label"> & {
  open: boolean;
  setOpen: (open: boolean) => void;
}) {
  return (
    <Select
      value={value || "__none__"}
      disabled={disabled}
      open={open}
      onOpenChange={setOpen}
      onValueChange={(selected) => {
        onChange(selected === "__none__" ? "" : selected);
      }}
    >
      <SelectTrigger id={id} className={settingsControlClassName("w-full")}>
        <SelectValue placeholder={options.find((option) => !option.value)?.label}>
          {options.find((option) => option.value === value)?.label}
        </SelectValue>
      </SelectTrigger>
      <SelectContent>
        {options.map((option) => (
          <SelectItem
            data-connection-value={option.value}
            key={option.value}
            value={option.value || "__none__"}
            disabled={option.disabled}
          >
            <span className="block">{option.label}</span>
            <span className="block text-xs text-muted-foreground">
              {[option.description, option.reason].filter(Boolean).join(" · ")}
            </span>
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
