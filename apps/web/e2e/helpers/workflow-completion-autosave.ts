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

export async function replayDelayedCompletionAutosave({
  page,
  stepId,
  condition,
  readSignalRequired,
  reloadCondition,
  touch,
}: DelayedAutosaveJourney): Promise<void> {
  const delayed = await installDelayedWorkflowStepUpdate(page, stepId);
  try {
    await chooseCompletionPhrase(page, condition, "the turn ends", touch);
    await expect
      .poll(readSignalRequired, {
        timeout: 5_000,
        message: "initial workflow edit did not autosave",
      })
      .toBe(false);

    const collision = delayed.armNextPut();
    await chooseCompletionPhrase(page, condition, "the agent signals completion", touch);
    await collision.started;
    await collision.persisted;
    expect(await readSignalRequired()).toBe(true);
    await chooseCompletionPhrase(page, condition, "the turn ends", touch);
    delayed.releaseHeldResponse();
    await expect
      .poll(readSignalRequired, {
        timeout: 5_000,
        message: "revert during delayed workflow response was not saved",
      })
      .toBe(false);
    let current = await reloadCondition();
    await expect(current).toContainText("the turn ends");
    expect(await readSignalRequired()).toBe(false);

    await chooseCompletionPhrase(page, current, "the agent signals completion", touch);
    await expect
      .poll(readSignalRequired, {
        timeout: 5_000,
        message: "inverse workflow edit did not autosave",
      })
      .toBe(true);
    const inverse = delayed.armNextPut();
    await chooseCompletionPhrase(page, current, "the turn ends", touch);
    await inverse.started;
    await inverse.persisted;
    expect(await readSignalRequired()).toBe(false);
    await chooseCompletionPhrase(page, current, "the agent signals completion", touch);
    delayed.releaseHeldResponse();
    await expect
      .poll(readSignalRequired, {
        timeout: 5_000,
        message: "inverse revert during delayed workflow response was not saved",
      })
      .toBe(true);
    current = await reloadCondition();
    await expect(current).toContainText("the agent signals completion");
    expect(await readSignalRequired()).toBe(true);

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
