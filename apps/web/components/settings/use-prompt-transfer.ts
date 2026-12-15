"use client";

import { useCallback, useState, type ChangeEvent } from "react";
import { useToast } from "@/components/toast-provider";
import { useAppStoreApi } from "@/components/state-provider";
import { refreshPrompts } from "@/lib/state/prompts-loader";
import { t } from "@/lib/i18n";
import {
  exportPrompt as fetchPromptExport,
  exportPrompts,
  importPrompts,
} from "@/lib/api";
import type { CustomPrompt } from "@/lib/types/http";

type PromptImportResult = { created: string[]; skipped: string[] };

// importResultDescription joins the created and skipped names into one toast
// line, mirroring the workflow import result wording.
function importResultDescription(result: PromptImportResult) {
  const parts: string[] = [];
  if (result.created?.length) {
    parts.push(t("settings:promptImportCreated", { names: result.created.join(", ") }));
  }
  if (result.skipped?.length) {
    parts.push(t("settings:promptImportSkipped", { names: result.skipped.join(", ") }));
  }
  return parts.join(". ");
}

function errorDescription(error: unknown) {
  return error instanceof Error ? error.message : "";
}

// usePromptTransfer owns the Settings > Prompts export and import flow: the
// shared export dialog, the import dialog, and their toasts. A successful
// import refreshes the saved list; a failure keeps the dialog and its YAML.
export function usePromptTransfer() {
  const { toast } = useToast();
  const store = useAppStoreApi();
  const [exportOpen, setExportOpen] = useState(false);
  const [exportContent, setExportContent] = useState("");
  const [exportTitle, setExportTitle] = useState("");
  const [importOpen, setImportOpen] = useState(false);
  const [importYaml, setImportYaml] = useState("");
  const [importLoading, setImportLoading] = useState(false);

  const closeExport = useCallback(() => setExportOpen(false), []);

  const runExport = useCallback(
    async (
      fetchDocument: () => Promise<string>,
      title: string,
      failedTitle: string,
    ): Promise<void> => {
      try {
        const document = await fetchDocument();
        setExportContent(document);
        setExportTitle(title);
        setExportOpen(true);
      } catch (error) {
        setExportOpen(false);
        toast({ title: failedTitle, description: errorDescription(error), variant: "error" });
      }
    },
    [toast],
  );

  const exportAll = useCallback(
    () =>
      runExport(
        () => exportPrompts({ cache: "no-store" }),
        t("settings:promptExportTitle"),
        t("settings:promptExportFailed"),
      ),
    [runExport],
  );

  const exportPrompt = useCallback(
    (prompt: CustomPrompt) =>
      runExport(
        () => fetchPromptExport(prompt.id, { cache: "no-store" }),
        t("settings:promptExportSingleTitle"),
        t("settings:promptExportSingleFailed"),
      ),
    [runExport],
  );

  const openImport = useCallback(() => setImportOpen(true), []);
  const closeImport = useCallback(() => setImportOpen(false), []);

  const handleFileUpload = useCallback((event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;
    const reader = new FileReader();
    reader.onload = (loadEvent) => setImportYaml(String(loadEvent.target?.result ?? ""));
    reader.readAsText(file);
    event.target.value = "";
  }, []);

  const submitImport = useCallback(async () => {
    const yaml = importYaml.trim();
    if (!yaml) return;
    setImportLoading(true);
    try {
      const result = await importPrompts(yaml, { cache: "no-store" });
      toast({
        title: t("settings:promptImportComplete"),
        description: importResultDescription(result),
      });
      setImportOpen(false);
      setImportYaml("");
      void refreshPrompts(store);
    } catch (error) {
      toast({
        title: t("settings:promptImportFailed"),
        description: errorDescription(error),
        variant: "error",
      });
    } finally {
      setImportLoading(false);
    }
  }, [importYaml, toast, store]);

  return {
    exportOpen,
    exportContent,
    exportTitle,
    closeExport,
    exportAll,
    exportPrompt,
    openImport,
    closeImport,
    importOpen,
    importYaml,
    setImportYaml,
    importLoading,
    submitImport,
    handleFileUpload,
  };
}