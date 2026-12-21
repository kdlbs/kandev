import { cn } from "@/lib/utils";

export function TaskCreateDialogSupportingNotice({
  executorHint,
  executorSourceNotice,
  className,
}: {
  executorHint?: string | null;
  executorSourceNotice?: string | null;
  className?: string;
}) {
  if (!executorSourceNotice && !executorHint) return null;
  return (
    <div
      className={cn("flex min-w-0 flex-col gap-0.5 text-sm text-muted-foreground", className)}
      data-testid="task-create-dialog-supporting-notice"
    >
      {executorSourceNotice ? (
        <span className="text-xs text-muted-foreground">{executorSourceNotice}</span>
      ) : null}
      {executorHint ? <span className="text-xs text-muted-foreground">{executorHint}</span> : null}
    </div>
  );
}
