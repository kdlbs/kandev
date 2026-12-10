import { expect, it } from "vitest";
import { executorProfileRevision } from "./executor-profile-revision";
it("keeps native and Kubernetes save revisions stable when the server assigns readonly identities", () => {
  const payload = {
    name: "Profile",
    prepare_script: "",
    cleanup_script: "",
    env_vars: [{ key: "TOKEN", workspace_provided: true }],
  };
  expect(executorProfileRevision(payload)).toBe(
    executorProfileRevision({
      ...payload,
      env_vars: [{ key: "TOKEN", workspace_secret_slot_id: "assigned" }],
    }),
  );
  expect(executorProfileRevision(payload)).not.toBe(
    executorProfileRevision({ ...payload, env_vars: [{ key: "OTHER", workspace_provided: true }] }),
  );
});
