import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { EnvVarsCard, envVarsToRows } from "./env-vars-card";
import { EnvVarsGroup } from "./env-vars-group";

afterEach(cleanup);

it("keeps reordered saved variable rows clean and matches their baselines by key", () => {
  const saved = [
    { key: "PROFILE_LAYOUT_VALUE", value: "first draft" },
    { key: "SPRITES_API_TOKEN", secret_id: "sprites-token" },
  ];
  const draft = [
    { key: "SPRITES_API_TOKEN", secret_id: "sprites-token" },
    { key: "PROFILE_LAYOUT_VALUE", value: "first draft" },
  ];
  render(
    <EnvVarsCard
      rows={envVarsToRows(draft)}
      baselineRows={envVarsToRows(saved)}
      secrets={[]}
      onAdd={() => {}}
      onUpdate={() => {}}
      onRemove={() => {}}
    />,
  );

  expect(screen.getByTestId("env-vars-card").getAttribute("data-settings-dirty")).toBe("false");
  expect(screen.getByTestId("env-var-row-0").getAttribute("data-settings-dirty")).toBe("false");
  expect(screen.getByTestId("env-var-row-1").getAttribute("data-settings-dirty")).toBe("false");
});

it("hides managed rows without changing the indexes of editable variables", () => {
  const onRemove = vi.fn();
  const onAdd = vi.fn();
  const rows = envVarsToRows([
    { key: "SPRITES_API_TOKEN", secret_id: "sprites-token" },
    { key: "PROFILE_LAYOUT_VALUE", value: "saved" },
  ]);
  render(
    <EnvVarsGroup
      rows={rows}
      baselineRows={rows}
      secrets={[]}
      onAdd={onAdd}
      onUpdate={() => {}}
      onRemove={onRemove}
      hiddenKeys={["SPRITES_API_TOKEN"]}
      hiddenRowNote={<a href="#general">The Sprites API token is set in General.</a>}
    />,
  );

  expect(screen.queryByDisplayValue("SPRITES_API_TOKEN")).toBeNull();
  expect(screen.getByDisplayValue("PROFILE_LAYOUT_VALUE")).toBeTruthy();
  expect(
    screen.getByRole("link", { name: "The Sprites API token is set in General." }),
  ).toBeTruthy();
  fireEvent.click(screen.getByTestId("env-var-remove-1"));
  expect(onRemove).toHaveBeenCalledWith(1);

  expect(screen.queryByTestId("env-var-new-key-input")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "Add variable" }));
  fireEvent.change(screen.getByTestId("env-var-new-key-input"), { target: { value: "NEW_KEY" } });
  fireEvent.click(screen.getByTestId("env-var-add-button"));
  expect(onAdd).toHaveBeenCalledWith(expect.objectContaining({ key: "NEW_KEY" }));
  expect(screen.queryByTestId("env-var-new-key-input")).toBeNull();
});
