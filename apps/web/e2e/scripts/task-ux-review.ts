import { createHash } from "node:crypto";
import { parseArgs } from "node:util";
import { pathToFileURL } from "node:url";
import { ApiClient } from "../helpers/api-client";
import { OfficeApiClient } from "../helpers/office-api-client";

const boardTasks = [
  ["Add incident filters by service and subscription status", "Backlog", "high"],
  ["Add incident creation to the command menu", "Backlog", "low"],
  ["Update incident email templates", "In Progress", "high"],
  ["Handle retries after a delivery timeout", "In Progress", "medium"],
  ["Verify audit events when a member is removed", "Review", "high"],
  ["Write the incident severity guide", "Done", "low"],
] as const;

const officeTasks = [
  {
    title: "Send incident updates to subscribers",
    step: "Review",
    status: "in_review",
    priority: "high",
    description:
      "Send one email when an incident opens and another when it is resolved. Include the affected service, a link to the public status page, and an unsubscribe link.",
    label: "customer-facing",
  },
  {
    title: "Write resolution email copy",
    step: "Done",
    status: "done",
    priority: "medium",
    child: true,
  },
  {
    title: "Validate unsubscribe across email clients",
    step: "Work",
    status: "in_progress",
    priority: "medium",
    child: true,
  },
  { title: "Set default incident severity", step: "Backlog", status: "backlog", priority: "low" },
  {
    title: "Add service names to the public timeline",
    step: "Work",
    status: "in_progress",
    priority: "medium",
  },
  {
    title: "Review access rules for private incidents",
    step: "Review",
    status: "in_review",
    priority: "high",
  },
  { title: "Document the request for access flow", step: "Done", status: "done", priority: "low" },
] as const;

type ReviewScenarioOptions = {
  backendUrl: string;
  webUrl: string;
  captureRun?: boolean;
};

function localOrigin(value: string) {
  const url = new URL(value);
  if (
    url.protocol !== "http:" ||
    !["localhost", "127.0.0.1", "[::1]"].includes(url.hostname) ||
    !url.port ||
    ["37429", "38429", "39429"].includes(url.port) ||
    url.username ||
    url.password ||
    url.pathname !== "/" ||
    url.search ||
    url.hash
  ) {
    throw new Error("Use an isolated Kandev instance on an explicit local port.");
  }
  return url.origin;
}

function recordId(record: Record<string, unknown>, label: string) {
  if (typeof record.id !== "string" || !record.id) {
    throw new Error(`The ${label} did not return an ID.`);
  }
  return record.id;
}

async function checkResponse(response: Response, action: string) {
  if (!response.ok) {
    throw new Error(`${action} failed (${response.status}): ${await response.text()}`);
  }
}

async function requireFreshInstance(api: ApiClient, office: OfficeApiClient) {
  const [{ workspaces }, onboarding, { agents }] = await Promise.all([
    api.listWorkspaces(),
    office.getOnboardingState(),
    api.listAgents(),
  ]);
  const workspace = workspaces[0];
  if (
    onboarding.completed ||
    workspaces.length !== 1 ||
    !workspace ||
    workspace.office_workflow_id
  ) {
    throw new Error("Start a fresh isolated instance before loading the review data.");
  }
  const [{ tasks }, { workflows }] = await Promise.all([
    api.listTasks(workspace.id),
    api.listWorkflows(workspace.id),
  ]);
  const workflow = workflows.find((item) => item.name === "Development");
  const profile = agents.find((agent) => agent.name === "mock-agent")?.profiles?.[0];
  if (tasks?.length || workflows.length !== 1 || !workflow || !profile) {
    throw new Error(
      "The review scenario requires an empty Development workflow and the mock agent.",
    );
  }
  return { workspace, workflow, profile };
}

async function seedBoard(api: ApiClient, workspaceId: string, workflowId: string) {
  const { steps } = await api.listWorkflowSteps(workflowId);
  await api.updateWorkspace(workspaceId, { name: "Harbor Engineering" });
  for (const [title, step, priority] of boardTasks) {
    const workflowStepId = steps.find((item) => item.name === step)?.id;
    if (!workflowStepId) throw new Error(`Development step ${step} is missing.`);
    await api.createTask(workspaceId, title, {
      priority,
      workflow_id: workflowId,
      workflow_step_id: workflowStepId,
      description: "Make the public status portal easier to use.",
    });
  }
}

async function seedOfficeTasks(input: {
  api: ApiClient;
  office: OfficeApiClient;
  workspaceId: string;
  workflowId: string;
  projectId: string;
}) {
  const { api, office, workspaceId, workflowId, projectId } = input;
  const { steps } = await api.listWorkflowSteps(workflowId);
  let taskId = "";
  for (const task of officeTasks) {
    const workflowStepId = steps.find((item) => item.name === task.step)?.id;
    if (!workflowStepId) throw new Error(`Office step ${task.step} is missing.`);
    const created = await api.createTask(workspaceId, task.title, {
      priority: task.priority,
      workflow_id: workflowId,
      workflow_step_id: workflowStepId,
      ...("description" in task ? { description: task.description } : {}),
      ...("child" in task ? { parent_id: taskId } : {}),
    });
    await office.updateTaskProjectId(created.id, projectId);
    await office.updateTaskStatus(created.id, task.status, "");
    if ("label" in task) {
      await office.addLabel(workspaceId, created.id, task.label);
      taskId = created.id;
    }
  }
  if (!taskId) throw new Error("The Office review task was not created.");
  const comment = await office.createTaskComment(
    taskId,
    "The email copy is ready. The remaining check is unsubscribe behavior in mobile mail clients.",
  );
  return { taskId, comment };
}

