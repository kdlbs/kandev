import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ExecutorProvider } from "@/lib/types/http";
import { PluginExecutorProfileDialog } from "./plugin-executor-profile-dialog";

vi.mock("./executor-ownership", () => ({ ExecutorOwnerChoice: () => null }));

const REGION = "Region";
const PROFILE_SCHEMA = {
  type: "object",
  properties: { region: { type: "string", title: REGION } },
};
const PROVIDER: ExecutorProvider = {
  executor_id: "executor-1",
  identity: "plugin:test:provider",
  plugin_id: "test",
  installation_id: "install-1",
  key: "provider",
  contract_version: 1,
  display_name: "Test provider",
  description: "Provider fixture",
  profile_schema: PROFILE_SCHEMA,
  capabilities: {
    terminal: true,
    files: true,
    git: true,
    embedded_editor: false,
    preview: false,
    reattach: true,
    retention: "persistent",
  },
  available: true,
};

afterEach(() => cleanup());

describe("plugin executor profile creation dialog", () => {
  it("keeps typed values when an equal provider schema is supplied again", () => {
    const props = {
      open: true,
      onOpenChange: vi.fn(),
      executorId: "executor-1",
      provider: PROVIDER,
    };
    const view = render(<PluginExecutorProfileDialog {...props} />);
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "E2E plugin profile" } });
    fireEvent.change(screen.getByLabelText(REGION), { target: { value: "eu-west-1" } });

    view.rerender(
      <PluginExecutorProfileDialog
        {...props}
        provider={{ ...PROVIDER, profile_schema: structuredClone(PROFILE_SCHEMA) }}
      />,
    );

    expect((screen.getByLabelText("Name") as HTMLInputElement).value).toBe("E2E plugin profile");
    expect((screen.getByLabelText(REGION) as HTMLInputElement).value).toBe("eu-west-1");
  });
});
