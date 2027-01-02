import { describe, expect, it } from "vitest";
import type { InboxItem } from "@/lib/types/inbox";
import { permissionMessage } from "./item-presentation";

describe("permissionMessage", () => {
  it("keeps action details and offered decision metadata from the Inbox item", () => {
    const command = "git status";
    const item: InboxItem = {
      kind: "permission",
      key: "session:request",
      revision: "",
      group: "blocking",
      task_id: "task",
      task_title: "Task",
      session_id: "session",
      since: "2027-01-01T00:00:00Z",
      hidden: null,
      detail: {
        id: "pending",
        request_id: "request",
        title: "Run command",
        context: "Fallback description",
        action_details: { command, raw_input: { command } },
        options: [
          {
            option_id: "cancel",
            label: "Cancel",
            kind: "reject_once",
            metadata: { codex_app_server: true, codex_decision: "cancel" },
          },
        ],
      },
    };

    const message = permissionMessage(item);

    expect(message?.metadata).toMatchObject({
      action_details: {
        command,
        raw_input: { command },
        description: "Fallback description",
      },
      options: [
        {
          option_id: "cancel",
          metadata: { codex_app_server: true, codex_decision: "cancel" },
        },
      ],
    });
  });
});
