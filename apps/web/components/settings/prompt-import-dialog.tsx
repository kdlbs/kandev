"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Label } from "@kandev/ui/label";
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@kandev/ui/dialog";
import { Textarea } from "@kandev/ui/textarea";
import { settingsActionClassName } from "@/components/settings/settings-control";

type PromptImportDialogProps = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  importYaml: string;
  fileReadPending: boolean;
  fileReadFailed: boolean;
  onImportYamlChange: (value: string) => void;
  onFileUpload: (event: React.ChangeEvent<HTMLInputElement>) => void;
  onImport: () => void | Promise<void>;
  importLoading: boolean;
};

// The placeholder is a sample of the kandev_prompts export payload — a wire
// format, so its keys stay untranslated.
const YAML_PLACEHOLDER =
  "version: 1\ntype: kandev_prompts\nprompts:\n  - name: My prompt\n    content: ...";

// PromptImportDialog imports saved prompts from a YAML document. It accepts an
// uploaded file or pasted YAML; the Import button stays disabled until there is
// content and no request is in flight.
export function PromptImportDialog({
  open,
  onOpenChange,
  importYaml,
  fileReadPending,
  fileReadFailed,
  onImportYamlChange,
  onFileUpload,
  onImport,
  importLoading,
}: PromptImportDialogProps) {
  const { t } = useTranslation();
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[90dvh] flex-col overflow-hidden sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t("settings:promptImportTitle")}</DialogTitle>
        </DialogHeader>
        <div className="-m-0.5 p-0.5 min-h-0 space-y-5 overflow-y-auto">
          <div className="space-y-2">
            <Label htmlFor="prompt-import-file">{t("settings:promptUploadYaml")}</Label>
            <input
              id="prompt-import-file"
              type="file"
              accept=".yml,.yaml"
              onChange={onFileUpload}
              disabled={importLoading}
              className="block w-full min-w-0 cursor-pointer text-sm text-muted-foreground file:mr-3 file:h-7 file:cursor-pointer file:rounded-md file:border file:border-input file:bg-muted file:px-3 file:py-0 file:text-xs file:font-medium file:text-foreground max-md:file:h-11 [@media(pointer:coarse)]:file:h-11"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="prompt-import-yaml">{t("settings:promptPasteYaml")}</Label>
            <Textarea
              id="prompt-import-yaml"
              placeholder={YAML_PLACEHOLDER}
              value={importYaml}
              onChange={(event) => onImportYamlChange(event.target.value)}
              disabled={importLoading}
              className="min-h-44 max-h-[50dvh] resize-y overflow-auto font-mono text-xs leading-relaxed"
            />
          </div>
        </div>
        <DialogFooter className="shrink-0">
          {(importLoading || fileReadPending) && (
            <span className="sr-only" role="status" aria-live="polite">
              {t(importLoading ? "settings:promptImporting" : "settings:promptReadingYaml")}
            </span>
          )}
          {fileReadFailed && (
            <span className="text-sm text-destructive" role="alert">
              {t("settings:promptFileReadFailed")}
            </span>
          )}
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("settings:cancel")}
          </Button>
          <Button
            onClick={onImport}
            disabled={!importYaml.trim() || importLoading || fileReadPending || fileReadFailed}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("settings:promptImport")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
