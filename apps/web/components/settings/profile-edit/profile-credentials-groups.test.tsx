import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { RemoteCredentialsCardProps } from "./remote-credentials-card";
import { ProfileCredentialsGroups } from "./profile-credentials-groups";

vi.mock("./remote-credentials-card", () => ({
  useRemoteCredentialCatalog: () => ({
    authSpecs: [
      {
        id: "configured-agent",
        display_name: "Configured agent",
        methods: [{ method_id: "configured-token", type: "env" }],
      },
      {
        id: "available-agent",
        display_name: "Available agent",
        methods: [{ method_id: "available-token", type: "env" }],
      },
    ],
    configBundles: [],
    loading: false,
  }),
}));

const props = {
  isRemote: true,
  executorType: "ssh",
  authMode: "managed",
  onAuthModeChange: () => {},
  selectedIds: ["configured-token"],
  baselineSelectedIds: ["configured-token"],
  onChange: () => {},
  configBundleIds: [],
  baselineConfigBundleIds: [],
  onConfigBundleChange: () => {},
  agentEnvVars: {},
  baselineAgentEnvVars: {},
  onAgentEnvVarChange: () => {},
  secrets: [],
  gitIdentityMode: "override",
  baselineGitIdentityMode: "override",
  onGitIdentityModeChange: () => {},
  gitUserName: "",
  gitUserEmail: "",
  baselineGitUserName: "",
  baselineGitUserEmail: "",
  onGitUserNameChange: () => {},
  onGitUserEmailChange: () => {},
  localGitIdentity: { userName: "", userEmail: "", detected: false },
} satisfies RemoteCredentialsCardProps;

afterEach(cleanup);

describe("ProfileCredentialsGroups", () => {
  it("adds an agent row and excludes configured agents from the footer count", () => {
    render(<ProfileCredentialsGroups {...props} />);

    expect(screen.getByTestId("profile-agent-configured-agent")).toBeTruthy();
    expect(screen.getByTestId("agents-without-credentials").textContent).toContain("1");

    fireEvent.click(screen.getByTestId("profile-add-agent"));
    fireEvent.click(screen.getByRole("option", { name: "Available agent" }));

    expect(screen.getByTestId("profile-agent-available-agent")).toBeTruthy();
    expect(screen.queryByTestId("agents-without-credentials")).toBeNull();
  });
});
