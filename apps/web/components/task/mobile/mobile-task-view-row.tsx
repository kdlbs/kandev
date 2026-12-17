import type { ReactNode } from "react";
import { IconCheck } from "@tabler/icons-react";
import { cn } from "@/lib/utils";

export function MobileTaskViewRow({
  label,
  icon,
  decoration,
  current,
  onSelect,
  testId,
  description,
}: {
  label: string;
  icon: ReactNode;
  decoration?: ReactNode;
  current?: boolean;
  onSelect: () => void;
  testId?: string;
  description?: string;
}) {
  return (
    <button
      type="button"
      className={cn(
        "flex min-h-11 w-full min-w-0 cursor-pointer items-center gap-3 rounded-md px-3 py-2 text-left text-sm hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring",
        current && "bg-muted font-medium",
      )}
      aria-current={current || undefined}
      aria-description={description}
      aria-label={label}
      data-testid={testId}
      onClick={onSelect}
    >
      <span className="shrink-0 text-muted-foreground" aria-hidden="true">
        {icon}
      </span>
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {decoration}
      {current && <IconCheck className="size-4 shrink-0" aria-hidden="true" />}
    </button>
  );
}
