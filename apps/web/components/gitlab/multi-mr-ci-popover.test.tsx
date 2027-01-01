import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { TaskMR } from "@/lib/types/gitlab";
import { MultiMRCIPopover } from "./multi-mr-ci-popover";

vi.mock("./mr-ci-popover", () => ({
  MRCIPopover: ({ mr }: { mr: TaskMR }) => <div data-testid="mr-body-stub" data-iid={mr.mr_iid} />,
}));

function makeMR(id: string, iid: number): TaskMR {
  return {
    id,
    mr_iid: iid,
    mr_url: `https://gitlab.example.test/platform/kandev/-/merge_requests/${iid}`,
    project_path: "platform/kandev",
    state: "open",
    pipeline_status: "success",
  } as unknown as TaskMR;
}

function renderPopover(mrs: TaskMR[], defaultId?: string) {
  return render(
    <MultiMRCIPopover
      mrs={mrs}
      defaultId={defaultId}
      taskId="task-1"
      enabled
      canLink={false}
      onLink={vi.fn()}
      onUnlink={vi.fn()}
    />,
  );
}

function renderedIID() {
  return screen.queryByTestId("mr-body-stub")?.getAttribute("data-iid") ?? null;
}

describe("MultiMRCIPopover", () => {
  afterEach(cleanup);

  it("shows the default MR's body on open", () => {
    renderPopover([makeMR("a", 320), makeMR("b", 325)], "b");
    expect(renderedIID()).toBe("325");
  });

  it("renders no body rather than another MR when the pinned MR goes away", () => {
    const a = makeMR("a", 320);
    const b = makeMR("b", 325);
    const { rerender } = renderPopover([a, b], "a");
    expect(renderedIID()).toBe("320");

    rerender(
      <MultiMRCIPopover
        mrs={[b]}
        defaultId="a"
        taskId="task-1"
        enabled
        canLink={false}
        onLink={vi.fn()}
        onUnlink={vi.fn()}
      />,
    );
    expect(renderedIID()).toBeNull();
  });

  it("switches body only when the user selects a tab", () => {
    renderPopover([makeMR("a", 320), makeMR("b", 325)], "a");
    fireEvent.click(screen.getByRole("tab", { name: /!325/ }));
    expect(renderedIID()).toBe("325");
  });
});
