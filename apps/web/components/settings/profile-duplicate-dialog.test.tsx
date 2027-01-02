import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Agent, AgentProfile } from "@/lib/types/http";
import {
  ProfileDuplicateDialog,
  type ProfileDuplicateDialogProps,
} from "./profile-duplicate-dialog";

const duplicate = vi.fn<(id: string, payload: unknown) => Promise<AgentProfile>>();

vi.mock("@/app/actions/agents", () => ({
  duplicateAgentProfileAction: (id: string, payload: unknown) => duplicate(id, payload),
}));
vi.mock("@/app/settings/agents/[agentId]/profiles/[profileId]/use-agent-profile-settings", () => ({
  useAgentModelConfig: () => ({ modelConfig: {}, permissionSettings: {} }),
}));
vi.mock("@/components/settings/profile-form-fields", () => ({
  useProfileFormModel: () => ({ capabilityResult: {} }),
}));
vi.mock("@/components/settings/profile-capabilities-row", () => ({
  ProfileCapabilitiesSection: ({ onChange }: { onChange: (patch: object) => void }) => (
    <>
      <button type="button" onClick={() => onChange({ model: "mock-smart" })}>
        pick model
      </button>
      <button type="button" onClick={() => onChange({ cli_flags: [] })}>
        drop tier flag
      </button>
    </>
  ),
}));

const COPY_NAME = "Default Copy";
const agent = { id: "a1", name: "mock-agent", profiles: [] } as unknown as Agent;
const source = { id: "p1", name: "Default", model: "mock-fast" } as unknown as AgentProfile;
const copy = { id: "p2", name: COPY_NAME } as unknown as AgentProfile;

function renderDialog(overrides: Partial<ProfileDuplicateDialogProps> = {}) {
  const props = {
    open: true,
    onOpenChange: vi.fn(),
    agent,
    source,
    onDuplicated: vi.fn(),
    ...overrides,
  };
  render(<ProfileDuplicateDialog {...props} />);
  return props;
}

const submit = () => fireEvent.click(screen.getByTestId("profile-duplicate-confirm"));
const nameInput = () => screen.getByRole("textbox") as HTMLInputElement;

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("ProfileDuplicateDialog", () => {
  it("creates one copy from the page edits, the chosen model and the MCP draft", async () => {
    duplicate.mockResolvedValue(copy);
    const props = renderDialog({
      changes: { command_prefix: "wrap --" },
      pendingMcp: () => ({
        enabled: true,
        servers: '{"mcpServers":{"a":{"type":"stdio","command":"x"}}}',
        meta: {},
        error: null,
      }),
    });
    expect(nameInput().value).toBe(COPY_NAME);

    fireEvent.click(screen.getByRole("button", { name: "pick model" }));
    submit();
    submit();

    await waitFor(() => expect(props.onDuplicated).toHaveBeenCalledWith(copy));
    expect(duplicate).toHaveBeenCalledTimes(1);
    expect(duplicate).toHaveBeenCalledWith("p1", {
      changes: { command_prefix: "wrap --", model: "mock-smart", name: COPY_NAME },
      mcp_config: {
        enabled: true,
        mcpServers: { a: { type: "stdio", command: "x" } },
        meta: {},
      },
    });
  });

  it("asks for a name before sending anything", () => {
    renderDialog();
    fireEvent.change(nameInput(), { target: { value: "  " } });
    submit();

    expect(screen.getByText("Profile name is required.")).toBeTruthy();
    expect(duplicate).not.toHaveBeenCalled();
  });

  it("does not submit an invalid MCP draft", async () => {
    renderDialog({
      pendingMcp: () => ({ enabled: true, servers: "{", meta: {}, error: "Invalid JSON" }),
    });
    submit();

    expect(await screen.findByText("Invalid JSON")).toBeTruthy();
    expect(duplicate).not.toHaveBeenCalled();
  });

  it("keeps the values after a failure so the copy can be retried", async () => {
    duplicate.mockRejectedValueOnce(new Error("boom")).mockResolvedValueOnce(copy);
    const props = renderDialog();
    fireEvent.change(nameInput(), { target: { value: "Second" } });
    submit();

    expect(await screen.findByText("boom")).toBeTruthy();
    expect(nameInput().value).toBe("Second");
    expect(props.onOpenChange).not.toHaveBeenCalled();

    submit();
    await waitFor(() => expect(props.onDuplicated).toHaveBeenCalled());
  });

  it("copies the flags the start-model picker rewrote", async () => {
    duplicate.mockResolvedValue(copy);
    renderDialog();
    fireEvent.click(screen.getByRole("button", { name: "drop tier flag" }));
    submit();

    await waitFor(() => expect(duplicate).toHaveBeenCalled());
    expect(duplicate).toHaveBeenCalledWith("p1", {
      changes: { cli_flags: [], name: COPY_NAME },
    });
  });

  it("stays open while the copy is being created", () => {
    duplicate.mockReturnValue(new Promise(() => {}));
    const props = renderDialog();
    submit();
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });

    expect(props.onOpenChange).not.toHaveBeenCalled();
  });
});
