"use client";

import { useCallback, useRef, useState, type ChangeEvent } from "react";
import { useToast } from "@/components/toast-provider";
import { useAppStoreApi } from "@/components/state-provider";
import { refreshPrompts } from "@/lib/state/prompts-loader";
import { t } from "@/lib/i18n";
import { exportPrompt as fetchPromptExport, exportPrompts, importPrompts } from "@/lib/api";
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

// useImportYamlField owns the import dialog's YAML field. A manual edit and a
// dialog close supersede any pending file read, so a late FileReader result
// never overwrites newer user state.
function useImportYamlField() {
  const [yaml, setYaml] = useState("");
  const readSeq = useRef(0);

  const setImportYaml = useCallback((value: string) => {
    readSeq.current += 1;
    setYaml(value);
  }, []);

  const invalidateReads = useCallback(() => {
    readSeq.current += 1;
  }, []);

  const handleFileUpload = useCallback((event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (!file) return;
    readSeq.current += 1;
    const seq = readSeq.current;
    const reader = new FileReader();
    reader.onload = (loadEvent) => {
      if (readSeq.current !== seq) return;
      setYaml(String(loadEvent.target?.result ?? ""));
    };
    reader.readAsText(file);
    event.target.value = "";
  }, []);

  return { yaml, setImportYaml, invalidateReads, handleFileUpload };
}

// usePromptTransfer owns the Settings > Prompts export and import flow: the
// shared export dialog, the import dialog, and their toasts. A successful
// import refreshes the saved list; a failure keeps the dialog and its YAML.
// Export completions apply only while their request stays the latest user
// action, so a superseded request never overwrites newer state.
export function usePromptTransfer() {
  const { toast } = useToast();
  const store = useAppStoreApi();
  const [exportOpen, setExportOpen] = useState(false);
  const [exportContent, setExportContent] = useState("");
  const [exportTitle, setExportTitle] = useState("");
  const [importOpen, setImportOpen] = useState(false);
  const [importLoading, setImportLoading] = useState(false);
  const exportSeq = useRef(0);
  const {
    yaml: importYaml,
    setImportYaml,
    invalidateReads,
    handleFileUpload,
  } = useImportYamlField();

  const closeExport = useCallback(() => setExportOpen(false), []);

  const runExport = useCallback(
    async (
      fetchDocument: () => Promise<string>,
      title: string,
      failedTitle: string,
    ): Promise<void> => {
      const seq = ++exportSeq.current;
      try {
        const document = await fetchDocument();
        if (exportSeq.current !== seq) return;
        setExportContent(document);
        setExportTitle(title);
        setExportOpen(true);
      } catch (error) {
        if (exportSeq.current !== seq) return;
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
  const closeImport = useCallback(() => {
    invalidateReads();
    setImportOpen(false);
  }, [invalidateReads]);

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
  }, [importYaml, setImportYaml, toast, store]);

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
