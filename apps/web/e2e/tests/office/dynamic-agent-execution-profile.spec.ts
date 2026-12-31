import path from "node:path";
import { expect, test } from "../../fixtures/office-fixture";
import type { ApiClient } from "../../helpers/api-client";
import type { OfficeApiClient } from "../../helpers/office-api-client";
import { DatabaseSync } from "../../helpers/node-sqlite";

type RunRow = { id: string; task_id?: string; agent_profile_id: string; status: string };

async function selectExecutionProfile(
  page: import("@playwright/test").Page,
  profileId: string,
  activation: "click" | "tap" = "click",
): Promise<void> {
  const picker = page.getByTestId("agent-execution-profile-selector");
  await expect(picker).toBeVisible({ timeout: 15_000 });
  await picker[activation]();
  const option = page.locator(`[data-value="${profileId}"]`);
  await expect(option).toBeVisible({ timeout: 15_000 });
  await option[activation]();
}

async function bindOfficeAgent(
  officeApi: OfficeApiClient,
  agentId: string,
  profileId: string,
): Promise<void> {
  await officeApi.updateAgent(agentId, { agent_profile_id: profileId });
}

async function startOfficeTask(
  officeApi: OfficeApiClient,
  workspaceId: string,
  workflowId: string,
  agentId: string,
  title: string,
): Promise<string> {
  const task = (await officeApi.createTask(workspaceId, title, {
    workflow_id: workflowId,
  })) as { id: string };
  await officeApi.assignTask(task.id, agentId);
  return task.id;
}

async function waitForFinishedOfficeTask(options: {
  officeApi: OfficeApiClient;
  apiClient: ApiClient;
  workspaceId: string;
  taskId: string;
  agentId: string;
  expectedExecutionProfileId: string;
  message: string;
}) {
  let runId = "";
  await expect
    .poll(
      async () => {
        const { runs = [] } = (await options.officeApi.listRuns(options.workspaceId)) as {
          runs?: RunRow[];
        };
        const run = runs.find(
          (candidate) =>
            candidate.task_id === options.taskId &&
            candidate.agent_profile_id === options.agentId &&
            candidate.status === "finished",
        );
        if (!run) return "";
        const { sessions } = await options.apiClient.listTaskSessions(options.taskId);
        const session = sessions.find(
          (candidate) => candidate.agent_profile_id === options.agentId,
        );
        if (session?.execution_profile_id !== options.expectedExecutionProfileId) return "";
        runId = run.id;
        return session.execution_profile_id;
      },
      { timeout: 90_000, message: options.message },
    )
    .toBe(options.expectedExecutionProfileId);
  const { sessions } = await options.apiClient.listTaskSessions(options.taskId);
  expect(sessions.filter((session) => session.agent_profile_id === options.agentId)).toHaveLength(
    1,
  );
  return runId;
}

