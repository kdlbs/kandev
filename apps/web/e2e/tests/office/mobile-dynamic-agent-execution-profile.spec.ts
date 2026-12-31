import path from "node:path";
import { expect, test } from "../../fixtures/office-fixture";
import { waitForHttp } from "../../helpers/causal-waits";
import { DatabaseSync } from "../../helpers/node-sqlite";

function withDatabase<T>(tmpDir: string, run: (database: DatabaseSync) => T): T {
  const database = new DatabaseSync(path.join(tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    return run(database);
  } finally {
    database.close();
  }
}

test.describe("Office dynamic execution profile on mobile", () => {
  test("binds a dynamic profile from the configuration page", async ({
    testPage,
    backend,
    apiClient,
    officeApi,
    officeSeed,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const releaseFeature = await backend.useEnv({
      KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
    });
    let concreteProfileId: string | undefined;
    let dynamicProfileId: string | undefined;

    try {
      await expect
        .poll(
          async () => {
            const { agents } = await apiClient.listAgents();
            return agents.some((agent) =>
              agent.profiles?.some((profile) => profile.id === seedData.agentProfileId),
            );
          },
          { timeout: 15_000 },
        )
        .toBe(true);

      const seed = await apiClient.getAgentProfile(seedData.agentProfileId);
      concreteProfileId = (
        await apiClient.createAgentProfile(seed.agentId, "Mobile concrete Office execution", {
          model: seed.model,
        })
      ).id;
      const response = await apiClient.rawRequest("POST", "/api/v1/agents/dynamic/profiles", {
        name: "Mobile Office execution route",
        dynamic: {
          version: 1,
          candidates: [
            {
              position: 0,
              execution_profile_id: seedData.agentProfileId,
              enabled: true,
            },
          ],
        },
      });
      if (!response.ok) {
        throw new Error(
          `Dynamic profile creation failed (${response.status}): ${await response.text()}`,
        );
      }
      dynamicProfileId = ((await response.json()) as { id: string }).id;

      await testPage.goto(`/office/agents/${officeSeed.agentId}/configuration`);
      const picker = testPage.getByTestId("agent-execution-profile-selector");
      await expect(picker).toBeVisible({ timeout: 15_000 });
      const pickerBox = await picker.boundingBox();
      expect(pickerBox).not.toBeNull();
      expect(pickerBox!.height).toBeGreaterThanOrEqual(44);

      await picker.tap();
      const concreteOption = testPage.locator(`[data-value="${concreteProfileId}"]`);
      await expect(concreteOption).toBeVisible();
      await concreteOption.tap();
      const savedConcrete = waitForHttp(
        testPage,
        "PATCH",
        new RegExp(`/api/v1/office/agents/${officeSeed.agentId}$`),
      );
      await testPage.getByRole("button", { name: "Save Configuration" }).tap();
      await savedConcrete;
      expect((await officeApi.getAgent(officeSeed.agentId)).execution_agent_profile_id).toBe(
        concreteProfileId,
      );

      await testPage.reload();
      const reloadedPicker = testPage.getByTestId("agent-execution-profile-selector");
      await expect(reloadedPicker).toBeVisible({ timeout: 15_000 });
      await reloadedPicker.tap();
      const option = testPage.locator(`[data-value="${dynamicProfileId}"]`);
      await expect(option).toBeVisible();
      await option.tap();

      const saved = waitForHttp(
        testPage,
        "PATCH",
        new RegExp(`/api/v1/office/agents/${officeSeed.agentId}$`),
      );
      await testPage.getByRole("button", { name: "Save Configuration" }).tap();
      await saved;

      const agent = await officeApi.getAgent(officeSeed.agentId);
      expect(agent.execution_agent_profile_id).toBe(dynamicProfileId);
    } finally {
      try {
        await officeApi.updateAgent(officeSeed.agentId, {
          agent_profile_id: seedData.agentProfileId,
        });
      } finally {
        try {
          if (dynamicProfileId) await apiClient.deleteAgentProfile(dynamicProfileId, true);
          if (concreteProfileId) await apiClient.deleteAgentProfile(concreteProfileId, true);
        } finally {
          await releaseFeature();
        }
      }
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
});
