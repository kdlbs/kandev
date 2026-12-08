import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PRChangelog } from "./pr-changelog";
import type { TaskPR } from "@/lib/types/github";
import {
  getPRChangelog,
  putPRChangelog,
  type PRChangelogView,
} from "@/lib/api/domains/github-pr-changelog-api";
import { ApiError } from "@/lib/api/client";

vi.mock("@/lib/api/domains/github-pr-changelog-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/github-pr-changelog-api")>()),
  getPRChangelog: vi.fn(),
  putPRChangelog: vi.fn(),
}));

const taskPR = {
  owner: "acme",
  repo: "widget",
  pr_number: 42,
  github_host: "github.com",
} as TaskPR;

const original: PRChangelogView = {
  head: "old-head",
  path: ".changelog/pr-42.json",
  writable: true,
  fragment: { schemaVersion: 2, summary: "First note" },
};

function mount() {
  render(<PRChangelog workspaceId="workspace" taskPR={taskPR} onBack={vi.fn()} />);
}

async function editNote() {
  mount();
  fireEvent.click(await screen.findByRole("button", { name: "Edit notes" }));
  fireEvent.change(screen.getByLabelText("Changelog entry"), { target: { value: "My draft" } });
  fireEvent.click(screen.getByRole("button", { name: "Save to PR" }));
}

afterEach(() => {
  cleanup();
  vi.resetAllMocks();
});

describe("PR changelog editor", () => {
  it("keeps a stale draft and requires explicit review before retrying on the new head", async () => {
    vi.mocked(getPRChangelog)
      .mockResolvedValueOnce(original)
      .mockResolvedValueOnce({
        ...original,
        head: "new-head",
        fragment: { schemaVersion: 2, summary: "Another editor" },
      });
    vi.mocked(putPRChangelog)
      .mockRejectedValueOnce(new ApiError("conflict", 409, { code: "pr_changelog_conflict" }))
      .mockResolvedValueOnce({
        ...original,
        head: "saved-head",
        fragment: { schemaVersion: 2, summary: "My draft" },
      });

    await editNote();
    expect((await screen.findByRole("alert")).textContent).toContain("The PR changed");
    expect((screen.getByLabelText("Changelog entry") as HTMLInputElement).value).toBe("My draft");
    expect((screen.getByRole("button", { name: "Save to PR" }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    fireEvent.click(screen.getByRole("button", { name: "Refresh PR changelog" }));
    const save = await screen.findByRole("button", { name: "Save to PR" });
    await screen.findByRole("textbox", { name: "Changelog entry" });
    await vi.waitFor(() => expect((save as HTMLButtonElement).disabled).toBe(false));
    expect(putPRChangelog).toHaveBeenCalledTimes(1);
    fireEvent.click(save);
    expect(await screen.findByText("My draft")).toBeTruthy();
    expect(vi.mocked(putPRChangelog).mock.calls.map((call) => call[2])).toEqual([
      "old-head",
      "new-head",
    ]);
  });

  it("recognizes an already committed draft after a lost response", async () => {
    vi.mocked(getPRChangelog)
      .mockResolvedValueOnce(original)
      .mockResolvedValueOnce({
        ...original,
        head: "saved-head",
        fragment: { schemaVersion: 2, summary: "My draft" },
      });
    vi.mocked(putPRChangelog).mockRejectedValueOnce(new Error("network disconnected"));
    await editNote();
    expect((await screen.findByRole("alert")).textContent).toContain("did not confirm");
    fireEvent.click(screen.getByRole("button", { name: "Refresh PR changelog" }));
    expect(await screen.findByText("My draft")).toBeTruthy();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(putPRChangelog).toHaveBeenCalledTimes(1);
  });

  it("retries loading and displays read-only notes as text", async () => {
    vi.mocked(getPRChangelog)
      .mockRejectedValueOnce(new Error("temporarily unavailable"))
      .mockResolvedValueOnce({
        ...original,
        writable: false,
        fragment: { schemaVersion: 2, summary: "<em>@public</em>" },
      });
    mount();
    fireEvent.click(await screen.findByRole("button", { name: "Retry" }));
    expect(await screen.findByText("<em>@public</em>")).toBeTruthy();
    const pane = within(screen.getByTestId("pr-changelog-pane"));
    expect(pane.queryByRole("button", { name: "Edit notes" })).toBeNull();
    expect(pane.getByText("These notes are read-only.")).toBeTruthy();
  });
});
