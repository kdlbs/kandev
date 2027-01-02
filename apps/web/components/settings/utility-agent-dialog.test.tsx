import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import { UtilityAgentDialog } from "./utility-agent-dialog";

const mocks = vi.hoisted(() => ({
  promptEditor: vi.fn(),
  getTemplateVariables: vi.fn(),
  createUtilityAgent: vi.fn(),
  updateUtilityAgent: vi.fn(),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      agentProfiles: {
        items: [{ id: "profile-1", label: "Default", enabled: true, cli_passthrough: false }],
      },
    }),
}));
vi.mock("@/lib/api/domains/utility-api", () => ({
  getTemplateVariables: mocks.getTemplateVariables,
  createUtilityAgent: mocks.createUtilityAgent,
  updateUtilityAgent: mocks.updateUtilityAgent,
}));
vi.mock("./utility-agent-profile-picker", () => ({
  UtilityAgentProfilePicker: (props: { onValueChange: (value: string) => void }) => (
    <button
      type="button"
      data-testid="utility-profile-picker"
      onClick={() => props.onValueChange("profile-1")}
    >
      Choose profile
    </button>
  ),
}));
vi.mock("./settings-prompt-editor", () => ({
  SettingsPromptEditor: (props: Record<string, unknown>) => {
    mocks.promptEditor(props);
    return (
      <textarea
        aria-label="Prompt"
        data-testid={props.testId as string}
        onChange={(event) => (props.onChange as (value: string) => void)(event.target.value)}
      />
    );
  },
}));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("UtilityAgentDialog", () => {
  it("keeps saved-prompt references disabled while exposing utility variables", async () => {
    mocks.getTemplateVariables.mockResolvedValue({
      variables: [{ name: "workspace", description: "Workspace name", example: "kandev" }],
    });

    render(<UtilityAgentDialog open onOpenChange={vi.fn()} agent={null} onSuccess={vi.fn()} />);

    await waitFor(() => {
      expect(mocks.promptEditor).toHaveBeenLastCalledWith(
        expect.objectContaining({
          language: "plaintext",
          placeholders: [expect.objectContaining({ key: "workspace" })],
          testId: "utility-agent-prompt-editor",
        }),
      );
    });
  });

  it("keeps entered values while field and operation failures recover", async () => {
    mocks.getTemplateVariables.mockResolvedValue({ variables: [] });
    mocks.createUtilityAgent
      .mockRejectedValueOnce(new ApiError("conflict", 409, {}))
      .mockRejectedValueOnce(new Error("The server is unavailable."))
      .mockResolvedValueOnce({ id: "utility-1" });
    const onSuccess = vi.fn();

    render(<UtilityAgentDialog open onOpenChange={vi.fn()} agent={null} onSuccess={onSuccess} />);

    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "review helper" } });
    fireEvent.change(screen.getByLabelText("Description"), {
      target: { value: "Reviews changes" },
    });
    fireEvent.click(screen.getByTestId("utility-profile-picker"));
    fireEvent.change(screen.getByLabelText("Prompt"), { target: { value: "Review {{diff}}" } });

    const submit = screen.getByRole("button", { name: "Create Agent" });
    fireEvent.click(submit);
    await screen.findByText("A utility agent with this name already exists.");
    expect(screen.getByLabelText("Name").getAttribute("aria-invalid")).toBe("true");
    expect((screen.getByLabelText("Name") as HTMLInputElement).value).toBe("review helper");
    expect(mocks.createUtilityAgent).toHaveBeenCalledTimes(1);

    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "review helper v2" } });
    expect(screen.queryByText("A utility agent with this name already exists.")).toBeNull();
    fireEvent.click(submit);
    await screen.findByText("The server is unavailable.");
    expect(screen.getByRole("alert").textContent).toContain("Failed to create agent");
    expect((screen.getByLabelText("Name") as HTMLInputElement).value).toBe("review helper v2");
    expect((screen.getByLabelText("Prompt") as HTMLTextAreaElement).value).toBe("Review {{diff}}");
    expect(mocks.createUtilityAgent).toHaveBeenCalledTimes(2);

    fireEvent.click(submit);
    await waitFor(() => expect(onSuccess).toHaveBeenCalledOnce());
    expect(mocks.createUtilityAgent).toHaveBeenCalledTimes(3);
    expect(mocks.createUtilityAgent).toHaveBeenLastCalledWith({
      name: "review helper v2",
      description: "Reviews changes",
      prompt: "Review {{diff}}",
      agent_profile_id: "profile-1",
      profile_binding_state: "explicit",
    });
  });
});
