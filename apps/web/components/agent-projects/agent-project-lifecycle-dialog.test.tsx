import type { ComponentProps, PropsWithChildren } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AgentProject } from "@/lib/types/http-agent-projects";

const { mutations, responsive } = vi.hoisted(() => ({
  mutations: { createWorker: vi.fn() },
  responsive: { isMobile: true, isFinePointer: false },
}));

vi.mock("react-i18next", () => ({ useTranslation: () => ({ t: (key: string) => key }) }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => responsive,
}));
vi.mock("@/hooks/domains/workspace/use-repositories", () => ({
  useRepositories: () => ({ repositories: [] }),
}));
vi.mock("@/hooks/domains/agent-projects/use-agent-projects", () => ({
  useAgentProjectHistory: () => ({
    error: null,
    items: [],
    loading: false,
    nextCursor: null,
    loadMore: vi.fn(),
  }),
  useAgentProjectMutations: () => mutations,
  useAgentProjects: () => ({ projects: [], refresh: vi.fn() }),
}));
vi.mock("@kandev/ui/drawer", () => ({
  Drawer: ({ children }: PropsWithChildren) => <>{children}</>,
  DrawerContent: ({ children, ...props }: ComponentProps<"div">) => (
    <div {...props}>{children}</div>
  ),
  DrawerDescription: ({ children, ...props }: ComponentProps<"p">) => <p {...props}>{children}</p>,
  DrawerHeader: ({ children, ...props }: ComponentProps<"div">) => <div {...props}>{children}</div>,
  DrawerTitle: ({ children, ...props }: ComponentProps<"h2">) => <h2 {...props}>{children}</h2>,
}));

import { AgentProjectLifecycleDialog } from "./agent-project-lifecycle-dialog";

const project = {
  id: "project-1",
  name: "Release migration",
  revision: 1,
  repository_ids: [],
  workers: [],
  delegation_mode: "advisory",
  enforced_eligible: false,
  ineligible_reason: null,
} as unknown as AgentProject;

const WORKER_TITLE_LABEL = "projects:workerTitle";
const WORKER_PROMPT_LABEL = "projects:workerPrompt";
const WORKER_TITLE = "Update dependencies";
const WORKER_PROMPT = "Upgrade the runtime and keep the API stable.";

function renderDialog({
  onOpenChange = vi.fn(),
  open = true,
  initialProject = project,
}: {
  onOpenChange?: (open: boolean) => void;
  open?: boolean;
  initialProject?: AgentProject;
} = {}) {
  return render(
    <AgentProjectLifecycleDialog
      open={open}
      onOpenChange={onOpenChange}
      workspaceId="workspace-1"
      initialProject={initialProject}
      onOpenWorker={vi.fn()}
    />,
  );
}

function editWorkerDraft() {
  fireEvent.click(screen.getByRole("button", { name: "projects:newWorker" }));
  fireEvent.change(screen.getByLabelText(WORKER_TITLE_LABEL), {
    target: { value: WORKER_TITLE },
  });
  fireEvent.change(screen.getByLabelText(WORKER_PROMPT_LABEL), {
    target: { value: WORKER_PROMPT },
  });
}

describe("Agent Project lifecycle worker creation", () => {
  beforeEach(() => {
    responsive.isMobile = true;
    responsive.isFinePointer = false;
    mutations.createWorker.mockReset().mockResolvedValue(undefined);
  });

  afterEach(() => cleanup());

  it("preserves the form draft when switching tabs and when creation fails", async () => {
    mutations.createWorker.mockRejectedValueOnce(new Error("conflict"));
    renderDialog();
    editWorkerDraft();

    fireEvent.click(screen.getByRole("tab", { name: "projects:settings" }));
    fireEvent.click(screen.getByRole("tab", { name: "projects:projectWorkers" }));

    expect((screen.getByLabelText(WORKER_TITLE_LABEL) as HTMLInputElement).value).toBe(
      WORKER_TITLE,
    );
    expect((screen.getByLabelText(WORKER_PROMPT_LABEL) as HTMLTextAreaElement).value).toBe(
      WORKER_PROMPT,
    );

    fireEvent.submit(screen.getByLabelText(WORKER_TITLE_LABEL).closest("form")!);

    await waitFor(() => expect(screen.getByRole("alert").textContent).toBe("conflict"));
    expect((screen.getByLabelText(WORKER_TITLE_LABEL) as HTMLInputElement).value).toBe(
      WORKER_TITLE,
    );
    expect((screen.getByLabelText(WORKER_PROMPT_LABEL) as HTMLTextAreaElement).value).toBe(
      WORKER_PROMPT,
    );
  });

  it("clears the draft after successful creation", async () => {
    renderDialog();
    editWorkerDraft();

    fireEvent.submit(screen.getByLabelText(WORKER_TITLE_LABEL).closest("form")!);

    await waitFor(() => expect(screen.queryByLabelText(WORKER_TITLE_LABEL)).toBeNull());
    fireEvent.click(screen.getByRole("button", { name: "projects:newWorker" }));
    expect((screen.getByLabelText(WORKER_TITLE_LABEL) as HTMLInputElement).value).toBe("");
    expect((screen.getByLabelText(WORKER_PROMPT_LABEL) as HTMLTextAreaElement).value).toBe("");
  });

  it("clears the draft when the drawer closes or the project changes", () => {
    const onOpenChange = vi.fn();
    const view = renderDialog({ onOpenChange });
    editWorkerDraft();

    fireEvent.click(screen.getByTestId("agent-project-lifecycle-back"));
    expect(onOpenChange).toHaveBeenCalledWith(false);

    view.rerender(
      <AgentProjectLifecycleDialog
        open={false}
        onOpenChange={onOpenChange}
        workspaceId="workspace-1"
        initialProject={project}
        onOpenWorker={vi.fn()}
      />,
    );
    view.rerender(
      <AgentProjectLifecycleDialog
        open
        onOpenChange={onOpenChange}
        workspaceId="workspace-1"
        initialProject={{ ...project, id: "project-2" }}
        onOpenWorker={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "projects:newWorker" }));
    expect((screen.getByLabelText(WORKER_TITLE_LABEL) as HTMLInputElement).value).toBe("");
    expect((screen.getByLabelText(WORKER_PROMPT_LABEL) as HTMLTextAreaElement).value).toBe("");
  });
});
