import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { GitHubStatus } from "@/lib/types/github";
import { GitHubPermissionsDialog } from "./github-permissions-dialog";

afterEach(cleanup);

function status(overrides: Partial<GitHubStatus> = {}): GitHubStatus {
  return {
    workspace_id: "workspace-1",
    automation: {
      workspace_id: "workspace-1",
      source: "github_app_installation",
      github_host: "github.com",
      login: "octocat",
      status: "active",
      credential_generation: 1,
    },
    authenticated: true,
    username: "octocat",
    auth_method: "github_app_installation",
    token_configured: false,
    required_scopes: [],
    ...overrides,
  };
}

describe("GitHubPermissionsDialog", () => {
  it("unmounts cleanly when the installation loses its permissions", () => {
    const installation = status({
      automation: {
        workspace_id: "workspace-1",
        source: "github_app_installation",
        github_host: "github.com",
        login: "octocat",
        status: "active",
        credential_generation: 1,
        capabilities: { repository_read: true, pull_request_write: true },
      },
    });
    const { rerender } = render(<GitHubPermissionsDialog status={installation} />);
    expect(screen.getByRole("button", { name: "View permissions" })).toBeTruthy();

    const nonApp = status({
      automation: {
        ...installation.automation!,
        source: "pat",
      },
    });
    expect(() => rerender(<GitHubPermissionsDialog status={nonApp} />)).not.toThrow();
    expect(screen.queryByRole("button", { name: "View permissions" })).toBeNull();
  });
});
