// Loaded only by the packaged CLI in the isolated conformance workspace.
import { appendFileSync, existsSync } from "node:fs";
import { join } from "node:path";

export default {
  id: "kandev-conformance-control",
  async setup(ctx) {
    const { root } = ctx.options;
    const record = (event) => appendFileSync(join(root, "events"), event + "\n");
    const abort = new AbortController();
    const events = ctx.event.subscribe({
      types: [
        "session.execution.started",
        "session.execution.interrupted",
        "session.execution.failed",
        "session.execution.succeeded",
        "shell.exited",
      ],
      signal: abort.signal,
    });
    const observe = async () => {
      for await (const event of events) record(event.type);
    };
    void observe().catch(() => {
      if (!abort.signal.aborted) record("subscription failed");
    });

    let sessionID;
    let scheduled = false;
    const marker = (name) => existsSync(join(root, name));
    await ctx.session.hook("model.request", (input) => {
      if (input.kind !== "primary") return;
      sessionID ??= input.sessionID;
    });
    await ctx.tool.hook("execute.before", (input) => {
      if (input.sessionID === sessionID) record("tool started");
    });

    async function tick() {
      if (!sessionID) return;
      if (!scheduled && marker("schedule")) {
        scheduled = true;
        await ctx.experimental.automation.create({
          sessionID,
          name: "control-schedule",
          trigger: { type: "at", at: new Date(Date.now() + 2000).toISOString() },
          action: { type: "prompt", prompt: "Scheduled test", to: { session: sessionID } },
        });
        record("scheduled");
      }
    }
    const timer = setInterval(() => void tick().catch(() => record("control failed")), 25);
    return () => {
      clearInterval(timer);
      abort.abort();
    };
  },
};
