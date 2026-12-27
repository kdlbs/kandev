import fs from "node:fs";
import { test, expect, kubernetesProfileConfig } from "../../fixtures/kubernetes-test-base";
import { runWithBackendRecovery } from "../../fixtures/test-base";
import {
  execInKubernetesPod,
  waitForKubernetesPod,
  waitForKubernetesPVC,
  waitForKubernetesResourceAbsent,
  waitForTaskSessionState,
} from "../../helpers/kubernetes";
import { waitForAgentMessage, waitForSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";
import { watchWs } from "../../helpers/causal-waits";
import { sanitizeSessionErrorDetails } from "../../../lib/session-error-details";

function isFetchTransportError(error: unknown): boolean {
  return error instanceof TypeError && /fetch failed|network error/i.test(error.message);
}

// Repeated real-cluster setup can exhaust the job before failure artifacts are written.
test.describe.configure({ retries: 0 });

test.afterEach(async ({ backend }, testInfo) => {
  if (testInfo.status !== testInfo.expectedStatus) {
    await testInfo.attach("backend-log", { path: backend.logPath, contentType: "text/plain" });
  }
});

// @covers AC-EXECUTORS-K8S-FAILURE-RECOVERY-001.1 through .4
// @covers AC-PLATFORM-STARTUP-HOUSEKEEPING-002.3
for (const restart of [false, true]) {
  const title = restart
    ? "preserves Kubernetes workspace after recoverable agent error and backend restart"
    : "preserves Kubernetes workspace after recoverable agent error";
  test(title, async ({ apiClient, seedData, cluster, backend, testPage }) => {
    test.setTimeout(360_000);
    const profile = await apiClient.createExecutorProfile(seedData.executorId, {
      name: "Recoverable failure managed workspace",
      config: kubernetesProfileConfig(cluster, {
        "workspace.mode": "managed_pvc",
        "workspace.size": "1Gi",
        "workspace.access_modes": JSON.stringify(["ReadWriteOnce"]),
      }),
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });
    try {
      await apiClient.saveUserSettings({ prevent_auto_start_agent_on_open: true });
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Kubernetes failure recovery",
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          executor_id: seedData.executorId,
          executor_profile_id: profile.id,
        },
      );
      const sessionId = task.session_id!;
      expect(sessionId).toBeTruthy();
      await waitForSessionDone(apiClient, task.id, sessionId, "Initial Kubernetes turn");
      const pod = await waitForKubernetesPod(cluster, task.id, sessionId);
      const claim = await waitForKubernetesPVC(cluster, task.id, sessionId);
      execInKubernetesPod(cluster, pod.metadata.name, [
        "/bin/sh",
        "-c",
        "printf retained > /workspace/recovery-sentinel",
      ]);
      const session = new SessionPage(testPage);
      const logOffset = fs.readFileSync(backend.logPath, "utf8").length;
      await apiClient.addUserMessage(task.id, sessionId, "/crash");
      await waitForTaskSessionState(apiClient, task.id, sessionId, "WAITING_FOR_INPUT");
      await expect
        .poll(
          () =>
            fs
              .readFileSync(backend.logPath, "utf8")
              .slice(logOffset)
              .split("\n")
              .some(
                (line) =>
                  line.includes(task.id) &&
                  line.includes("agent stopped and removed from tracking"),
              ),
          {
            timeout: 30_000,
            message: "Waiting for failed execution cleanup before checking retention",
          },
        )
        .toBe(true);
      expect((await waitForKubernetesPod(cluster, task.id, sessionId)).metadata.uid).toBe(
        pod.metadata.uid,
      );
      expect((await waitForKubernetesPVC(cluster, task.id, sessionId)).metadata.uid).toBe(
        claim.metadata.uid,
      );
      if (restart) {
        const userMessageIds = (await apiClient.listSessionMessages(sessionId)).messages
          .filter((message) => message.author_type === "user")
          .map((message) => message.id);
        await backend.restart();
        await backend.ensureReady();
        const restored = (await apiClient.getTaskSession(sessionId)).session;
        expect(restored.id).toBe(sessionId);
        expect(restored.state).toBe("WAITING_FOR_INPUT");
        expect(
          (await apiClient.listSessionMessages(sessionId)).messages
            .filter((message) => message.author_type === "user")
            .map((message) => message.id),
        ).toEqual(userMessageIds);
        expect((await waitForKubernetesPod(cluster, task.id, sessionId)).metadata.uid).toBe(
          pod.metadata.uid,
        );
        expect((await waitForKubernetesPVC(cluster, task.id, sessionId)).metadata.uid).toBe(
          claim.metadata.uid,
        );
        await expect
          .poll(
            async () => {
              let environment: Awaited<ReturnType<typeof apiClient.getTaskEnvironment>>;
              try {
                environment = await apiClient.getTaskEnvironment(task.id);
              } catch (error) {
                // A request can lose its connection while the restarted backend is settling.
                // Treat only transport errors as a pending poll; API and decoding errors must fail.
                if (isFetchTransportError(error)) return "transport-unavailable";
                throw error;
              }
              if (!environment) return "missing";
              const hasInvalidRepository = (environment.repos ?? []).some(
                (repo) => repo.status === "failed" || repo.status === "deleted",
              );
              if (environment.status === "ready" && !hasInvalidRepository) return "ready";
              return `${environment.status}:${hasInvalidRepository ? "invalid-repository" : "pending"}`;
            },
            {
              timeout: 90_000,
              message: "Waiting for the Kubernetes workspace to become reusable after restart",
            },
          )
          .toBe("ready");
        await expect
          .poll(
            async () => {
              try {
                return (await apiClient.getTaskSession(sessionId)).session.recovery_summary
                  ?.connection;
              } catch (error) {
                // Treat transient transport resets during backend startup as pending.
                if (isFetchTransportError(error)) return "transport-unavailable";
                throw error;
              }
            },
            {
              timeout: 150_000,
              message: "Waiting for startup recovery to settle the stopped Kubernetes session",
            },
          )
          .toBe("stopped");
      }
      const ws = watchWs(testPage);
      await testPage.goto(`/t/${task.id}`);
      await session.waitForLoad();
      await expect(session.recoveryResumeButton()).toBeVisible({ timeout: 30_000 });
      const [recovery] = await Promise.all([
        ws.waitForResponse("session.recover", { timeout: 30_000 }).catch((error: unknown) => {
          throw new Error(sanitizeSessionErrorDetails(error));
        }),
        session.recoveryResumeButton().click({ timeout: 30_000 }),
      ]);
      expect(recovery.payload.success).toBe(true);
      const editor = session.activeChat().getByTestId("chat-input-editor");
      await expect(editor).toHaveAttribute("contenteditable", "true", { timeout: 90_000 });
      await expect(session.recoveryResumeButton()).toHaveCount(0);
      await waitForTaskSessionState(apiClient, task.id, sessionId, "WAITING_FOR_INPUT", 90_000);
      const reply = restart ? "recovered-after-restart" : "recovered-after-failure";
      await apiClient.addUserMessage(task.id, sessionId, `e2e:message("${reply}")`);
      await waitForAgentMessage(apiClient, sessionId, reply);
      await waitForSessionDone(apiClient, task.id, sessionId, "Recovered Kubernetes turn");
      expect((await waitForKubernetesPod(cluster, task.id, sessionId)).metadata.uid).toBe(
        pod.metadata.uid,
      );
      expect(
        execInKubernetesPod(cluster, pod.metadata.name, ["cat", "/workspace/recovery-sentinel"]),
      ).toBe("retained");
      await apiClient.archiveTask(task.id);
      await waitForKubernetesResourceAbsent(cluster, "pod", pod.metadata.name);
      await waitForKubernetesResourceAbsent(cluster, "persistentvolumeclaim", claim.metadata.name);
    } finally {
      try {
        await runWithBackendRecovery(backend, () =>
          apiClient.saveUserSettings({ prevent_auto_start_agent_on_open: false }),
        );
      } finally {
        await runWithBackendRecovery(backend, async () => {
          const { executors } = await apiClient.listExecutors();
          // A lost DELETE response can mean the profile is already gone.
          const profileStillExists = executors.some(
            (executor) =>
              executor.id === seedData.executorId &&
              executor.profiles?.some(({ id }) => id === profile.id),
          );
          if (profileStillExists) await apiClient.deleteExecutorProfile(profile.id);
        });
      }
    }
  });
}
