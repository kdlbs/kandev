import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { PRAttentionRow } from "./pr-attention-row";
import { attentionTask } from "@/lib/state/slices/pr-attention/test-helpers";
afterEach(cleanup);
it("groups sibling PR reasons under one task link and discloses incomplete status", () => {
  const task = attentionTask();
  task.prs[0].reasons[0].stale = true;
  task.prs[0].reasons[0].previous_head_sha = "abcdef123456";
  task.prs_incomplete = true;
  render(<PRAttentionRow task={task} />);
  expect(screen.getByRole("link", { name: "Open task" }).getAttribute("href")).toBe("/t/t1");
  expect(screen.getByRole("link", { name: "acme/app #12" }).getAttribute("href")).toBe(
    task.prs[0].url,
  );
  expect(screen.getByText("Awaiting manual merge")).not.toBeNull();
  expect(screen.getByText("(last known)")).not.toBeNull();
  expect(screen.getByText("Commit abcdef1; current status unknown")).not.toBeNull();
  expect(screen.getByText("More pull request status is unavailable.")).not.toBeNull();
});

it("keeps Open task available without creating a blank provider link for an unavailable URL", () => {
  const task = attentionTask();
  task.prs[0].url = "";
  render(<PRAttentionRow task={task} />);
  expect(screen.queryByRole("link", { name: "acme/app #12" })).toBeNull();
  expect(screen.getByText("acme/app #12")).not.toBeNull();
  expect(screen.getByRole("link", { name: "Open task" }).getAttribute("href")).toBe("/t/t1");
});
