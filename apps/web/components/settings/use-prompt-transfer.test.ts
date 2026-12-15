import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ChangeEvent } from "react";

import type { CustomPrompt } from "@/lib/types/http";
import { usePromptTransfer } from "./use-prompt-transfer";

const mocks = vi.hoisted(() => ({
  exportPrompts: vi.fn(),
  exportPrompt: vi.fn(),
  importPrompts: vi.fn(),
  toast: vi.fn(),
  refreshPrompts: vi.fn(),
}));

vi.mock("@/lib/api", () => ({
  exportPrompts: mocks.exportPrompts,
  exportPrompt: mocks.exportPrompt,
  importPrompts: mocks.importPrompts,
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: mocks.toast }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => ({ getState: () => ({}) }),
}));

vi.mock("@/lib/state/prompts-loader", () => ({
  refreshPrompts: mocks.refreshPrompts,
}));

const prompt: CustomPrompt = {
  id: "prompt-1",
  name: "Review",
  content: "Review this change",
  builtin: false,
  created_at: "2026-08-20T10:00:00Z",
  updated_at: "2026-08-20T10:00:00Z",
};

const DOCUMENT = "version: 1\ntype: kandev_prompts\nprompts: []\n";
const YAML_DOC = "version: 1\n";

beforeEach(() => {
  vi.clearAllMocks();
});

afterEach(cleanup);

describe("usePromptTransfer export", () => {
  it("exportAll fetches the document and opens the export dialog", async () => {
    mocks.exportPrompts.mockResolvedValueOnce(DOCUMENT);
    const { result } = renderHook(() => usePromptTransfer());

    await act(async () => {
      await result.current.exportAll();
    });

    expect(mocks.exportPrompts).toHaveBeenCalledWith({ cache: "no-store" });
    expect(result.current.exportOpen).toBe(true);
    expect(result.current.exportContent).toBe(DOCUMENT);
    expect(result.current.exportTitle).toBe("Export prompts");
    expect(mocks.toast).not.toHaveBeenCalled();
  });

  it("exportAll failure toasts the reason and keeps the dialog closed", async () => {
    mocks.exportPrompts.mockRejectedValueOnce(new Error("export failed"));
    const { result } = renderHook(() => usePromptTransfer());

    await act(async () => {
      await result.current.exportAll();
    });

    expect(result.current.exportOpen).toBe(false);
    expect(mocks.toast).toHaveBeenCalledWith({
      title: "Failed to export prompts",
      description: "export failed",
      variant: "error",
    });
  });

  it("exportPrompt fetches the single-prompt document by id", async () => {
    mocks.exportPrompt.mockResolvedValueOnce(DOCUMENT);
    const { result } = renderHook(() => usePromptTransfer());

    await act(async () => {
      await result.current.exportPrompt(prompt);
    });

    expect(mocks.exportPrompt).toHaveBeenCalledWith("prompt-1", { cache: "no-store" });
    expect(result.current.exportOpen).toBe(true);
    expect(result.current.exportTitle).toBe("Export prompt");
    expect(result.current.exportContent).toBe(DOCUMENT);
  });

  it("exportPrompt failure toasts the backend reason and shows no dialog", async () => {
    mocks.exportPrompt.mockRejectedValueOnce(new Error("prompt not found"));
    const { result } = renderHook(() => usePromptTransfer());

    await act(async () => {
      await result.current.exportPrompt(prompt);
    });

    expect(result.current.exportOpen).toBe(false);
    expect(mocks.toast).toHaveBeenCalledWith({
      title: "Failed to export prompt",
      description: "prompt not found",
      variant: "error",
    });
  });

  it("closeExport closes the shared export dialog", async () => {
    mocks.exportPrompts.mockResolvedValueOnce(DOCUMENT);
    const { result } = renderHook(() => usePromptTransfer());

    await act(async () => {
      await result.current.exportAll();
    });
    act(() => {
      result.current.closeExport();
    });

    expect(result.current.exportOpen).toBe(false);
  });
});

describe("usePromptTransfer import", () => {
  it("openImport opens the dialog and closeImport closes it", () => {
    const { result } = renderHook(() => usePromptTransfer());
    expect(result.current.importOpen).toBe(false);

    act(() => {
      result.current.openImport();
    });

    expect(result.current.importOpen).toBe(true);
    act(() => {
      result.current.closeImport();
    });
    expect(result.current.importOpen).toBe(false);
  });

  it("submitImport posts the pasted YAML, toasts the result, and refreshes the list", async () => {
    mocks.importPrompts.mockResolvedValueOnce({ created: ["New one"], skipped: ["Review"] });
    const { result } = renderHook(() => usePromptTransfer());

    act(() => {
      result.current.openImport();
      result.current.setImportYaml(YAML_DOC);
    });
    await act(async () => {
      await result.current.submitImport();
    });

    expect(mocks.importPrompts).toHaveBeenCalledWith("version: 1", { cache: "no-store" });
    expect(result.current.importOpen).toBe(false);
    expect(result.current.importYaml).toBe("");
    expect(mocks.refreshPrompts).toHaveBeenCalledTimes(1);
    expect(mocks.toast).toHaveBeenCalledWith({
      title: "Import complete",
      description: "Created: New one. Skipped (already exist): Review",
    });
  });

  it("submitImport skips a blank document without calling the API", async () => {
    const { result } = renderHook(() => usePromptTransfer());

    act(() => {
      result.current.openImport();
      result.current.setImportYaml("   ");
    });
    await act(async () => {
      await result.current.submitImport();
    });

    expect(mocks.importPrompts).not.toHaveBeenCalled();
    expect(result.current.importOpen).toBe(true);
  });

  it("submitImport failure keeps the dialog and its YAML and toasts the reason", async () => {
    mocks.importPrompts.mockRejectedValueOnce(new Error("document has invalid entries"));
    const { result } = renderHook(() => usePromptTransfer());

    act(() => {
      result.current.openImport();
      result.current.setImportYaml("bad: document");
    });
    await act(async () => {
      await result.current.submitImport();
    });

    expect(result.current.importOpen).toBe(true);
    expect(result.current.importYaml).toBe("bad: document");
    expect(mocks.refreshPrompts).not.toHaveBeenCalled();
    expect(mocks.toast).toHaveBeenCalledWith({
      title: "Failed to import prompts",
      description: "document has invalid entries",
      variant: "error",
    });
  });

  it("submitImport reports loading while the request runs", async () => {
    let finish: (result: { created: string[]; skipped: string[] }) => void = () => undefined;
    mocks.importPrompts.mockReturnValueOnce(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    const { result } = renderHook(() => usePromptTransfer());

    act(() => {
      result.current.openImport();
      result.current.setImportYaml(YAML_DOC);
    });
    act(() => {
      void result.current.submitImport();
    });

    expect(result.current.importLoading).toBe(true);
    await act(async () => {
      finish({ created: [], skipped: [] });
    });

    expect(result.current.importLoading).toBe(false);
    expect(result.current.importOpen).toBe(false);
  });

  it("handleFileUpload reads the selected file into the YAML field", async () => {
    const { result } = renderHook(() => usePromptTransfer());
    const file = new File([YAML_DOC], "prompts.yaml", { type: "text/yaml" });
    const target = { files: [file], value: "prompts.yaml" };

    act(() => {
      result.current.handleFileUpload({ target } as unknown as ChangeEvent<HTMLInputElement>);
    });

    await waitFor(() => expect(result.current.importYaml).toBe(YAML_DOC));
    expect(target.value).toBe("");
  });
});