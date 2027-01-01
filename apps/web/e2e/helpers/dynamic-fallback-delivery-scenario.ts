import fs from "node:fs/promises";
import { expect, type Page, type TestInfo } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import {
  cleanupDynamicFallbackProfiles,
  createDynamicFallbackProfile,
} from "./dynamic-unclassified-fallback";
import { attachTurnFinishedNotificationCapture } from "./notifications-capture";
import {
  runAcceptedFallback,
  runHeldFallback,
  runRejectedFallback,
  type FallbackScenarioContext,
} from "./dynamic-fallback-delivery";

type FallbackOutcome = "accepted" | "held" | "rejected";

function fallbackSuccessorEnvVars(
  outcome: FallbackOutcome,
  releaseFile: string,
  promptReleaseFile: string,
  traceFile: string,
) {
  if (outcome === "accepted") {
    return [
      { key: "E2E_MOCK_AGENT_INITIALIZE_RELEASE_FILE", value: releaseFile },
      { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: traceFile },
    ];
  }
  if (outcome === "held") {
    return [
      { key: "E2E_MOCK_AGENT_INITIALIZE_RELEASE_FILE", value: releaseFile },
      { key: "E2E_MOCK_AGENT_DYNAMIC_FALLBACK_RELEASE_FILE", value: promptReleaseFile },
      { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: traceFile },
    ];
  }
  return [
    { key: "E2E_MOCK_AGENT_REJECT_DYNAMIC_FALLBACK", value: "true" },
    { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: traceFile },
  ];
}

async function createFallbackScenarioSetup(options: {
  apiClient: ApiClient;
  seedData: SeedData;
  testInfo: TestInfo;
  outcome: FallbackOutcome;
  device: string;
  notificationProviderIDs: string[];
  dynamicProfileIDs: string[];
  candidateProfileIDs: string[];
}) {
  const {
    apiClient,
    seedData,
    testInfo,
    outcome,
    device,
    notificationProviderIDs,
    dynamicProfileIDs,
    candidateProfileIDs,
  } = options;
  const notificationProviderResponse = await apiClient.rawRequest(
    "POST",
    "/api/v1/notification-providers",
    {
      name: `${device} dynamic fallback delivery ${Date.now()}`,
      type: "local",
      events: ["session.turn_finished"],
    },
  );
  expect(notificationProviderResponse.ok).toBe(true);
  const notificationProvider = (await notificationProviderResponse.json()) as { id: string };
  notificationProviderIDs.push(notificationProvider.id);
  const releaseFile =
    outcome === "accepted" || outcome === "held"
      ? testInfo.outputPath("fallback-successor-initialize.release")
      : "";
  const promptReleaseFile =
    outcome === "held" ? testInfo.outputPath("fallback-successor-prompt.release") : "";
  const traceFile = testInfo.outputPath("fallback-successor-acp.jsonl");
  if (releaseFile) await fs.rm(releaseFile, { force: true });
  if (promptReleaseFile) await fs.rm(promptReleaseFile, { force: true });
  await fs.rm(traceFile, { force: true });
  const profile = await createDynamicFallbackProfile(apiClient, seedData, {
    name: `${device} dynamic fallback delivery ${outcome} ${Date.now()}`,
    enabled: false,
    isolateFirstCandidate: true,
    transientOnExhausted: "skip",
    successorModel: "mock-smart",
    successorEnvVars: fallbackSuccessorEnvVars(outcome, releaseFile, promptReleaseFile, traceFile),
  });
  dynamicProfileIDs.push(profile.dynamicProfile.id);
  candidateProfileIDs.push(profile.firstCandidate.id, profile.secondCandidate.id);
  return { profile, releaseFile, promptReleaseFile, traceFile };
}

export async function runDynamicFallbackDeliveryScenario(options: {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  testInfo: TestInfo;
  outcome: FallbackOutcome;
}) {
  const { page, apiClient, backend, seedData, testInfo, outcome } = options;
  const device = testInfo.project.name.startsWith("mobile") ? "phone" : "desktop";
  const turnFinishedNotifications = attachTurnFinishedNotificationCapture(page);
  const releaseFeature = await backend.useEnv({
    KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true",
  });
  const dynamicProfileIDs: string[] = [];
  const candidateProfileIDs: string[] = [];
  const taskIDs: string[] = [];
  const notificationProviderIDs: string[] = [];

  try {
    const setup = await createFallbackScenarioSetup({
      apiClient,
      seedData,
      testInfo,
      outcome,
      device,
      notificationProviderIDs,
      dynamicProfileIDs,
      candidateProfileIDs,
    });
    const { profile, releaseFile, promptReleaseFile, traceFile } = setup;
    const onTaskCreated = (taskID: string) => taskIDs.push(taskID);
    const scenarioContext: FallbackScenarioContext = {
      page,
      apiClient,
      seedData,
      testInfo,
      profile,
      traceFile,
      device,
      turnFinishedNotifications,
      onTaskCreated,
    };
    if (outcome === "accepted") {
      await runAcceptedFallback({ ...scenarioContext, releaseFile, traceFile });
    } else if (outcome === "held") {
      await runHeldFallback({ ...scenarioContext, releaseFile, promptReleaseFile });
    } else {
      await runRejectedFallback(scenarioContext);
    }
  } finally {
    const failures: unknown[] = [];
    for (const taskID of taskIDs) {
      try {
        await apiClient.deleteTask(taskID);
      } catch (error) {
        failures.push(error);
      }
    }
    try {
      await cleanupDynamicFallbackProfiles(apiClient, dynamicProfileIDs, candidateProfileIDs);
    } catch (error) {
      failures.push(error);
    }
    for (const providerID of notificationProviderIDs) {
      try {
        const response = await apiClient.rawRequest(
          "DELETE",
          `/api/v1/notification-providers/${providerID}`,
        );
        if (!response.ok)
          throw new Error(`Notification provider cleanup failed: ${response.status}`);
      } catch (error) {
        failures.push(error);
      }
    }
    try {
      await releaseFeature();
    } catch (error) {
      failures.push(error);
    }
    if (failures.length > 0) {
      throw new AggregateError(failures, "Dynamic fallback delivery cleanup failed");
    }
  }
}
