"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Textarea } from "@kandev/ui/textarea";
import { SettingsDialog } from "@/components/settings/settings-dialog";
import { SettingsField } from "@/components/settings/settings-field";
import {
  settingsActionClassName,
  settingsControlClassName,
} from "@/components/settings/settings-control";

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

const YAML_PLACEHOLDER =
  "version: 1\ntype: kandev_prompts\nprompts:\n  - name: My prompt\n    content: ...";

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
    <SettingsDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("settings:promptImportTitle")}
      size="wide"
      error={fileReadFailed ? t("settings:promptFileReadFailed") : undefined}
      footer={
        <>
          {(importLoading || fileReadPending) && (
            <span className="sr-only" role="status" aria-live="polite">
              {t(importLoading ? "settings:promptImporting" : "settings:promptReadingYaml")}
            </span>
          )}
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("settings:cancel")}
          </Button>
          <Button
            type="button"
            onClick={() => void onImport()}
            disabled={!importYaml.trim() || importLoading || fileReadPending || fileReadFailed}
            className={settingsActionClassName("cursor-pointer")}
          >
            {t("settings:promptImport")}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <SettingsField
          label={t("settings:promptUploadYaml")}
          labelProps={{ htmlFor: "prompt-import-file" }}
        >
          <input
            id="prompt-import-file"
            type="file"
            accept=".yml,.yaml"
            onChange={onFileUpload}
            disabled={importLoading}
            className="block h-7 w-full min-w-0 cursor-pointer text-xs text-muted-foreground file:mr-3 file:h-7 file:cursor-pointer file:rounded-md file:border file:border-input file:bg-muted file:px-3 file:text-xs file:font-medium file:text-foreground max-md:h-11 [@media(pointer:coarse)]:h-11"
          />
        </SettingsField>
        <SettingsField
          label={t("settings:promptPasteYaml")}
          labelProps={{ htmlFor: "prompt-import-yaml" }}
        >
          <Textarea
            id="prompt-import-yaml"
            placeholder={YAML_PLACEHOLDER}
            value={importYaml}
            onChange={(event) => onImportYamlChange(event.target.value)}
            disabled={importLoading}
            className={settingsControlClassName(
              "min-h-44 max-h-[50dvh] resize-y overflow-auto font-mono text-xs leading-relaxed",
            )}
          />
        </SettingsField>
      </div>
    </SettingsDialog>
  );
}
