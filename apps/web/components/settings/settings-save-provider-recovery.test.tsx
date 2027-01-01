import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useRef, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import Link from "@/components/routing/app-link";
import {
  SettingsSaveProvider,
  useSettingsSaveContributor,
  useSettingsSaveCoordinator,
  type SettingsSaveRevision,
} from "./settings-save-provider";

afterEach(cleanup);

const SAVE_CHANGES_LABEL = "Save changes";
const RESET_LABEL = "Reset";
const FLOATING_SAVE_TEST_ID = "settings-floating-save";
const SAVE_AND_LEAVE_LABEL = "Save and leave";
const APPEARANCE_PATH = "/settings/general/appearance";
const TERMINAL_PATH = "/settings/general/terminal";
const CONTRIBUTOR_STATUS_ID = "contributor-status";

type Deferred = { promise: Promise<void>; resolve: () => void };

function deferred(): Deferred {
  let resolve: () => void = () => undefined;
  const promise = new Promise<void>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

function DraftContributor({
  id,
  initialRevision = 1,
  onSave,
  onDiscard,
}: {
  id: string;
  initialRevision?: number;
  onSave: (revision: SettingsSaveRevision) => Promise<void> | void;
  onDiscard?: () => Promise<void> | void;
}) {
  const [revision, setRevision] = useState(initialRevision);
  const [savedRevision, setSavedRevision] = useState(0);
  const latestRevisionRef = useRef(revision);
  latestRevisionRef.current = revision;
  useSettingsSaveContributor({
    id,
    revision,
    isDirty: revision !== savedRevision,
    save: async (submittedRevision) => {
      await onSave(submittedRevision);
      setSavedRevision(submittedRevision as number);
    },
    discard: async (submittedRevision) => {
      await onDiscard?.();
      if (
        submittedRevision !== undefined &&
        !Object.is(submittedRevision, latestRevisionRef.current)
      ) {
        return;
      }
      setRevision(savedRevision);
    },
  });
  return <button onClick={() => setRevision((current) => current + 1)}>Edit {id}</button>;
}

function CleanStartDraftContributor({
  id,
  onSave,
}: {
  id: string;
  onSave: () => Promise<void> | void;
}) {
  const [revision, setRevision] = useState(1);
  const [savedRevision, setSavedRevision] = useState(1);
  useSettingsSaveContributor({
    id,
    revision,
    isDirty: revision !== savedRevision,
    save: async () => {
      await onSave();
      setSavedRevision(revision);
    },
    discard: () => setRevision(savedRevision),
  });
  return <button onClick={() => setRevision((current) => current + 1)}>Edit {id}</button>;
}

function ContributorStatus() {
  const coordinator = useSettingsSaveCoordinator();
  return (
    <output data-testid={CONTRIBUTOR_STATUS_ID}>
      {JSON.stringify(coordinator.contributorStates)}
    </output>
  );
}

describe("SettingsSaveProvider mid-save edits", () => {
  it("stays put when a contributor becomes dirty while the save is in flight", async () => {
    window.history.replaceState({}, "", APPEARANCE_PATH);
    const pending = deferred();
    render(
      <SettingsSaveProvider>
        <DraftContributor id="appearance" onSave={() => pending.promise} />
        <CleanStartDraftContributor id="mcp" onSave={vi.fn()} />
        <Link href={TERMINAL_PATH}>Terminal</Link>
      </SettingsSaveProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Edit appearance" }));
    fireEvent.click(screen.getByRole("link", { name: "Terminal" }));
    fireEvent.click(await screen.findByRole("button", { name: SAVE_AND_LEAVE_LABEL }));
    fireEvent.click(screen.getByRole("button", { name: "Edit mcp", hidden: true }));
    await act(async () => pending.resolve());
    await waitFor(() => expect(window.location.pathname).toBe(APPEARANCE_PATH));
    expect(screen.getByRole("button", { name: SAVE_AND_LEAVE_LABEL })).toBeTruthy();
  });

  it("does not treat a re-rendered same-id contributor as newly dirty mid-save", async () => {
    window.history.replaceState({}, "", APPEARANCE_PATH);
    const pending = deferred();
    const onSave = vi.fn(() => pending.promise);
    function PokingContributor() {
      const [, setPoke] = useState(0);
      return (
        <>
          <DraftContributor id="appearance" onSave={onSave} />
          <button onClick={() => setPoke((n) => n + 1)}>Poke appearance</button>
        </>
      );
    }
    render(
      <SettingsSaveProvider>
        <PokingContributor />
        <Link href={TERMINAL_PATH}>Terminal</Link>
      </SettingsSaveProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Edit appearance" }));
    fireEvent.click(screen.getByRole("link", { name: "Terminal" }));
    fireEvent.click(await screen.findByRole("button", { name: SAVE_AND_LEAVE_LABEL }));
    fireEvent.click(screen.getByRole("button", { name: "Poke appearance", hidden: true }));
    await act(async () => pending.resolve());
    await waitFor(() => expect(window.location.pathname).toBe(TERMINAL_PATH));
  });
});

describe("SettingsSaveProvider reset coordination", () => {
  it("settles navigation requested while a standalone reset is pending", async () => {
    window.history.replaceState({}, "", APPEARANCE_PATH);
    const pending = deferred();
    render(
      <SettingsSaveProvider>
        <DraftContributor id="appearance" onSave={vi.fn()} onDiscard={() => pending.promise} />
        <Link href={TERMINAL_PATH}>Terminal</Link>
      </SettingsSaveProvider>,
    );
    fireEvent.click(await screen.findByRole("button", { name: RESET_LABEL }));
    fireEvent.click(screen.getByRole("link", { name: "Terminal" }));
    expect(await screen.findByRole("alertdialog")).toBeTruthy();
    await act(async () => pending.resolve());
    await waitFor(() => expect(window.location.pathname).toBe(TERMINAL_PATH));
  });

  it("preserves a newer edit made during an asynchronous reset", async () => {
    const pending = deferred();
    render(
      <SettingsSaveProvider>
        <DraftContributor id="profile" onSave={vi.fn()} onDiscard={() => pending.promise} />
      </SettingsSaveProvider>,
    );
    fireEvent.click(await screen.findByRole("button", { name: RESET_LABEL }));
    fireEvent.click(screen.getByRole("button", { name: "Edit profile" }));
    await act(async () => pending.resolve());
    await waitFor(() => expect(screen.getByTestId(FLOATING_SAVE_TEST_ID)).toBeTruthy());
    expect(screen.getByRole("button", { name: SAVE_CHANGES_LABEL })).toBeTruthy();
  });
});

it("exposes dirty, invalid and failed contributors for tab recovery", async () => {
  render(
    <SettingsSaveProvider>
      <DraftContributor
        id="runtime"
        onSave={() => {
          throw new Error("failed");
        }}
      />
      <ContributorStatus />
    </SettingsSaveProvider>,
  );
  expect(screen.getByTestId(CONTRIBUTOR_STATUS_ID).textContent).toContain('"isDirty":true');
  fireEvent.click(screen.getByRole("button", { name: SAVE_CHANGES_LABEL }));
  await waitFor(() =>
    expect(screen.getByTestId(CONTRIBUTOR_STATUS_ID).textContent).toContain('"saveFailed":true'),
  );
  fireEvent.click(screen.getByRole("button", { name: RESET_LABEL }));
  await waitFor(() =>
    expect(screen.getByTestId(CONTRIBUTOR_STATUS_ID).textContent).toContain('"isDirty":false'),
  );
  fireEvent.click(screen.getByRole("button", { name: "Edit runtime" }));
  expect(screen.getByTestId(CONTRIBUTOR_STATUS_ID).textContent).toContain('"saveFailed":false');
});