async function seedRoutines(office: OfficeApiClient, workspaceId: string, agentId: string) {
  const routines = await office.listRoutines(workspaceId);
  if (Array.isArray(routines.routines)) {
    const heartbeat = routines.routines.find((routine) => routine.name === "Coordinator heartbeat");
    if (heartbeat) {
      await checkResponse(
        await office.rawRequest("PATCH", `/routines/${heartbeat.id}`, { status: "paused" }),
        "Pause the fixture coordinator routine",
      );
    }
  }
  const scheduled = await office.createRoutine(workspaceId, {
    name: "Review open incidents",
    description: "Summarize unresolved incidents for the operations team.",
    assignee_agent_profile_id: agentId,
    concurrency_policy: "skip_if_active",
    task_template: "Summarize the open incidents and link to their status pages.",
  });
  const routineId = recordId(scheduled, "routine");
  await checkResponse(
    await office.rawRequest("POST", `/routines/${routineId}/triggers`, {
      kind: "cron",
      cron_expression: "0 9 * * 1-5",
      timezone: "UTC",
    }),
    "Create the weekday schedule",
  );
  await office.createRoutine(workspaceId, { name: "Prepare monthly incident summary" });
  return routineId;
}

type ReviewIds = {
  boardWorkspaceId: string;
  boardWorkflowId: string;
  officeWorkspaceId: string;
  taskId: string;
  projectId: string;
  agentId: string;
  routineId: string;
  runId?: string;
};

function reviewRoutes(webUrl: string, ids: ReviewIds) {
  const officeScope = `workspaceId=${encodeURIComponent(ids.officeWorkspaceId)}`;
  const boardScope = `workspaceId=${encodeURIComponent(ids.boardWorkspaceId)}&workflowId=${encodeURIComponent(ids.boardWorkflowId)}`;
  const listScope = `workspace=${encodeURIComponent(ids.boardWorkspaceId)}&workflow=${encodeURIComponent(ids.boardWorkflowId)}`;
  const paths = {
    board: `/?${boardScope}`,
    list: `/tasks?${listScope}`,
    officeTasks: `/office/tasks?${officeScope}`,
    officePeek: `/office/tasks?${officeScope}&peek=${encodeURIComponent(ids.taskId)}`,
    officeTask: `/office/tasks/${ids.taskId}?${officeScope}`,
    workflows: `/settings/workspaces/${ids.boardWorkspaceId}/workflows#workflow-card-${ids.boardWorkflowId}`,
    preferences: `/office/workspace/settings?${officeScope}`,
    routing: `/office/workspace/routing?${officeScope}`,
    routine: `/office/routines/${ids.routineId}?${officeScope}`,
    project: `/office/projects/${ids.projectId}?${officeScope}`,
    agent: `/office/agents/${ids.agentId}/configuration?${officeScope}`,
    ...(ids.runId ? { run: `/office/agents/${ids.agentId}/runs/${ids.runId}?${officeScope}` } : {}),
  };
  return Object.fromEntries(
    Object.entries(paths).map(([label, path]) => [label, new URL(path, webUrl).href]),
  );
}

export async function seedTaskUxReview(options: ReviewScenarioOptions) {
  const api = new ApiClient(options.backendUrl);
  const office = new OfficeApiClient(options.backendUrl);
  const { workspace, workflow, profile } = await requireFreshInstance(api, office);
  await seedBoard(api, workspace.id, workflow.id);

  const { workspaceId, agentId } = await office.completeOnboarding({
    workspaceName: "Harbor Office",
    taskPrefix: "HBR",
    agentName: "Morgan",
    agentProfileId: profile.id,
    executorPreference: "local_pc",
  });
  const { workspaces } = await api.listWorkspaces();
  const workflowId = workspaces.find((item) => item.id === workspaceId)?.office_workflow_id;
  if (!workflowId) throw new Error("Office onboarding did not create its workflow.");
  const project = await office.createProject(workspaceId, "Status portal");
  const projectId = recordId(project, "project");
  const routineId = await seedRoutines(office, workspaceId, agentId);
  const { taskId, comment } = await seedOfficeTasks({
    api,
    office,
    workspaceId,
    workflowId,
    projectId,
  });
  const run = options.captureRun
    ? await api.seedRun({
        agentProfileId: agentId,
        taskId,
        status: "finished",
        reason: "task_comment",
        commentId: typeof comment.id === "string" ? comment.id : undefined,
      })
    : undefined;
  await api.saveUserSettings({ workspace_id: workspaceId, prevent_auto_start_agent_on_open: true });

  const ids = {
    boardWorkspaceId: workspace.id,
    boardWorkflowId: workflow.id,
    officeWorkspaceId: workspaceId,
    taskId,
    projectId,
    routineId,
    agentId,
    runId: run?.run_id,
  };
  const seed = createHash("sha256")
    .update(
      JSON.stringify({ boardTasks, officeTasks, options: { captureRun: !!options.captureRun } }),
    )
    .digest("hex");
  return { seed, ids, urls: reviewRoutes(options.webUrl, ids) };
}

async function main() {
  const { values } = parseArgs({
    options: { "backend-url": { type: "string" }, "web-url": { type: "string" } },
  });
  if (!values["backend-url"] || !values["web-url"]) {
    throw new Error("Provide --backend-url and --web-url from scripts/dev-isolated --web.");
  }
  const scenario = await seedTaskUxReview({
    backendUrl: localOrigin(values["backend-url"]),
    webUrl: localOrigin(values["web-url"]),
  });
  for (const [label, url] of Object.entries(scenario.urls)) console.log(`${label}: ${url}`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main().catch((error: unknown) => {
    console.error(error instanceof Error ? error.message : String(error));
    process.exitCode = 1;
  });
}
