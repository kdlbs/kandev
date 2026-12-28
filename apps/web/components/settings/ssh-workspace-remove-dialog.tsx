import { useId, useState } from "react";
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
} from "@kandev/ui/alert-dialog";
import { Checkbox } from "@kandev/ui/checkbox";
import type { SSHWorkspace } from "@/lib/types/http-ssh";
import { settingsActionClassName } from "./settings-control";

export function SSHWorkspaceRemoveDialog({
  row,
  executorName,
  onClose,
  onConfirm,
}: {
  row: SSHWorkspace;
  executorName: string;
  onClose: () => void;
  onConfirm: (acknowledged: boolean) => void;
}) {
  const { t } = useTranslation();
  const [acknowledged, setAcknowledged] = useState(false);
  const id = useId();
  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
    >
      <AlertDialogContent
        enterConfirms={false}
        className="max-h-[90dvh] max-w-[calc(100vw-2rem)] overflow-y-auto sm:max-w-md"
        data-testid="ssh-workspace-remove-dialog"
      >
        <AlertDialogHeader>
          <AlertDialogTitle className="[overflow-wrap:anywhere]">
            {t("executors:sshWorkspaces_removeTitle", { name: row.name, executor: executorName })}
          </AlertDialogTitle>
          <AlertDialogDescription className="text-left">
            {t("executors:sshWorkspaces_removeDescription")}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <p className="text-sm text-muted-foreground [overflow-wrap:anywhere]">{row.root}</p>
        {row.state === "unknown" && (
          <label
            htmlFor={id}
            className="flex cursor-pointer items-start gap-3 text-sm max-md:min-h-11 [@media(pointer:coarse)]:min-h-11"
          >
            <Checkbox
              id={id}
              checked={acknowledged}
              onCheckedChange={(value) => setAcknowledged(value === true)}
              className="mt-0.5 shrink-0"
            />
            <span>{t("executors:sshWorkspaces_acknowledgeUnknown")}</span>
          </label>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel className={settingsActionClassName("cursor-pointer max-md:w-full")}>
            {t("common:cancel")}
          </AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={row.state === "unknown" && !acknowledged}
            onClick={() => onConfirm(acknowledged)}
            className={settingsActionClassName("cursor-pointer max-md:w-full")}
            data-testid="ssh-workspace-remove-confirm"
          >
            {t("executors:sshWorkspaces_remove")}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
