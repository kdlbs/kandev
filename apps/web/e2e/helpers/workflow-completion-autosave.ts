import { expect, type Locator, type Page, type Route } from "@playwright/test";

type Deferred = {
  promise: Promise<void>;
  resolve: () => void;
};

function deferred(): Deferred {
  let resolve!: () => void;
  const promise = new Promise<void>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

export async function installDelayedWorkflowStepUpdate(page: Page, stepId: string) {
  const routePattern = `**/api/v1/workflow/steps/${stepId}`;
  let holdNextPut = false;
  let started: Deferred | null = null;
  let persisted: Deferred | null = null;
  let releaseResponse: (() => void) | null = null;

  const handler = async (route: Route) => {
    if (route.request().method() !== "PUT") {
      await route.continue();
      return;
    }
    if (!holdNextPut) {
      await route.continue();
      return;
    }
    holdNextPut = false;
    started?.resolve();
    const response = await route.fetch();
    persisted?.resolve();
    await new Promise<void>((resolve) => {
      releaseResponse = resolve;
    });
    await route.fulfill({ response });
  };
  await page.route(routePattern, handler);

  return {
    armNextPut() {
      holdNextPut = true;
      started = deferred();
      persisted = deferred();
      return { started: started.promise, persisted: persisted.promise };
    },
    releaseHeldResponse() {
      releaseResponse?.();
      releaseResponse = null;
    },
    async dispose() {
      await page.unroute(routePattern, handler);
    },
  };
}

export async function chooseCompletionPhrase(
  page: Page,
  condition: Locator,
  optionName: "the turn ends" | "the agent signals completion",
  touch: boolean,
) {
  await condition.scrollIntoViewIfNeeded();
  await expect(condition).toBeVisible();
  await expect(condition).toBeEnabled();
  if (touch) {
    const drawer = page.getByRole("dialog", { name: "Completion rule" });
    await condition.tap();
    await expect(drawer).toBeVisible();
    await drawer.getByRole("menuitemradio", { name: optionName, exact: true }).tap();
    await expect(drawer).not.toBeVisible();
  } else {
    await condition.click();
    const option = page.getByRole("menuitemradio", { name: optionName, exact: true });
    await expect(option).toBeVisible();
    await option.click();
  }
  await expect(condition).toContainText(optionName);
}

type DelayedAutosaveJourney = {
  page: Page;
  stepId: string;
  condition: Locator;
  readSignalRequired: () => Promise<boolean | undefined>;
  reloadCondition: () => Promise<Locator>;
  touch: boolean;
};

function hasBeforeUnloadGuard(page: Page) {
  return page.evaluate(
    () => !window.dispatchEvent(new Event("beforeunload", { cancelable: true })),
  );
}

async function assertNavigationGuarded(page: Page, touch: boolean) {
  expect(await hasBeforeUnloadGuard(page)).toBe(true);
  const repositoriesTab = page
    .getByTestId("workspace-settings-tabs")
    .getByRole("link", { name: "Repositories", exact: true });
  if (touch) await repositoriesTab.tap();
  else await repositoriesTab.click();
  const dialog = page.getByRole("alertdialog", { name: "Save changes before leaving?" });
  await expect(dialog).toBeVisible();
  const continueEditing = dialog.getByRole("button", { name: "Continue editing" });
  if (touch) await continueEditing.tap();
  else await continueEditing.click();
  await expect(dialog).not.toBeVisible();
  await expect(page).toHaveURL(/\/workflows$/);
}

type HeldReversion = DelayedAutosaveJourney & {
  delayed: Awaited<ReturnType<typeof installDelayedWorkflowStepUpdate>>;
  fromOption: "the turn ends" | "the agent signals completion";
  toOption: "the turn ends" | "the agent signals completion";
  fromValue: boolean;
  toValue: boolean;
  checkNavigation: boolean;
};

async function verifyHeldReversion({
  page,
  delayed,
  condition,
  touch,
  fromOption,
  toOption,
  fromValue,
  toValue,
  readSignalRequired,
  reloadCondition,
  checkNavigation,
}: HeldReversion): Promise<Locator> {
  const held = delayed.armNextPut();
  await chooseCompletionPhrase(page, condition, toOption, touch);
  await held.started;
  await held.persisted;
  expect(await readSignalRequired()).toBe(toValue);
  await chooseCompletionPhrase(page, condition, fromOption, touch);
  expect(await readSignalRequired()).toBe(toValue);
  if (checkNavigation) await assertNavigationGuarded(page, touch);
  delayed.releaseHeldResponse();
  await expect
    .poll(readSignalRequired, {
      timeout: 5_000,
      message: "revert during delayed workflow response was not saved",
    })
    .toBe(fromValue);
  const current = await reloadCondition();
  await expect(current).toContainText(fromOption);
  expect(await readSignalRequired()).toBe(fromValue);
  return current;
}

async function chooseAcknowledged({
  page,
  condition,
  option,
  value,
  touch,
  readSignalRequired,
}: {
  page: Page;
  condition: Locator;
  option: "the turn ends" | "the agent signals completion";
  value: boolean;
  touch: boolean;
  readSignalRequired: () => Promise<boolean | undefined>;
}) {
  await chooseCompletionPhrase(page, condition, option, touch);
  await expect
    .poll(readSignalRequired, { timeout: 5_000, message: "workflow edit did not autosave" })
    .toBe(value);
}

export async function replayDelayedCompletionAutosave(
  journey: DelayedAutosaveJourney,
): Promise<void> {
  const { page, stepId, condition, readSignalRequired, touch } = journey;
  const reloadCondition = async () => {
    // The database can reflect a write before the editor receives its response.
    await expect
      .poll(() => hasBeforeUnloadGuard(page), {
        message: "workflow editor has not acknowledged the save",
      })
      .toBe(false);
    return journey.reloadCondition();
  };
  const delayed = await installDelayedWorkflowStepUpdate(page, stepId);
  try {
    let current = await verifyHeldReversion({
      ...journey,
      reloadCondition,
      delayed,
      condition,
      fromOption: "the agent signals completion",
      toOption: "the turn ends",
      fromValue: true,
      toValue: false,
      checkNavigation: true,
    });
    await chooseAcknowledged({
      page,
      condition: current,
      option: "the turn ends",
      value: false,
      touch,
      readSignalRequired,
    });
    current = await reloadCondition();
    current = await verifyHeldReversion({
      ...journey,
      reloadCondition,
      delayed,
      condition: current,
      fromOption: "the turn ends",
      toOption: "the agent signals completion",
      fromValue: false,
      toValue: true,
      checkNavigation: true,
    });
    await chooseAcknowledged({
      page,
      condition: current,
      option: "the agent signals completion",
      value: true,
      touch,
      readSignalRequired,
    });
    current = await verifyHeldReversion({
      ...journey,
      reloadCondition,
      delayed,
      condition: current,
      fromOption: "the agent signals completion",
      toOption: "the turn ends",
      fromValue: true,
      toValue: false,
      checkNavigation: false,
    });
    await chooseCompletionPhrase(page, current, "the turn ends", touch);
    await expect
      .poll(readSignalRequired, {
        timeout: 5_000,
        message: "final workflow edit did not autosave",
      })
      .toBe(false);
    current = await reloadCondition();
    await expect(current).toContainText("the turn ends");
    expect(await readSignalRequired()).toBe(false);
  } finally {
    delayed.releaseHeldResponse();
    await delayed.dispose();
  }
}
