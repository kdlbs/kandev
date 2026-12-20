import type { Page } from "@playwright/test";

export type ToastObservationState = {
  messages: string[];
  announcements: string[];
};

export type ToastObservation = {
  read: () => Promise<ToastObservationState>;
  dispose: () => Promise<void>;
};

const OBSERVATION_KEY = "__kandevToastObservation";

type BrowserToastObservation = {
  read: () => ToastObservationState;
  dispose: () => void;
};

/**
 * Records toast text and live-region announcements that appear or change after
 * this call. Installing the observer before accepting an action catches brief
 * toasts that would be gone by the time a final screenshot is inspected.
 */
export async function observeToasts(page: Page): Promise<ToastObservation> {
  await page.evaluate((key) => {
    const messages: string[] = [];
    const announcements: string[] = [];
    const seenMessages = new WeakMap<Element, string>();
    const seenAnnouncements = new WeakMap<Element, string>();
    const normalize = (value: string | null | undefined) =>
      (value ?? "").replace(/\s+/g, " ").trim();

    const recordMessages = (record: boolean) => {
      for (const element of document.querySelectorAll('[data-testid="toast-message"]')) {
        const text = normalize(element.textContent);
        if (!text) {
          seenMessages.delete(element);
          continue;
        }
        if (seenMessages.get(element) === text) continue;
        seenMessages.set(element, text);
        if (record) messages.push(text);
      }
    };

    const recordAnnouncements = (record: boolean) => {
      const announcers = document.querySelectorAll('[data-testid="toast-announcer"]');
      for (const element of announcers) {
        const text = normalize(element.textContent);
        if ((seenAnnouncements.get(element) ?? "") === text) continue;
        seenAnnouncements.set(element, text);
        if (record && text) announcements.push(text);
      }
    };

    const recordAll = (record: boolean) => {
      recordMessages(record);
      recordAnnouncements(record);
    };

    recordAll(false);
    const observer = new MutationObserver(() => recordAll(true));
    observer.observe(document.documentElement, {
      subtree: true,
      childList: true,
      characterData: true,
    });

    const host = window as unknown as Record<string, BrowserToastObservation | undefined>;
    host[key] = {
      read: () => {
        recordAll(true);
        return { messages: [...messages], announcements: [...announcements] };
      },
      dispose: () => {
        observer.disconnect();
        delete host[key];
      },
    };
  }, OBSERVATION_KEY);

  return {
    read: () =>
      page.evaluate((key) => {
        const observation = (
          window as unknown as Record<string, BrowserToastObservation | undefined>
        )[key];
        if (!observation) throw new Error("Toast observation is not active");
        return observation.read();
      }, OBSERVATION_KEY),
    dispose: () =>
      page.evaluate((key) => {
        const host = window as unknown as Record<string, BrowserToastObservation | undefined>;
        host[key]?.dispose();
      }, OBSERVATION_KEY),
  };
}
