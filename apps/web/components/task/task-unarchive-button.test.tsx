import { afterEach, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { TaskUnarchiveButton } from "./task-unarchive-button";

const mocks = vi.hoisted(() => ({
  unarchive: vi.fn(),
}));

vi.mock("@/hooks/use-unarchive-task", () => ({
  useUnarchiveTask: () => ({ pendingTaskIds: new Set<string>(), unarchive: mocks.unarchive }),
}));
vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

afterEach(() => {
  cleanup();
  mocks.unarchive.mockReset();
});

it("only notifies the task owner after a successful unarchive", () => {
  const onUnarchived = vi.fn();
  render(<TaskUnarchiveButton taskId="task-1" onUnarchived={onUnarchived} />);

  fireEvent.click(screen.getByTestId("task-unarchive-button"));
  const onSettled = mocks.unarchive.mock.calls[0][1] as (taskId: string, isActive: boolean) => void;

  onSettled("task-1", false);
  expect(onUnarchived).not.toHaveBeenCalled();

  onSettled("task-1", true);
  expect(onUnarchived).toHaveBeenCalledWith("task-1");
});
