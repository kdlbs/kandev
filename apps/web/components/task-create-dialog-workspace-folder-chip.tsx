"use client";

import { IconFolder, IconX } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import type { TaskWorkspaceSelection } from "@/components/task-create-dialog-types";
import { cn } from "@/lib/utils";
import { useTranslation } from "react-i18next";

export function FolderSelectionChip({
  selection,
  invalid = false,
  repositoryLocked,
  onRemove,
}: {
  selection: Extract<TaskWorkspaceSelection, { kind: "folder" }>;
  invalid?: boolean;
  repositoryLocked?: boolean;
  onRemove: () => void;
}) {
  const { t } = useTranslation();
  const label = selection.displayName || folderLeafName(selection.localPath);
  return (
    <div
      className={cn(
        "inline-flex min-h-7 min-w-0 max-w-full items-center gap-1.5 rounded-md border px-2 text-xs text-foreground",
        invalid ? "border-destructive/60 bg-destructive/10" : "border-border/60 bg-primary/10",
      )}
      data-slot="folder-row"
      data-testid="workspace-folder-selection"
      data-invalid={invalid ? "true" : undefined}
      aria-invalid={invalid || undefined}
      title={selection.localPath}
    >
      <IconFolder className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
      <span className="max-w-[220px] truncate">{label}</span>
      {repositoryLocked ? null : (
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className="size-6 shrink-0 rounded-sm p-0 [@media(pointer:coarse)]:size-9"
          onClick={onRemove}
          aria-label={t("task:removeWorkspaceFolder")}
          data-testid="remove-workspace-folder"
        >
          <IconX className="size-3.5" aria-hidden="true" />
        </Button>
      )}
    </div>
  );
}

function folderLeafName(path: string): string {
  const trimmed = path.replace(/[\\/]+$/, "");
  if (!trimmed) return path;
  const index = Math.max(trimmed.lastIndexOf("/"), trimmed.lastIndexOf("\\"));
  return index >= 0 ? trimmed.slice(index + 1) || trimmed : trimmed;
}
