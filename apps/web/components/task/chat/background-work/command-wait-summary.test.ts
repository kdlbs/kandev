import { createInstance } from "i18next";
import { describe, expect, it } from "vitest";
import messages from "@/src/locales/en/task.json";
import { commandWaitFooter, summarizeBackgroundWork } from "./command-wait-summary";

describe("command wait summary", () => {
  it.each([
    ["live", 1, [], undefined, "OpenCode continues when it finishes."],
    ["live", 2, [], undefined, "OpenCode continues when they finish."],
    ["awaiting", 0, [], "1 failed", "Waiting for OpenCode to continue."],
    ["inspect", 0, [], "1 failed", "Send a message to carry on."],
    ["lost", 0, ["a"], "1 unconfirmed", "Connection lost. Checking again."],
    ["unknown", 0, ["a"], "1 unconfirmed", "One command may still be running."],
    ["unknown", 0, ["a", "b"], "2 unconfirmed", "2 commands may still be running."],
  ] as const)(
    "keeps %s counts and guidance before workloads load",
    async (phase, active, missing, label, footer) => {
      const t = await createInstance().init({ lng: "en", resources: { en: { task: messages } } });
      const wait = {
        phase,
        active,
        unconfirmed_work_ids: [...missing],
        completed: 2,
        failed: 1,
        interrupted: 1,
        started: 1,
        observed: 2,
      };
      expect(summarizeBackgroundWork([], [], wait, t)).toMatchObject({
        count: active,
        label,
        workloads: [],
      });
      expect(commandWaitFooter(wait, t)).toContain(footer);
    },
  );
});
