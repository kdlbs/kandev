import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { SessionDeleteDescription } from "./session-delete-description";

const STOP_SENTENCE = "The agent is still working. It will be stopped first.";

afterEach(cleanup);

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.7
describe("SessionDeleteDescription", () => {
  it.each([
    ["RUNNING", true],
    ["STARTING", true],
    ["WAITING_FOR_INPUT", false],
    ["COMPLETED", false],
    [null, false],
  ] as const)("announces the agent stop for %s: %s", (sessionState, announced) => {
    const { container } = render(
      <SessionDeleteDescription sessionState={sessionState} isPrimary={false} isOnlySession />,
    );
    expect(container.textContent).toContain("permanently delete the conversation history");
    expect(container.textContent).toContain("task workspace and its files are kept");
    expect(container.textContent?.includes(STOP_SENTENCE)).toBe(announced);
  });
});
