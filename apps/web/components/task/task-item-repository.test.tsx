import { afterEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import type { ComponentProps } from "react";
import { StateProvider } from "@/components/state-provider";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { TaskItem } from "./task-item";

afterEach(() => cleanup());

const REPOSITORY_TEST_ID = "sidebar-task-repository";
const COUNT_TEST_ID = "task-repository-count";
const PRIMARY_REPOSITORY = "kdlbs/kandev";
const REPOSITORIES = ["cloud-app", "cloud-api", "cloud-web"];

function renderTaskItem(props: Partial<ComponentProps<typeof TaskItem>> = {}) {
  return render(
    <StateProvider>
      <TooltipProvider>
        <TaskItem title="Needs answer" state="REVIEW" {...props} />
      </TooltipProvider>
    </StateProvider>,
  );
}

describe("TaskItem repository label", () => {
  it("names the repository the task belongs to", () => {
    renderTaskItem({ repositoryPath: PRIMARY_REPOSITORY });

    expect(screen.getByTestId(REPOSITORY_TEST_ID).textContent).toBe(PRIMARY_REPOSITORY);
  });

  it("keeps the full repository name reachable on hover when it is truncated", () => {
    renderTaskItem({ repositoryPath: "a-very-long-org-name/a-very-long-repository-name" });

    expect(screen.getByTestId(REPOSITORY_TEST_ID).getAttribute("title")).toBe(
      "a-very-long-org-name/a-very-long-repository-name",
    );
  });

  it("omits the repository when the list already groups by it", () => {
    renderTaskItem({ repositoryPath: PRIMARY_REPOSITORY, showRepository: false });

    expect(screen.queryByTestId(REPOSITORY_TEST_ID)).toBeNull();
  });

  it("renders nothing when the task has no repository", () => {
    renderTaskItem({});

    expect(screen.queryByTestId(REPOSITORY_TEST_ID)).toBeNull();
  });
});

// @covers AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.18 AC-UI-SIDEBAR-TASK-ROW-PRESENTATION-001.19
describe("TaskItem label for several repositories", () => {
  it("names the first repository and counts the others", () => {
    renderTaskItem({ repositoryPath: "cloud-app", repositories: REPOSITORIES });

    expect(screen.getByText("cloud-app").className).toContain("truncate");
    expect(screen.getByTestId(COUNT_TEST_ID).textContent).toBe("+2");
    expect(screen.getByTestId(COUNT_TEST_ID).className).toContain("shrink-0");
  });

  it("keeps a pull request's repository in front when the task has it", () => {
    renderTaskItem({ repositoryPath: "cloud-web", repositories: REPOSITORIES });

    expect(screen.getByText("cloud-web").className).toContain("truncate");
    expect(screen.getByTestId(COUNT_TEST_ID).textContent).toBe("+2");
  });

  it("names the first repository when the pull request lives in another one", () => {
    renderTaskItem({ repositoryPath: "upstream/cloud-app", repositories: REPOSITORIES });

    expect(screen.getByText("cloud-app")).toBeTruthy();
    expect(screen.queryByText("upstream/cloud-app")).toBeNull();
  });

  it("reads every name to a screen reader", () => {
    renderTaskItem({ repositoryPath: "cloud-app", repositories: REPOSITORIES });

    expect(screen.getByRole("button", { name: /cloud-app, cloud-api, cloud-web/ })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /\+2/ })).toBeNull();
  });

  it("lists every name on its own line on keyboard focus", async () => {
    renderTaskItem({ repositoryPath: "cloud-app", repositories: REPOSITORIES });

    fireEvent.focus(screen.getByTestId(REPOSITORY_TEST_ID));

    const tooltip = await screen.findByRole("tooltip");
    expect([...tooltip.querySelectorAll("li")].map((line) => line.textContent)).toEqual(
      REPOSITORIES,
    );
  });

  it("keeps the plain label for one repository", () => {
    renderTaskItem({ repositoryPath: "cloud-app", repositories: ["cloud-app"] });

    expect(screen.queryByTestId(COUNT_TEST_ID)).toBeNull();
    expect(screen.getByTestId(REPOSITORY_TEST_ID).getAttribute("title")).toBe("cloud-app");
  });

  it("omits the names when the list already groups by them", () => {
    renderTaskItem({
      repositoryPath: "cloud-app",
      repositories: REPOSITORIES,
      showRepository: false,
    });

    expect(screen.queryByTestId(REPOSITORY_TEST_ID)).toBeNull();
  });
});
