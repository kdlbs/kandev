import type { ComponentPropsWithoutRef, ReactNode } from "react";
import type { TablerIcon } from "@tabler/icons-react";
import { cn } from "@/lib/utils";

export function ComposerWarning({ className, ...props }: ComponentPropsWithoutRef<"div">) {
  return (
    <div
      {...props}
      className={cn(
        "border-border/60 bg-amber-500/5 my-1 flex flex-col gap-1 rounded-md border px-2 py-2",
        className,
      )}
    />
  );
}

export function ComposerWarningRow({
  icon: Icon,
  children,
}: {
  icon: TablerIcon;
  children: ReactNode;
}) {
  return (
    <div className="flex min-w-0 items-center gap-2">
      <Icon className="size-4 shrink-0 text-amber-600" aria-hidden="true" />
      {children}
    </div>
  );
}
