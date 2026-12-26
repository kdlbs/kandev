import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { CustomPrompt } from "@/lib/types/http";
import { SettingsSaveProvider } from "./settings-save-provider";
import { PromptsSettings } from "./prompts-settings";

const mocks = vi.hoisted(() => ({
  createPrompt: vi.fn(),
  deletePrompt: vi.fn(),
  updatePrompt: vi.fn(),
  exportPrompts: vi.fn(),
  exportPrompt: vi.fn(),
  importPrompts: vi.fn(),
  refreshPrompts: vi.fn(),
  triggerFileDownload: vi.fn(),
  setPrompts: vi.fn(),
  toast: vi.fn(),
  prompts: [] as CustomPrompt[],
  promptEditor: vi.fn(),
  sync: {
    config: null,
    loading: false,
    syncing: false,
    reset: vi.fn(),
    handleSyncNow: vi.fn(),
  },
}));

// Prompt Sync has its own tests; this file covers prompt export and import.
// The real usePromptSyncEntry stays wired to the toolbar button; only the
// section renders nothing here.
vi.mock("@/components/settings/prompt-sync-section", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/components/settings/prompt-sync-section")>();
  return { ...actual, PromptSyncSection: () => null };
});

vi.mock("@/hooks/domains/settings/use-prompt-sync", () => ({
  usePromptSync: () => mocks.sync,
}));

vi.mock("@/hooks/domains/settings/use-custom-prompts", () => ({
  useCustomPrompts: () => ({ loaded: true }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStoreApi: () => ({ getState: () => ({ prompts: { items: mocks.prompts } }) }),
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      prompts: { items: mocks.prompts },
      setPrompts: mocks.setPrompts,
      workspaces: { activeId: "ws-1" },
    }),
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isFinePointer: true, isMobile: false }),
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: mocks.toast }),
}));
vi.mock("@/components/settings/settings-prompt-editor", () => ({
  SettingsPromptEditor: (props: Record<string, unknown>) => {
    mocks.promptEditor(props);
    return (
      <textarea
        data-testid={props.testId as string}
        value={props.value as string}
        onChange={(event) => (props.onChange as (value: string) => void)(event.target.value)}
        placeholder="Prompt content"
      />
    );
  },
}));

vi.mock("@/lib/api", () => ({
  createPrompt: mocks.createPrompt,
  deletePrompt: mocks.deletePrompt,
  updatePrompt: mocks.updatePrompt,
  exportPrompts: mocks.exportPrompts,
  exportPrompt: mocks.exportPrompt,
  importPrompts: mocks.importPrompts,
}));

vi.mock("@/lib/state/prompts-loader", () => ({
  invalidatePrompts: vi.fn(),
  loadPrompts: vi.fn(),
  refreshPrompts: mocks.refreshPrompts,
}));

vi.mock("@/lib/utils/file-download", () => ({
  fileBasename: vi.fn(),
  triggerBlobDownload: vi.fn(),
  triggerFileDownload: mocks.triggerFileDownload,
  triggerUrlDownload: vi.fn(),
}));

const promptCreateButtonTestId = "prompt-create-button";
const promptExportButtonTestId = "prompt-export-button";
const promptEditButtonTestId = "prompt-edit-button";
const saveChangesLabel = "Save changes";
const promptId = "prompt-1";
const promptName = "Review";
const promptContent = "Review this change";
const promptRowTestId = "prompt-list-item";
const promptContentInputTestId = "prompt-content-input";
const promptSyncLabel = "Prompt Sync";
const exportAllLabel = "Export all";
const importLabel = "Import";
const pasteYamlLabel = "Or paste YAML";
const exportDocument = "version: 1\ntype: kandev_prompts\nprompts: []\n";
const singleExportDocument =
  "version: 1\ntype: kandev_prompts\nprompts:\n  - name: Review\n    content: Review this change\n";

beforeEach(() => {
  vi.clearAllMocks();
  mocks.prompts = [];
  mocks.setPrompts.mockImplementation((next: CustomPrompt[]) => {
    mocks.prompts = next;
  });
});

afterEach(cleanup);

const existingPrompt: CustomPrompt = {
  id: promptId,
  name: promptName,
  content: promptContent,
  builtin: false,
  created_at: "2026-08-20T10:00:00Z",
  updated_at: "2026-08-20T10:00:00Z",
};

