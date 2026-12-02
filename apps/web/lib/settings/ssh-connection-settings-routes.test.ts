import { describe, expect, it } from "vitest";
import { sshConnectionSettingsPath } from "./ssh-connection-settings-routes";

// @covers AC-EXECUTORS-SSH-CONNECTIONS-005.6
describe("SSH setup links", () => {
  it("keeps bastion context across identity creation and return", () => {
    const state = new URLSearchParams({
      tab: "connections",
      id: "target/a",
      return_connection: "outer",
    });
    const created = new URL(
      sshConnectionSettingsPath(state, {
        tab: "identities",
        id: null,
        new: "1",
        return_identity_connection: "target/a",
      }),
      "http://localhost",
    );
    expect(created.pathname).toBe("/settings/executors/ssh-connections");
    const returned = new URL(
      sshConnectionSettingsPath(created.searchParams, {
        tab: "connections",
        id: "target/a",
        new: null,
        return_identity_connection: null,
      }),
      "http://localhost",
    );
    expect(Object.fromEntries(returned.searchParams)).toEqual(Object.fromEntries(state));
  });
  it("does not propagate unrecognized or credential-bearing query fields", () => {
    const href = sshConnectionSettingsPath(
      new URLSearchParams(
        "password=secret&adopt_executor=executor&adopt_digest=digest&tab=identities&id=a",
      ),
    );
    expect(href).toBe("/settings/executors/ssh-connections?tab=identities&id=a");
  });
});

// @covers AC-EXECUTORS-SSH-CONNECTIONS-004.9, 004.11, 004.22
it("drops legacy detail sections and retains explicit edit mode", () => {
  const valid = sshConnectionSettingsPath(
    new URLSearchParams("id=a&section=access&return_section=diagnostics&mode=edit"),
  );
  expect(valid).toBe("/settings/executors/ssh-connections?id=a&mode=edit");
  expect(sshConnectionSettingsPath(new URLSearchParams("id=a&section=password&mode=trust"))).toBe(
    "/settings/executors/ssh-connections?id=a",
  );
});
