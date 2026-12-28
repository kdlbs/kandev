import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { TaskEnvironmentPendingView } from "@/lib/types/task-environment";
import { EnvironmentApplyNotice } from "./environment-apply-notice";

const pending: TaskEnvironmentPendingView = {
  status: "ready",
  environment: true,
  recorded: true,
  untracked: false,
  identity: "environment-1:execution-1",
  lastKnownPending: true,
  keys: [
    { key: "NEW_KEY", change: "added", cause: "definition" },
    { key: "REMOVED_KEY", change: "removed", cause: "definition" },
    { key: "UPDATED_KEY", change: "changed", cause: "definition" },
    { key: "ROTATED_SECRET", change: "changed", cause: "secret_value" },
    { key: "UNKNOWN_CAUSE", change: "changed" },
  ],
};

afterEach(cleanup);

describe("EnvironmentApplyNotice", () => {
  it("labels added, removed, definition-changed and rotated-secret keys", () => {
    render(<EnvironmentApplyNotice pending={pending} />);

    const labels = screen.getAllByTestId("env-apply-notice-key-change");
    expect(labels.map((label) => label.textContent)).toEqual([
      "(added)",
      "(removed)",
      "(definition changed)",
      "(secret rotated)",
      "(changed)",
    ]);
    expect(
      labels.map((label) => [label.getAttribute("data-change"), label.getAttribute("data-cause")]),
    ).toEqual([
      ["added", "definition"],
      ["removed", "definition"],
      ["changed", "definition"],
      ["changed", "secret_value"],
      ["changed", "unknown"],
    ]);
  });
});
