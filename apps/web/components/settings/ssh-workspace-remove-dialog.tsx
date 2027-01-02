import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { Checkbox } from "@kandev/ui/checkbox";
import { Button } from "@kandev/ui/button";
import type { SSHWorkspace } from "@/lib/types/http-ssh";
import { SettingsDialog } from "./settings-dialog";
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
  const title = t("executors:sshWorkspaces_removeTitle", {
    name: row.name,
    executor: executorName,
  });
  return (
    <SettingsDialog
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={title}
      description={t("executors:sshWorkspaces_removeDescription")}
      size="confirm"
      enterConfirms={false}
      contentTestId="ssh-workspace-remove-dialog"
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={onClose}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("common:cancel")}
          </Button>
          <Button
            type="button"
            variant="destructive"
            disabled={row.state === "unknown" && !acknowledged}
            onClick={() => onConfirm(acknowledged)}
            className={settingsActionClassName("cursor-pointer")}
            data-testid="ssh-workspace-remove-confirm"
          >
            {t("executors:sshWorkspaces_remove")}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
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
      </div>
    </SettingsDialog>
  );
}
