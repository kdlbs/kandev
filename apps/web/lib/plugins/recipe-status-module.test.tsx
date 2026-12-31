import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import * as React from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { PluginDataResource, PluginDataSnapshot, PluginDataStatus } from "@kdlbs/plugin-sdk";
import { RecipeStatusFrame } from "@/components/plugins/recipe-status-frame";

const MODULE_SOURCE = readFileSync(
  resolve(process.cwd(), "lib/plugins/__fixtures__/recipe-status-module.js"),
  "utf8",
);
const PLUGIN_ID = "kandev-plugin-demo";
const READY_STATUS: PluginDataStatus = { agentLabel: "Claude", state: "WAITING_FOR_INPUT" };

type RegisteredPlugin = { initialize(registry: unknown, host: unknown): void };
type StatusSnapshot = PluginDataSnapshot<PluginDataStatus | null>;
type RegisterWindow = Window & {
  registerKandevPlugin?: (id: string, plugin: RegisteredPlugin, moduleUrl?: string) => void;
};
let moduleInstance = 0;

async function loadRegisteredPlugin(): Promise<RegisteredPlugin> {
  let registered: RegisteredPlugin | undefined;
  let registeredUrl = "";
  const target = window as RegisterWindow;
  const previous = target.registerKandevPlugin;
  const source = `${MODULE_SOURCE}\n// evaluation ${++moduleInstance}`;
  const url = `data:text/javascript;base64,${Buffer.from(source, "utf8").toString("base64")}`;
  target.registerKandevPlugin = (id, plugin, moduleUrl) => {
    expect(id).toBe(PLUGIN_ID);
    registeredUrl = moduleUrl ?? "";
    registered = plugin;
  };
  try {
    await import(/* @vite-ignore */ url);
  } finally {
    target.registerKandevPlugin = previous;
  }
  expect(registeredUrl).toBe(url);
  if (!registered) throw new Error("module did not register a plugin");
  return registered;
}

function makeResource(snapshot: StatusSnapshot): PluginDataResource<PluginDataStatus | null> {
  return {
    getSnapshot: () => snapshot,
    subscribe: () => () => {},
    refetch: async () => {},
  };
}

function stubHost(snapshot: StatusSnapshot) {
  const openChat = vi.fn(async () => "ok" as const);
  const selectedAgent = vi.fn(() => makeResource(snapshot));
  const host = {
    React,
    ui: {
      Card: ({ children }: { children?: React.ReactNode }) => (
        <div data-testid="card">{children}</div>
      ),
      CardHeader: ({ children }: { children?: React.ReactNode }) => <div>{children}</div>,
      CardTitle: ({ children }: { children?: React.ReactNode }) => <div>{children}</div>,
      CardContent: ({ children }: { children?: React.ReactNode }) => <div>{children}</div>,
      Badge: ({ children }: { children?: React.ReactNode }) => <span>{children}</span>,
      Action: ({ label, onClick }: { label: string; onClick?: () => void }) => (
        <button onClick={onClick}>{label}</button>
      ),
      Button: ({
        children,
        variant,
        onClick,
      }: {
        children?: React.ReactNode;
        variant?: string;
        onClick?: () => void;
      }) => (
        <button data-variant={variant} onClick={onClick}>
          {children}
        </button>
      ),
      StatusFrame: RecipeStatusFrame,
    },
    dataV1: { selectedAgent, openChat },
  };
  return { host, openChat, selectedAgent };
}

async function mountGeneratedRoute(snapshot: StatusSnapshot) {
  const plugin = await loadRegisteredPlugin();
  const { host, openChat, selectedAgent } = stubHost(snapshot);
  const registerRoute = vi.fn();
  plugin.initialize({ registerRoute }, host);
  expect(registerRoute).toHaveBeenCalledTimes(1);
  const [path, Component] = registerRoute.mock.calls[0] as [string, React.ComponentType];
  expect(path).toBe(`/plugins/${PLUGIN_ID}`);
  expect(selectedAgent).toHaveBeenCalledTimes(1);
  return { Component, openChat, selectedAgent };
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("generated recipe module", () => {
  it("renders the status card and opens chat from the Action", async () => {
    const { Component, openChat, selectedAgent } = await mountGeneratedRoute({
      kind: "ready",
      value: READY_STATUS,
    });
    const view = render(<Component />);

    expect(screen.queryByTestId("card")).toBeNull();
    expect(screen.getByText("Claude")).not.toBeNull();
    expect(screen.getByText("Waiting for input")).not.toBeNull();
    expect(screen.getByRole("status").textContent).toBe("Claude is Waiting for input");
    fireEvent.click(screen.getByRole("button", { name: "Open chat" }));
    expect(openChat).toHaveBeenCalledTimes(1);

    view.rerender(<Component />);
    expect(selectedAgent).toHaveBeenCalledTimes(1);
  });

  it("starts a chat from the empty state through the generated frame", async () => {
    const { Component, openChat } = await mountGeneratedRoute({ kind: "ready", value: null });
    render(<Component />);

    expect(screen.getByText("No chat selected")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Start chat" }));
    expect(openChat).toHaveBeenCalledTimes(1);
  });
});
