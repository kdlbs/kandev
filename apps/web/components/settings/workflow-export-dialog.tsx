"use client";

import { IconCheck, IconCopy, IconDownload } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { useCopyToClipboard } from "@/hooks/use-copy-to-clipboard";
import { useToast } from "@/components/toast-provider";
import { settingsActionClassName } from "@/components/settings/settings-control";
import { triggerFileDownload } from "@/lib/utils/file-download";
import { Textarea } from "@kandev/ui/textarea";

type WorkflowExportDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  content: string;
  /** The downloaded file name; defaults to the workflow export. */
  fileName?: string;
};

export function WorkflowExportDialog({
  open,
  onOpenChange,
  title,
  content,
  fileName = "workflows.yaml",
}: WorkflowExportDialogProps) {
  const { t } = useTranslation();
  const { copied, copy } = useCopyToClipboard();
  const { toast } = useToast();

  function download() {
    try {
      // i18n-exempt: fixed download filename, not translated copy.
      triggerFileDownload({ fileName, content, isBinary: false });
    } catch {
      toast({ title: t("task:failedToDownloadFile") });
    }
  }

  return (
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      size="wide"
      title={title}
      contentTestId="workflow-export-dialog"
      footer={
        <>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("workflows:close")}
          </Button>
          <Button
            type="button"
            variant="outline"
            onClick={download}
            disabled={!content.trim()}
            className={settingsActionClassName("cursor-pointer")}
          >
            <IconDownload className="h-4 w-4 mr-2" />
            {t("task:download")}
          </Button>
          <Button
            type="button"
            onClick={() => copy(content)}
            className={settingsActionClassName("cursor-pointer")}
          >
            {copied ? (
              <IconCheck className="h-4 w-4 mr-2" />
            ) : (
              <IconCopy className="h-4 w-4 mr-2" />
            )}
            {copied ? t("workflows:copied") : t("workflows:copy")}
          </Button>
        </>
      }
    >
      <Textarea
        readOnly
        value={content}
        className="font-mono text-xs min-h-64 h-full max-h-96 overflow-y-auto"
      />
    </SettingsDialog>
  );
}
