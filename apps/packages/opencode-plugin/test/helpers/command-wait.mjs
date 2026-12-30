// Isolated provider probe. Keep only the identity and ordering fields used
// by the assertions, never the command, output, or model request body.
import { appendFileSync } from "node:fs";
import { join } from "node:path";

export default {
  id: "kandev-command-wait-probe",
  async setup(ctx) {
    const record = (value) =>
      appendFileSync(join(ctx.options.root, "facts"), JSON.stringify(value) + "\n");
    const abort = new AbortController();
    const events = ctx.event.subscribe({
      types: [
        "shell.created",
        "shell.exited",
        "session.inbox.enqueued",
        "session.inbox.delivered",
        "session.inbox.cancelled",
        "session.execution.started",
        "session.execution.succeeded",
        "session.execution.failed",
        "session.execution.interrupted",
      ],
      signal: abort.signal,
    });
    async function observe() {
      for await (const event of events) {
        const { type, data, durable } = event;
        const item = data.item;
        const metadata = item?.type === "synthetic" ? item.payload.metadata : undefined;
        record({
          type,
          session: data.sessionID ?? data.info?.metadata?.sessionID,
          shell: metadata?.shellID ?? data.info?.id ?? data.id,
          job: metadata?.jobID,
          inbox: data.inboxID,
          execution: data.executionID,
          sequence: durable?.seq,
          fields: Object.keys(data),
        });
      }
    }
    void observe().catch(() => {
      if (!abort.signal.aborted) record({ type: "subscription failed" });
    });
    await ctx.session.hook("experimental.idle", ({ sessionID, background }) => {
      record({
        type: "idle",
        session: sessionID,
        live: background
          .filter((job) => job.kind === "shell" && job.sessionID === sessionID)
          .map((job) => job.shellID),
      });
    });
    await ctx.session.hook("context", ({ sessionID, messages }) => {
      record({
        type: "context",
        session: sessionID,
        shells: messages.flatMap((m) =>
          m.role === "user" && m.metadata?.shellID ? [m.metadata.shellID] : [],
        ),
      });
    });
    return () => abort.abort();
  },
};