function withDatabase<T>(tmpDir: string, run: (database: DatabaseSync) => T): T {
  const database = new DatabaseSync(path.join(tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    return run(database);
  } finally {
    database.close();
  }
}

function snapshotLegacyRows(tmpDir: string, workspaceId: string) {
  return withDatabase(tmpDir, (database) => ({
    routing: JSON.stringify(
      database
        .prepare(
          `SELECT workspace_id, enabled, default_tier, provider_order, provider_profiles,
            tier_per_reason, role_tiers, updated_at
            FROM office_workspace_routing WHERE workspace_id = ?`,
        )
        .all(workspaceId),
    ),
    health: JSON.stringify(
      database
        .prepare(
          `SELECT workspace_id, provider_id, scope, scope_value, state, error_code,
            backoff_step, raw_excerpt, updated_at
            FROM office_provider_health WHERE workspace_id = ? ORDER BY provider_id, scope, scope_value`,
        )
        .all(workspaceId),
    ),
  }));
}

test.describe("Office dynamic execution profile", () => {
  test("selects concrete and dynamic execution profiles and removes legacy routing surfaces", async ({
    testPage,
    backend,
    apiClient,
    officeApi,
    officeSeed,
    seedData,
  }) => {
    test.setTimeout(120_000);
    let concreteProfileId = "";
    let dynamicProfileId = "";
    try {
      const seed = await apiClient.getAgentProfile(seedData.agentProfileId);
      concreteProfileId = (
        await apiClient.createAgentProfile(seed.agentId, "Concrete Office execution", {
          model: seed.model,
        })
      ).id;
      const created = await apiClient.createDynamicAgentProfile("Dynamic Office execution route", [
        {
          executionProfileId: seedData.agentProfileId,
          enabled: true,
          unclassifiedEnabled: false,
          consecutiveFailureThreshold: 0,
        },
      ]);
      dynamicProfileId = created.id;
      const featuresResponse = await fetch(`${backend.baseUrl}/api/v1/features`);
      expect(featuresResponse.ok).toBe(true);
      expect(await featuresResponse.json()).toMatchObject({ dynamicAgentRouting: true });

      const legacyRouting = await officeApi.rawRequest(
        "GET",
        `/workspaces/${officeSeed.workspaceId}/routing`,
      );
      expect(legacyRouting.status).toBe(404);
      const legacyAgentRoute = await officeApi.rawRequest(
        "GET",
        `/agents/${officeSeed.agentId}/route`,
      );
      expect(legacyAgentRoute.status).toBe(404);
      const legacyAttempts = await officeApi.rawRequest("GET", "/runs/any/attempts");
      expect(legacyAttempts.status).toBe(404);

      await testPage.goto(`/office/agents/${officeSeed.agentId}/configuration`);
      await selectExecutionProfile(testPage, concreteProfileId);
      await testPage.getByRole("button", { name: "Save Configuration" }).click();
      await expect
        .poll(
          async () => (await officeApi.getAgent(officeSeed.agentId)).execution_agent_profile_id,
          {
            timeout: 15_000,
          },
        )
        .toBe(concreteProfileId);

      await testPage.reload();
      await selectExecutionProfile(testPage, dynamicProfileId);
      await testPage.getByRole("button", { name: "Save Configuration" }).click();
      await expect
        .poll(
          async () => (await officeApi.getAgent(officeSeed.agentId)).execution_agent_profile_id,
          {
            timeout: 15_000,
          },
        )
        .toBe(dynamicProfileId);
    } finally {
      await officeApi
        .updateAgent(officeSeed.agentId, { agent_profile_id: seedData.agentProfileId })
        .catch(() => undefined);
      if (dynamicProfileId)
        await apiClient.deleteAgentProfile(dynamicProfileId, true).catch(() => undefined);
      if (concreteProfileId)
        await apiClient.deleteAgentProfile(concreteProfileId, true).catch(() => undefined);
    }
  });

  test("persists a dynamic Office binding across restart, re-enable, and concrete execution", async ({
    testPage,
    backend,
    apiClient,
    officeApi,
    officeSeed,
    seedData,
  }) => {
    test.setTimeout(240_000);
    let dynamicProfileId = "";
    try {
      await backend.restart({
        KANDEV_FEATURES_OFFICE: "true",
        KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
      });
      const created = await apiClient.createDynamicAgentProfile("Dynamic Office restart route", [
        {
          executionProfileId: seedData.agentProfileId,
          enabled: true,
          unclassifiedEnabled: false,
          consecutiveFailureThreshold: 0,
        },
      ]);
      dynamicProfileId = created.id;
      await bindOfficeAgent(officeApi, officeSeed.agentId, dynamicProfileId);

      const firstTask = await startOfficeTask(
        officeApi,
        officeSeed.workspaceId,
        officeSeed.workflowId,
        officeSeed.agentId,
        "Office dynamic binding execution",
      );
      await waitForFinishedOfficeTask({
        officeApi,
        apiClient,
        workspaceId: officeSeed.workspaceId,
        taskId: firstTask,
        agentId: officeSeed.agentId,
        expectedExecutionProfileId: seedData.agentProfileId,
        message: "Office run bound to a dynamic profile never executed its concrete candidate",
      });

      await backend.restart({
        KANDEV_FEATURES_OFFICE: "true",
        KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
      });
      expect(await officeApi.getAgent(officeSeed.agentId)).toMatchObject({
        execution_agent_profile_id: dynamicProfileId,
      });
      expect(
        (await apiClient.listTaskSessions(firstTask)).sessions.filter(
          (session) => session.agent_profile_id === officeSeed.agentId,
        ),
      ).toHaveLength(1);
      await testPage.goto(`/office/agents/${officeSeed.agentId}/configuration`);
      await expect(testPage.getByTestId("agent-execution-profile-selector")).toBeVisible({
        timeout: 15_000,
      });

      await backend.restart({
        KANDEV_FEATURES_OFFICE: "true",
        KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "false",
      });
      const disabledFeatures = await fetch(`${backend.baseUrl}/api/v1/features`);
      expect(disabledFeatures.ok).toBe(true);
      expect(await disabledFeatures.json()).toMatchObject({
        office: true,
        dynamicAgentRouting: false,
      });
      expect(await officeApi.getAgent(officeSeed.agentId)).toMatchObject({
        execution_agent_profile_id: dynamicProfileId,
      });

      const disabledTask = await startOfficeTask(
        officeApi,
        officeSeed.workspaceId,
        officeSeed.workflowId,
        officeSeed.agentId,
        "Office dynamic binding with routing disabled",
      );
      await waitForFinishedOfficeTask({
        officeApi,
        apiClient,
        workspaceId: officeSeed.workspaceId,
        taskId: disabledTask,
        agentId: officeSeed.agentId,
        expectedExecutionProfileId: seedData.agentProfileId,
        message: "flag-off Office binding did not launch its first enabled candidate",
      });

      await backend.restart({
        KANDEV_FEATURES_OFFICE: "true",
        KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
      });
      expect(await officeApi.getAgent(officeSeed.agentId)).toMatchObject({
        execution_agent_profile_id: dynamicProfileId,
      });
      const reenabledTask = await startOfficeTask(
        officeApi,
        officeSeed.workspaceId,
        officeSeed.workflowId,
        officeSeed.agentId,
        "Office dynamic binding after re-enable",
      );
      await waitForFinishedOfficeTask({
        officeApi,
        apiClient,
        workspaceId: officeSeed.workspaceId,
        taskId: reenabledTask,
        agentId: officeSeed.agentId,
        expectedExecutionProfileId: seedData.agentProfileId,
        message: "re-enabled Office dynamic binding did not launch its concrete candidate",
      });
    } finally {
      await officeApi
        .updateAgent(officeSeed.agentId, { agent_profile_id: seedData.agentProfileId })
        .catch(() => undefined);
      if (dynamicProfileId) {
        await apiClient.deleteAgentProfile(dynamicProfileId, true).catch(() => undefined);
      }
      await backend.restart().catch(() => undefined);
    }
  });

  test("shows legacy routing migration warnings on the Office dashboard", async ({
    testPage,
    backend,
    officeSeed,
  }) => {
    test.setTimeout(60_000);
    const report = JSON.stringify({
      workspace_id: officeSeed.workspaceId,
      status: "partial",
      warnings: [
        {
          code: "legacy_tier_per_reason_not_migrated",
          workspace_id: officeSeed.workspaceId,
          agent_id: officeSeed.agentId,
          agent_name: "CEO",
          provider_id: "claude-acp",
          tier: "balanced",
          message: "wake-reason tier policy was not migrated",
        },
      ],
    });
    const previousMarker = withDatabase(backend.tmpDir, (database) => {
      database.exec(`
        CREATE TABLE IF NOT EXISTS office_routing_migration (
          workspace_id TEXT PRIMARY KEY,
          status TEXT NOT NULL,
          source_hash TEXT NOT NULL,
          report_json TEXT NOT NULL,
          created_at TIMESTAMP NOT NULL,
          updated_at TIMESTAMP NOT NULL
        )`);
      const previous = database
        .prepare(
          `SELECT status, source_hash, report_json, created_at, updated_at
            FROM office_routing_migration WHERE workspace_id = ?`,
        )
        .get(officeSeed.workspaceId) as
        | {
            status: string;
            source_hash: string;
            report_json: string;
            created_at: string;
            updated_at: string;
          }
        | undefined;
      database
        .prepare(
          `INSERT INTO office_routing_migration
            (workspace_id, status, source_hash, report_json, created_at, updated_at)
            VALUES (?, 'partial', 'e2e-warning', ?, datetime('now'), datetime('now'))
            ON CONFLICT(workspace_id) DO UPDATE SET
              status = excluded.status,
              source_hash = excluded.source_hash,
              report_json = excluded.report_json,
              updated_at = excluded.updated_at`,
        )
        .run(officeSeed.workspaceId, report);
      return previous;
    });
    try {
      await testPage.goto(`/office?workspaceId=${officeSeed.workspaceId}`);
      const banner = testPage.getByTestId("office-routing-migration-warnings");
      await expect(banner).toBeVisible({ timeout: 15_000 });
      await expect(banner).toContainText("Legacy Office routing needs review");
      await expect(banner).toContainText("wake-reason tier policy was not migrated");
      await expect(banner).toContainText("Agent: CEO");
      await expect(banner).toContainText("Provider: claude-acp");
      await expect(banner).toContainText("Tier: balanced");
    } finally {
      withDatabase(backend.tmpDir, (database) => {
        if (previousMarker) {
          database
            .prepare(
              `UPDATE office_routing_migration
                SET status = ?, source_hash = ?, report_json = ?, created_at = ?, updated_at = ?
                WHERE workspace_id = ?`,
            )
            .run(
              previousMarker.status,
              previousMarker.source_hash,
              previousMarker.report_json,
              previousMarker.created_at,
              previousMarker.updated_at,
              officeSeed.workspaceId,
            );
        } else {
          database
            .prepare("DELETE FROM office_routing_migration WHERE workspace_id = ?")
            .run(officeSeed.workspaceId);
        }
      });
    }
  });

  test("migrates legacy workspace routing into dynamic profiles without changing legacy rows", async ({
    testPage,
    backend,
    apiClient,
    officeApi,
    officeSeed,
    seedData,
  }) => {
    test.setTimeout(180_000);
    const { agents } = await apiClient.listAgents();
    const provider = agents.find((agent) =>
      agent.profiles?.some((profile) => profile.id === seedData.agentProfileId),
    );
    if (!provider) throw new Error("seed profile owner missing");
    const providerProfiles = JSON.stringify({
      [provider.name]: {
        execution_profile_ids: {
          frontier: seedData.agentProfileId,
          balanced: seedData.agentProfileId,
          economy: seedData.agentProfileId,
        },
      },
    });
    const now = new Date().toISOString();
    withDatabase(backend.tmpDir, (database) => {
      database.exec("BEGIN IMMEDIATE");
      try {
        database
          .prepare("DELETE FROM office_routing_migration WHERE workspace_id = ?")
          .run(officeSeed.workspaceId);
        database
          .prepare(
            `INSERT INTO office_workspace_routing
              (workspace_id, enabled, default_tier, provider_order, provider_profiles,
               tier_per_reason, role_tiers, updated_at)
              VALUES (?, 1, 'balanced', ?, ?, '{}', '{}', ?)
              ON CONFLICT(workspace_id) DO UPDATE SET
                enabled = excluded.enabled,
                default_tier = excluded.default_tier,
                provider_order = excluded.provider_order,
                provider_profiles = excluded.provider_profiles,
                tier_per_reason = excluded.tier_per_reason,
                role_tiers = excluded.role_tiers,
                updated_at = excluded.updated_at`,
          )
          .run(officeSeed.workspaceId, JSON.stringify([provider.name]), providerProfiles, now);
        database
          .prepare(
            `INSERT INTO office_provider_health
              (workspace_id, provider_id, scope, scope_value, state, error_code,
               backoff_step, raw_excerpt, updated_at)
              VALUES (?, ?, 'provider', '', 'degraded', 'quota_exceeded', 2, 'legacy health', ?)
              ON CONFLICT(workspace_id, provider_id, scope, scope_value) DO UPDATE SET
                state = excluded.state,
                error_code = excluded.error_code,
                backoff_step = excluded.backoff_step,
                raw_excerpt = excluded.raw_excerpt,
                updated_at = excluded.updated_at`,
          )
          .run(officeSeed.workspaceId, provider.name, now);
        database.exec("COMMIT");
      } catch (error) {
        database.exec("ROLLBACK");
        throw error;
      }
    });
    const before = snapshotLegacyRows(backend.tmpDir, officeSeed.workspaceId);
    const createdProfileIds: string[] = [];
    const boundAgentIds: string[] = [];
    try {
      await backend.restart({
        KANDEV_FEATURES_OFFICE: "true",
        KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
      });
      const after = snapshotLegacyRows(backend.tmpDir, officeSeed.workspaceId);
      expect(after).toEqual(before);
      const report = withDatabase(backend.tmpDir, (database) => {
        const row = database
          .prepare(
            "SELECT status, report_json FROM office_routing_migration WHERE workspace_id = ?",
          )
          .get(officeSeed.workspaceId) as { status: string; report_json: string } | undefined;
        if (!row) throw new Error("legacy Office routing migration marker missing");
        return {
          status: row.status,
          report: JSON.parse(row.report_json) as {
            created_profile_ids?: string[];
            bound_agent_ids?: string[];
          },
        };
      });
      createdProfileIds.push(...(report.report.created_profile_ids ?? []));
      boundAgentIds.push(...(report.report.bound_agent_ids ?? []));
      expect(createdProfileIds.length).toBeGreaterThan(0);
      const migrated = await apiClient.getAgentProfile(createdProfileIds[0]!);
      expect(migrated.kind).toBe("dynamic");
      expect(
        migrated.dynamic?.candidates.map((candidate) => candidate.executionProfileId),
      ).toContain(seedData.agentProfileId);

      await testPage.goto(`/office/agents/${officeSeed.agentId}/configuration`);
      await expect(testPage.getByTestId("agent-execution-profile-selector")).toBeVisible({
        timeout: 15_000,
      });
      expect(
        (await officeApi.rawRequest("GET", `/workspaces/${officeSeed.workspaceId}/routing`)).status,
      ).toBe(404);
    } finally {
      for (const agentId of boundAgentIds) {
        await officeApi
          .updateAgent(agentId, { agent_profile_id: seedData.agentProfileId })
          .catch(() => undefined);
      }
      for (const profileId of createdProfileIds) {
        await apiClient.deleteAgentProfile(profileId, true).catch(() => undefined);
      }
      await backend.restart().catch(() => undefined);
    }
  });
});
