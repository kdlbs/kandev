import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { ReleaseEntryBody } from "./release-entry-body";

afterEach(cleanup);

it("defaults to authored notes and reveals only the selected release's commits", () => {
  const entryText = "Try the new Settings page.";
  render(
    <>
      <ReleaseEntryBody
        entry={{
          version: "2.0.0",
          date: "",
          notes: entryText,
          commits: "Reorganize internal modules.",
        }}
      />
      <ReleaseEntryBody entry={{ version: "1.0.0", date: "", notes: "Previous release commit." }} />
    </>,
  );
  const modern = within(screen.getByTestId("host-changelog-2.0.0"));
  const old = within(screen.getByTestId("host-changelog-1.0.0"));
  expect(modern.getByText(entryText)).toBeTruthy();
  expect(screen.queryByText("Previous release commit.")).toBeNull();
  fireEvent.click(old.getByRole("button", { name: "View commits" }));
  expect(old.getByText("Previous release commit.")).toBeTruthy();
  expect(modern.getByText(entryText)).toBeTruthy();
  fireEvent.click(modern.getByRole("button", { name: "View commits" }));
  expect(modern.getByText("Reorganize internal modules.")).toBeTruthy();
  fireEvent.click(modern.getByRole("button", { name: "View entries" }));
  expect(modern.getByText(entryText)).toBeTruthy();
});
