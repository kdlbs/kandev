import { expect } from "../../fixtures/test-base";
import type { Page } from "@playwright/test";

export type RecoveryObservation = {
  phase: string;
  targetSessionId: string;
  capturedAt: number;
  items: Array<{ testId: string | null; text: string; history: string | null }>;
};

const OBSERVATIONS_KEY = "workflow-agent-start-observations";
const TRACKED_SELECTORS = [
  '[data-testid="remote-continuity-summary"]',
  '[data-testid="remote-continuity-warning"]',
  '[data-testid="remote-continuity-details"]',
  '[data-testid="remote-continuity-resume"]',
  '[data-testid="remote-continuity-start-fresh"]',
  '[data-testid="session-recovery-card"]',
  '[data-testid="recovery-resume-button"]',
];

export async function installRecoveryObservation(page: Page) {
  await page.addInitScript(
    ({ storageKey, selectors }) => {
      const observationWindow = window as Window & {
        __KANDEV_REMOTE_OBSERVE__?: (sessionId: string, phase: string) => void;
      };
      const phaseKey = `${storageKey}-phase`;
      const targetKey = `${storageKey}-target`;
      const lastKey = `${storageKey}-last`;
      const observe = (targetSessionId: string, phase: string, force = false) => {
        sessionStorage.setItem(targetKey, targetSessionId);
        sessionStorage.setItem(phaseKey, phase);
        const chat = Array.from(
          document.querySelectorAll<HTMLElement>('[data-testid="session-chat"][data-session-id]'),
        ).find((element) => element.dataset.sessionId === targetSessionId);
        const items = chat
          ? Array.from(chat.querySelectorAll<HTMLElement>(selectors.join(","))).map((element) => ({
              testId: element.dataset.testid ?? null,
              text: element.textContent?.trim() ?? "",
              history:
                element.dataset.testid === "remote-continuity-summary"
                  ? element.getAttribute("data-history")
                  : null,
            }))
          : [];
        const signature = JSON.stringify({ targetSessionId, phase, items });
        if (!force && sessionStorage.getItem(lastKey) === signature) return;
        sessionStorage.setItem(lastKey, signature);
        const entries = JSON.parse(
          sessionStorage.getItem(storageKey) ?? "[]",
        ) as RecoveryObservation[];
        entries.push({ phase, targetSessionId, capturedAt: Date.now(), items });
        sessionStorage.setItem(storageKey, JSON.stringify(entries));
      };
      observationWindow.__KANDEV_REMOTE_OBSERVE__ = (targetSessionId, phase) =>
        observe(targetSessionId, phase, true);
      const observer = new MutationObserver(() => {
        const target = sessionStorage.getItem(targetKey);
        const phase = sessionStorage.getItem(phaseKey);
        if (target && phase) observe(target, phase);
      });
      observer.observe(document, {
        attributes: true,
        characterData: true,
        childList: true,
        subtree: true,
      });
      const target = sessionStorage.getItem(targetKey);
      const phase = sessionStorage.getItem(phaseKey);
      if (target && phase) observe(target, phase, true);
    },
    { storageKey: OBSERVATIONS_KEY, selectors: TRACKED_SELECTORS },
  );
}

export async function markRecoveryObservation(page: Page, targetSessionId: string, phase: string) {
  await page.evaluate(
    ({ target, nextPhase }) => {
      const observationWindow = window as Window & {
        __KANDEV_REMOTE_OBSERVE__?: (sessionId: string, phase: string) => void;
      };
      observationWindow.__KANDEV_REMOTE_OBSERVE__?.(target, nextPhase);
    },
    { target: targetSessionId, nextPhase: phase },
  );
}

export async function readRecoveryObservations(page: Page): Promise<RecoveryObservation[]> {
  return page.evaluate(() => {
    return JSON.parse(
      sessionStorage.getItem("workflow-agent-start-observations") ?? "[]",
    ) as RecoveryObservation[];
  });
}

export function assertNoTransientRecoveryAdvice(
  observations: RecoveryObservation[],
  sessionId: string,
) {
  const startupPhases = new Set([
    "during-startup",
    "startup-after-tab-switch",
    "startup-after-reload",
    "startup-after-reload-summary",
    "attached-pending-summary",
  ]);
  const sessionObservations = observations.filter(
    (observation) =>
      observation.targetSessionId === sessionId && startupPhases.has(observation.phase),
  );
  expect(sessionObservations.map((observation) => observation.phase)).toEqual(
    expect.arrayContaining([...startupPhases]),
  );
  for (const observation of sessionObservations) {
    expect(observation.items).toEqual(
      expect.not.arrayContaining([
        expect.objectContaining({ testId: "remote-continuity-warning" }),
        expect.objectContaining({ testId: "remote-continuity-details" }),
        expect.objectContaining({ testId: "remote-continuity-resume" }),
        expect.objectContaining({ testId: "remote-continuity-start-fresh" }),
        expect.objectContaining({ testId: "recovery-resume-button" }),
        expect.objectContaining({ testId: "remote-continuity-summary", history: "unverified" }),
      ]),
    );
    const recoveryCard = observation.items.find(
      (item) => item.testId === "session-recovery-card",
    );
    expect(recoveryCard?.text ?? "").not.toContain("Resuming session");
  }
}