function renderPromptSettings() {
  mocks.prompts = [existingPrompt];
  return render(
    <SettingsSaveProvider>
      <PromptsSettings />
    </SettingsSaveProvider>,
  );
}
describe("PromptsSettings prompt transfer toolbar", () => {
  it("places the Prompt Sync entry before Export all, Import, and Add prompt", () => {
    renderPromptSettings();
    const toolbar = screen.getByTestId(promptCreateButtonTestId).parentElement;
    expect(toolbar).toBeTruthy();
    const labels = Array.from(toolbar!.querySelectorAll("button")).map((button) =>
      button.textContent?.trim(),
    );
    expect(labels).toEqual([promptSyncLabel, exportAllLabel, importLabel, "Add prompt"]);
  });

  it("opens the Prompt Sync dialog from the toolbar entry", () => {
    renderPromptSettings();
    fireEvent.click(screen.getByTestId("prompt-sync-open"));
    expect(mocks.sync.reset).toHaveBeenCalledWith(null);
  });

  it("places the row Export button before the open or edit button", () => {
    renderPromptSettings();
    const row = screen.getByTestId(promptRowTestId);
    const order = Array.from(
      within(row).getByTestId("prompt-row-trailing").querySelectorAll("button"),
    ).map((button) => button.getAttribute("data-testid"));
    expect(order[0]).toBe(promptExportButtonTestId);
    expect(order).toContain(promptEditButtonTestId);
  });

  it("disables the toolbar and row Export during create and edit", () => {
    renderPromptSettings();
    const exportAll = screen.getByRole("button", { name: exportAllLabel });
    const importButton = screen.getByRole("button", { name: importLabel });
    const rowExport = screen.getByTestId(promptExportButtonTestId);
    expect(exportAll.hasAttribute("disabled")).toBe(false);
    expect(importButton.hasAttribute("disabled")).toBe(false);
    expect(rowExport.hasAttribute("disabled")).toBe(false);

    fireEvent.click(screen.getByTestId(promptCreateButtonTestId));
    expect(exportAll.hasAttribute("disabled")).toBe(true);
    expect(importButton.hasAttribute("disabled")).toBe(true);
    expect(rowExport.hasAttribute("disabled")).toBe(true);

    fireEvent.click(
      within(screen.getByTestId("prompt-create-form")).getByRole("button", { name: "Cancel" }),
    );
    expect(exportAll.hasAttribute("disabled")).toBe(false);
    expect(rowExport.hasAttribute("disabled")).toBe(false);

    const row = screen.getByTestId(promptRowTestId);
    fireEvent.click(within(row).getByTestId(promptEditButtonTestId));
    fireEvent.change(within(row).getByTestId(promptContentInputTestId), {
      target: { value: "Dirty draft" },
    });
    expect(exportAll.hasAttribute("disabled")).toBe(true);
    expect(importButton.hasAttribute("disabled")).toBe(true);
    expect(rowExport.hasAttribute("disabled")).toBe(true);
  });

  it("disables the transfer actions while a save request runs", async () => {
    mocks.updatePrompt.mockReturnValue(new Promise<CustomPrompt>(() => undefined));
    renderPromptSettings();
    const row = screen.getByTestId(promptRowTestId);
    fireEvent.click(within(row).getByTestId(promptEditButtonTestId));
    fireEvent.change(within(row).getByTestId(promptContentInputTestId), {
      target: { value: "Save me" },
    });
    fireEvent.click(screen.getByRole("button", { name: saveChangesLabel }));

    await waitFor(() => expect(mocks.updatePrompt).toHaveBeenCalledTimes(1));
    expect(screen.getByRole("button", { name: exportAllLabel }).hasAttribute("disabled")).toBe(
      true,
    );
    expect(screen.getByRole("button", { name: importLabel }).hasAttribute("disabled")).toBe(true);
    expect(screen.getByTestId(promptExportButtonTestId).hasAttribute("disabled")).toBe(true);
  });
});

