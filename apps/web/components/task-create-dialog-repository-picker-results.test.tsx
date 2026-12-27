import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  RemoteChoiceList,
  UnifiedChoiceList,
} from "./task-create-dialog-repository-picker-results";
import type { RemoteRepository } from "@/hooks/domains/integrations/use-remote-repositories";

vi.mock("@/components/task-create-dialog-remote-repo-provider-tabs", () => ({
  RemoteRepositoryProviderIcon: () => null,
  useRemoteRepositoryProviderLabel: () => "GitHub",
}));

afterEach(() => cleanup());

const MATCH: RemoteRepository = {
  provider: "github",
  id: "1",
  owner: "acme",
  name: "quiet-archive",
  fullName: "acme/quiet-archive",
  url: "https://github.com/acme/quiet-archive",
  providerHost: "https://github.com",
  defaultBranch: "main",
  private: false,
};

const NO_OP = () => {};
const EMPTY_MESSAGE = /No repositories found/;
const FAILURE = new Error("GitHub search timed out");

describe("RemoteChoiceList states", () => {
  it("shows the loading row without the empty message while the search runs", () => {
    render(
      <RemoteChoiceList
        repositories={[]}
        loading
        error={undefined}
        onPick={NO_OP}
        onRetry={NO_OP}
      />,
    );
    expect(screen.getByRole("status")).toBeTruthy();
    expect(screen.queryByText(EMPTY_MESSAGE)).toBeNull();
  });

  it("keeps matches selectable above a failure and omits the empty message", () => {
    render(
      <RemoteChoiceList
        repositories={[MATCH]}
        loading={false}
        error={FAILURE}
        onPick={NO_OP}
        onRetry={NO_OP}
      />,
    );
    expect(screen.getByRole("alert")).toBeTruthy();
    expect(screen.getByText("acme/quiet-archive")).toBeTruthy();
    expect(screen.queryByText(EMPTY_MESSAGE)).toBeNull();
  });

  it("shows the empty message only after a settled search without a failure", () => {
    render(
      <RemoteChoiceList
        repositories={[]}
        loading={false}
        error={undefined}
        onPick={NO_OP}
        onRetry={NO_OP}
      />,
    );
    expect(screen.getByText(EMPTY_MESSAGE)).toBeTruthy();
  });
});

describe("UnifiedChoiceList states", () => {
  it("keeps the empty message hidden when a provider failed in All sources", () => {
    render(
      <UnifiedChoiceList
        choices={[]}
        cloneSourceStates={{}}
        loading={false}
        sourceFailed
        onSelectLocal={NO_OP}
        onSelectRemote={NO_OP}
        onRetry={NO_OP}
      />,
    );
    expect(screen.queryByText(EMPTY_MESSAGE)).toBeNull();
  });

  it("shows the empty message when every search settled without a failure", () => {
    render(
      <UnifiedChoiceList
        choices={[]}
        cloneSourceStates={{}}
        loading={false}
        onSelectLocal={NO_OP}
        onSelectRemote={NO_OP}
        onRetry={NO_OP}
      />,
    );
    expect(screen.getByText(EMPTY_MESSAGE)).toBeTruthy();
  });
});
