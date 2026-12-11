import { StateProvider } from "@/components/state-provider";
import type { ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render as renderUI, screen } from "@testing-library/react";
import type { SentryConfig } from "@/lib/types/sentry";
import { SentryInstanceCard } from "./sentry-instance-card";

function render(ui: ReactElement) {
  return renderUI(ui, { wrapper: StateProvider });
}

function instance(id: string, name: string): SentryConfig {
  return {
    id,
    workspaceId: "workspace-1",
    name,
    authMethod: "auth_token",
    url: "https://sentry.example.com",
    hasSecret: false,
    lastOk: false,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-01T00:00:00Z",
  };
}

afterEach(() => {
  cleanup();
  Object.defineProperty(window, "innerWidth", { configurable: true, value: 1024 });
});

describe("SentryInstanceCard", () => {
  it("names the phone instance in a sheet and keeps its delete button mounted", () => {
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
    const onCancel = vi.fn();
    render(
      <SentryInstanceCard
        instance={instance("production", "Production")}
        onEdit={vi.fn()}
        onDelete={vi.fn()}
        isFinePointer={false}
        confirmingDelete
        onDeleteCancel={onCancel}
        onDeleteConfirm={vi.fn()}
      />,
    );
    const sheet = screen.getByRole("dialog");
    expect(sheet.getAttribute("data-slot")).toBe("drawer-content");
    expect(sheet.textContent).toContain("Production");
    expect(screen.getByTestId("sentry-instance-delete-button").isConnected).toBe(true);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(onCancel).toHaveBeenCalledExactlyOnceWith("production");
  });
  it("gives each instance action a distinct accessible name", () => {
    render(
      <>
        <SentryInstanceCard
          instance={instance("instance-1", "Production")}
          onEdit={() => {}}
          onDelete={() => {}}
          isFinePointer
          confirmingDelete={false}
          onDeleteCancel={() => {}}
          onDeleteConfirm={() => {}}
        />
        <SentryInstanceCard
          instance={instance("instance-2", "Self-hosted")}
          onEdit={() => {}}
          onDelete={() => {}}
          isFinePointer
          confirmingDelete={false}
          onDeleteCancel={() => {}}
          onDeleteConfirm={() => {}}
        />
      </>,
    );

    expect(screen.getByRole("button", { name: "Edit Production Sentry instance" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Delete Self-hosted Sentry instance" })).toBeTruthy();
  });

  it("reports which instance owns a closing confirmation", () => {
    const onDeleteCancel = vi.fn();

    render(
      <SentryInstanceCard
        instance={instance("instance-2", "Self-hosted")}
        onEdit={() => {}}
        onDelete={() => {}}
        isFinePointer
        confirmingDelete
        onDeleteCancel={onDeleteCancel}
        onDeleteConfirm={() => {}}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    expect(onDeleteCancel).toHaveBeenCalledWith("instance-2");
  });
});
