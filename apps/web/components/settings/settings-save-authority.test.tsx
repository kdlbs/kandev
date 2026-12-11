import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import {
  SettingsSaveProvider,
  useSettingsSaveContributor,
} from "@/components/settings/settings-save-provider";

const SAVE_CHANGES_LABEL = "Save changes";

afterEach(() => cleanup());

function DirtyDraft({
  id,
  canSave,
  save,
}: {
  id: string;
  canSave: boolean;
  save: () => Promise<void> | void;
}) {
  useSettingsSaveContributor({ id, revision: 1, isDirty: true, canSave, save, discard: () => {} });
  return null;
}

it("skips a queued save whose contributor lost authority during an earlier save", async () => {
  let releaseFirst: () => void = () => {};
  const firstSave = new Promise<void>((resolve) => {
    releaseFirst = resolve;
  });
  const laterSave = vi.fn();
  const tree = (laterCanSave: boolean) => (
    <SettingsSaveProvider>
      <DirtyDraft id="first" canSave save={() => firstSave} />
      <DirtyDraft id="later" canSave={laterCanSave} save={laterSave} />
    </SettingsSaveProvider>
  );
  const view = render(tree(true));
  fireEvent.click(await screen.findByRole("button", { name: SAVE_CHANGES_LABEL }));

  view.rerender(tree(false));
  await act(async () => releaseFirst());

  expect(laterSave).not.toHaveBeenCalled();
  expect(await screen.findByRole("button", { name: SAVE_CHANGES_LABEL })).toBeTruthy();
});
