import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import {
  defaultLinkAddress,
  linkAddressProblem,
  machineActions,
  remoteMachinesErrorKey,
} from "./presentation";

describe("machineActions", () => {
  it.each([
    ["pending", ["deny", "approve"]],
    ["online", ["revoke"]],
    ["disconnected", ["revoke"]],
    ["denied", ["dismiss"]],
    ["expired", ["dismiss"]],
    ["revoked", ["dismiss"]],
    ["ended", ["dismiss"]],
  ] as const)("offers %s machines only their valid actions", (state, actions) => {
    expect(machineActions(state)).toEqual(actions);
  });
});

describe("linkAddressProblem", () => {
  it.each([
    ["https://kandev.example.com", null],
    ["https://kandev.example.com/base/", null],
    ["http://localhost:38429", null],
    ["http://127.0.0.1:38429", null],
    ["http://10.8.4.20:38429", null],
    ["http://172.31.0.1", null],
    ["http://192.168.1.5", null],
    ["http://100.64.0.9", null],
    ["http://[fd12::1]:8080", null],
    ["http://[::1]", null],
    ["http://kandev.example.com", "insecure"],
    ["http://8.8.8.8", "insecure"],
    ["http://172.32.0.1", "insecure"],
    ["ftp://kandev.example.com", "invalid"],
    ["kandev.example.com", "invalid"],
    ["https://user:pw@kandev.example.com", "invalid"],
    ["https://kandev.example.com/?q=1", "invalid"],
  ])("classifies %s", (address, problem) => {
    expect(linkAddressProblem(address)).toBe(problem);
  });
});

describe("remoteMachinesErrorKey", () => {
  it("translates known server codes and falls back for others", () => {
    const conflict = new ApiError("conflict", 409, { error: "remote_machines_state_conflict" });
    expect(remoteMachinesErrorKey(conflict)).toBe("executors:remoteMachinesErrorConflict");
    expect(remoteMachinesErrorKey(new Error("boom"))).toBe("executors:remoteMachinesErrorGeneric");
  });
});

describe("defaultLinkAddress", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("points machines at the backend origin, not a separate dev frontend", () => {
    vi.stubGlobal("window", {
      location: { protocol: "http:", hostname: "10.0.0.5", origin: "http://10.0.0.5:5173" },
      __KANDEV_API_PORT: "38429",
    });
    expect(defaultLinkAddress()).toBe("http://10.0.0.5:38429");
  });
});