describe("PromptsSettings export", () => {
  it("opens the export dialog with the all-prompts document and downloads prompts.yaml", async () => {
    mocks.exportPrompts.mockResolvedValueOnce(exportDocument);
    renderPromptSettings();

    fireEvent.click(screen.getByRole("button", { name: exportAllLabel }));

    await waitFor(() => expect(mocks.exportPrompts).toHaveBeenCalledWith({ cache: "no-store" }));
    const dialog = await screen.findByRole("dialog", { name: "Export prompts" });
    const document = within(dialog).getByRole("textbox") as HTMLTextAreaElement;
    expect(document.value).toBe(exportDocument);
    fireEvent.click(within(dialog).getByRole("button", { name: "Download" }));
    expect(mocks.triggerFileDownload).toHaveBeenCalledWith({
      fileName: "prompts.yaml",
      content: exportDocument,
      isBinary: false,
    });
  });

  it("exports one prompt from its row with a single-prompt document", async () => {
    mocks.exportPrompt.mockResolvedValueOnce(singleExportDocument);
    renderPromptSettings();

    fireEvent.click(
      within(screen.getByTestId(promptRowTestId)).getByTestId(promptExportButtonTestId),
    );

    await waitFor(() =>
      expect(mocks.exportPrompt).toHaveBeenCalledWith(promptId, { cache: "no-store" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Export prompt" });
    expect((within(dialog).getByRole("textbox") as HTMLTextAreaElement).value).toBe(
      singleExportDocument,
    );
  });

  it("toasts the reason and opens no dialog when the export fails", async () => {
    mocks.exportPrompts.mockRejectedValueOnce(new Error("export failed"));
    renderPromptSettings();

    fireEvent.click(screen.getByRole("button", { name: exportAllLabel }));

    await waitFor(() =>
      expect(mocks.toast).toHaveBeenCalledWith({
        title: "Failed to export prompts",
        description: "export failed",
        variant: "error",
      }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("PromptsSettings import", () => {
  it("imports pasted YAML, toasts created and skipped names, and refreshes the list", async () => {
    mocks.importPrompts.mockResolvedValueOnce({ created: ["New one"], skipped: ["Review"] });
    renderPromptSettings();

    fireEvent.click(screen.getByRole("button", { name: importLabel }));

    const dialog = screen.getByRole("dialog", { name: "Import prompts" });
    const fileInput = within(dialog).getByLabelText("Upload YAML file") as HTMLInputElement;
    expect(fileInput.getAttribute("accept")).toBe(".yml,.yaml");
    const paste = within(dialog).getByLabelText(pasteYamlLabel) as HTMLTextAreaElement;
    const importButton = within(dialog).getByRole("button", { name: importLabel });
    expect(importButton.hasAttribute("disabled")).toBe(true);

    fireEvent.change(paste, { target: { value: "version: 1\n" } });
    expect(importButton.hasAttribute("disabled")).toBe(false);
    fireEvent.click(importButton);

    await waitFor(() =>
      expect(mocks.importPrompts).toHaveBeenCalledWith("version: 1", { cache: "no-store" }),
    );
    expect(mocks.refreshPrompts).toHaveBeenCalledTimes(1);
    expect(mocks.toast).toHaveBeenCalledWith({
      title: "Import complete",
      description: "Created: New one. Skipped (already exist): Review",
    });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("keeps the dialog and its YAML and toasts the backend reason when the import is rejected", async () => {
    mocks.importPrompts.mockRejectedValueOnce(new Error("document has invalid entries"));
    renderPromptSettings();

    fireEvent.click(screen.getByRole("button", { name: importLabel }));

    const dialog = screen.getByRole("dialog", { name: "Import prompts" });
    const paste = within(dialog).getByLabelText(pasteYamlLabel) as HTMLTextAreaElement;
    fireEvent.change(paste, { target: { value: "bad: document" } });
    fireEvent.click(within(dialog).getByRole("button", { name: importLabel }));

    await waitFor(() =>
      expect(mocks.toast).toHaveBeenCalledWith({
        title: "Failed to import prompts",
        description: "document has invalid entries",
        variant: "error",
      }),
    );
    expect((within(dialog).getByLabelText(pasteYamlLabel) as HTMLTextAreaElement).value).toBe(
      "bad: document",
    );
    expect(mocks.refreshPrompts).not.toHaveBeenCalled();
  });
});
