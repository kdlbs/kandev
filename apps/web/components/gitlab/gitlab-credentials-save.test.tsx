import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  SettingsSaveProvider,
  useSettingsSaveContributor,
  useSettingsSaveCoordinator,
} from "@/components/settings/settings-save-provider";

const setGitLabConfig = vi.hoisted(() => vi.fn().mockResolvedValue({}));
vi.mock("@/lib/api/domains/gitlab-api", () => ({ setGitLabConfig }));
vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: vi.fn() }) }));

import { GitLabCredentialsForm } from "./gitlab-settings";

describe("GitLabCredentialsForm coordinated save", () => {
  it("switches from glab to PAT with one atomic config request", async () => {
    render(
      <SettingsSaveProvider>
        <GitLabCredentialsForm
          canManage
          initial="glab_cli"
          initialHost="https://gitlab.example"
          host="https://gitlab.example"
          workspaceId="ws-1"
          hasToken={false}
          onChange={() => undefined}
          onSaved={() => undefined}
          onDirtyChange={() => undefined}
          onHostChange={() => undefined}
        />
      </SettingsSaveProvider>,
    );

    fireEvent.click(screen.getByRole("combobox", { name: "Authentication method" }));
    fireEvent.click(screen.getByRole("option", { name: "Personal access token" }));
    fireEvent.change(screen.getByPlaceholderText("glpat-xxxxxxxxxxxxxxxxxxxx"), {
      target: { value: "glpat-atomic" },
    });
    fireEvent.click(await screen.findByRole("button", { name: "Save changes" }));

    await waitFor(() => expect(setGitLabConfig).toHaveBeenCalledTimes(1));
    expect(setGitLabConfig).toHaveBeenCalledWith(
      {
        host: "https://gitlab.example",
        auth_method: "pat",
        token: "glpat-atomic",
      },
      { workspaceId: "ws-1" },
    );
  });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it("retains Reset and beforeunload protection for a revoked GitLab draft", async () => {
  const tree = (canManage: boolean) => (
    <SettingsSaveProvider>
      <GitLabCredentialsForm
        canManage={canManage}
        initial="pat"
        initialHost="https://gitlab.example"
        host="https://gitlab.example"
        workspaceId="ws"
        hasToken={false}
        onChange={() => undefined}
        onSaved={() => undefined}
        onDirtyChange={() => undefined}
        onHostChange={() => undefined}
      />
    </SettingsSaveProvider>
  );
  const view = render(tree(true));
  const token = screen.getByPlaceholderText("glpat-xxxxxxxxxxxxxxxxxxxx");
  fireEvent.change(token, { target: { value: "private-draft" } });
  await screen.findByRole("button", { name: "Save changes" });
  view.rerender(tree(false));
  expect(screen.getByRole("button", { name: "Save changes" })).toHaveProperty("disabled", true);
  const reset = screen.getByRole("button", { name: "Reset" });
  expect(reset).toHaveProperty("disabled", false);
  const leaving = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(leaving);
  expect(leaving.defaultPrevented).toBe(true);
  fireEvent.click(reset);
  await waitFor(() => expect(token).toHaveProperty("value", ""));
  const clean = new Event("beforeunload", { cancelable: true });
  window.dispatchEvent(clean);
  expect(clean.defaultPrevented).toBe(false);
  expect(setGitLabConfig).not.toHaveBeenCalled();
});

it.each([false, true])(
  "queued GitLab save keeps navigation safe when revoked=%s",
  async (revoked) => {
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
        id: "earlier-save",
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
    const tree = (canManage: boolean) => (
      <SettingsSaveProvider>
        <EarlierSave />
        <GitLabCredentialsForm
          canManage={canManage}
          initial="pat"
          initialHost="https://gitlab.example"
          host="https://gitlab.example"
          workspaceId="ws"
          hasToken
          onChange={() => undefined}
          onSaved={() => undefined}
          onDirtyChange={() => undefined}
          onHostChange={() => undefined}
        />
      </SettingsSaveProvider>
    );
    const view = render(tree(true));
    fireEvent.change(screen.getByPlaceholderText("glpat-xxxxxxxxxxxxxxxxxxxx"), {
      target: { value: "queued-token" },
    });
    let saving!: ReturnType<typeof coordinator.saveAll>;
    await act(async () => {
      saving = coordinator.saveAll();
      await admitted;
    });
    view.rerender(tree(!revoked));
    let canLeave = true;
    await act(async () => {
      release();
      canLeave = (await saving).canLeave;
    });
    expect(canLeave).toBe(!revoked);
    expect(setGitLabConfig).toHaveBeenCalledTimes(revoked ? 0 : 1);
  },
);
