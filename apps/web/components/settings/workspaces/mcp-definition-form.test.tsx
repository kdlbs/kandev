import { render, screen, fireEvent, act, cleanup, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { useState } from "react";
import { MCPDefinitionForm } from "./mcp-definition-form";
import {
  useSettingsSaveContributor,
  useSettingsSaveCoordinator,
  SettingsSaveProvider,
} from "@/components/settings/settings-save-provider";
vi.mock("@/components/settings/settings-save-provider", async (importOriginal) => {
  const actual =
    await importOriginal<typeof import("@/components/settings/settings-save-provider")>();
  return { ...actual, useSettingsSaveContributor: vi.fn(actual.useSettingsSaveContributor) };
});
vi.mock("@/hooks/domains/settings/use-workspace-secret-options", () => ({
  useWorkspaceSecretOptions: () => ({ items: [], loaded: true, loading: false }),
}));
it("editing description preserves argv with spaces", async () => {
  const save = vi.fn().mockResolvedValue(undefined);
  render(
    <MCPDefinitionForm
      workspaceId="ws"
      server={{
        id: "d",
        workspace_id: "ws",
        runtime_name: "docs",
        normalized_runtime_name: "docs",
        display_name: "Docs",
        enabled: true,
        execution_mode: "existing_executable",
        transport: "stdio",
        configuration: {
          command: "node",
          args: ["server.js", "--name", "Hello World", "", "  spaced  ", "C:\\Program Files\\MCP"],
        },
        source: "custom",
        revision: 1,
        created_at: "now",
        updated_at: "now",
      }}
      onSave={save}
      onClose={() => {}}
    />,
    { wrapper: SettingsSaveProvider },
  );
  fireEvent.change(screen.getByLabelText("Description"), { target: { value: "updated" } });
  const calls = vi.mocked(useSettingsSaveContributor).mock.calls;
  await act(async () => {
    await calls[calls.length - 1][0].save(calls[calls.length - 1][0].revision);
  });
  expect(save.mock.calls[0][0].configuration.args).toEqual([
    "server.js",
    "--name",
    "Hello World",
    "",
    "  spaced  ",
    "C:\\Program Files\\MCP",
  ]);
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function definitionTree(readOnly: boolean, save: () => Promise<void>, children?: React.ReactNode) {
  return (
    <SettingsSaveProvider>
      {children}
      <MCPDefinitionForm
        workspaceId="ws"
        readOnly={readOnly}
        onSave={save}
        onClose={() => undefined}
      />
    </SettingsSaveProvider>
  );
}

it("keeps Reset and navigation protection for a revoked MCP draft", async () => {
  const save = vi.fn().mockResolvedValue(undefined);
  const view = render(definitionTree(false, save));
  const description = screen.getByLabelText("Description");
  fireEvent.change(description, { target: { value: "private draft" } });
  view.rerender(definitionTree(true, save));
  expect(description).toHaveProperty("value", "private draft");
  expect(description.closest("fieldset")).toHaveProperty("disabled", true);
  expect(screen.getByRole("button", { name: "Save changes" })).toHaveProperty("disabled", true);
  const leaving = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(leaving);
  expect(leaving.defaultPrevented).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "Reset" }));
  await waitFor(() => expect(description).toHaveProperty("value", ""));
  const clean = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(clean);
  expect(clean.defaultPrevented).toBe(false);
  expect(save).not.toHaveBeenCalled();
});

it.each([false, true])("rechecks MCP queued save after revoked=%s", async (revoked) => {
  let release!: () => void;
  let started!: () => void;
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  const admitted = new Promise<void>((resolve) => {
    started = resolve;
  });
  let coordinator!: ReturnType<typeof useSettingsSaveCoordinator>;
  function EarlierSave() {
    const [dirty, setDirty] = useState(true);
    useSettingsSaveContributor({
      id: "earlier",
      revision: "one",
      isDirty: dirty,
      canSave: true,
      save: async () => {
        started();
        await gate;
        setDirty(false);
      },
      discard: () => setDirty(false),
    });
    coordinator = useSettingsSaveCoordinator();
    return null;
  }
  const save = vi.fn().mockResolvedValue(undefined);
  const view = render(definitionTree(false, save, <EarlierSave />));
  fireEvent.change(screen.getByLabelText("Runtime name"), { target: { value: "docs" } });
  fireEvent.change(screen.getByLabelText("Display name"), { target: { value: "Docs" } });
  fireEvent.change(screen.getByLabelText("Executable"), { target: { value: "node" } });
  let saving!: ReturnType<typeof coordinator.saveAll>;
  await act(async () => {
    saving = coordinator.saveAll();
    await admitted;
  });
  view.rerender(definitionTree(revoked, save, <EarlierSave />));
  let canLeave = true;
  await act(async () => {
    release();
    canLeave = (await saving).canLeave;
  });
  expect(canLeave).toBe(!revoked);
  expect(save).toHaveBeenCalledTimes(revoked ? 0 : 1);
});
