import { afterEach, beforeEach, describe, expect, it } from "vitest";
import {
  getKanbanCardDetailsPreference,
  KANBAN_CARD_DETAILS_STORAGE_KEY,
  setKanbanCardDetailsPreference,
} from "./card-details-preference";

const localStorageSetItem = window.localStorage.setItem;
const localStorageGetItem = window.localStorage.getItem;

beforeEach(() => {
  window.localStorage.clear();
  window.localStorage.setItem = localStorageSetItem;
  window.localStorage.getItem = localStorageGetItem;
  setKanbanCardDetailsPreference(true);
  window.localStorage.removeItem(KANBAN_CARD_DETAILS_STORAGE_KEY);
});

afterEach(() => {
  window.localStorage.setItem = localStorageSetItem;
  window.localStorage.getItem = localStorageGetItem;
  window.localStorage.clear();
  setKanbanCardDetailsPreference(true);
  window.localStorage.removeItem(KANBAN_CARD_DETAILS_STORAGE_KEY);
});

describe("Kanban card details preference", () => {
  it("defaults to enabled when missing or invalid", () => {
    expect(getKanbanCardDetailsPreference()).toBe(true);

    window.localStorage.setItem(KANBAN_CARD_DETAILS_STORAGE_KEY, "invalid");
    expect(getKanbanCardDetailsPreference()).toBe(true);
  });

  it("reads and persists the explicit preference in browser storage", () => {
    window.localStorage.setItem(KANBAN_CARD_DETAILS_STORAGE_KEY, "false");
    expect(getKanbanCardDetailsPreference()).toBe(false);

    setKanbanCardDetailsPreference(true);
    expect(getKanbanCardDetailsPreference()).toBe(true);
    expect(window.localStorage.getItem(KANBAN_CARD_DETAILS_STORAGE_KEY)).toBe("true");
  });

  it("keeps a display choice available in the current page when storage rejects writes", () => {
    window.localStorage.setItem = () => {
      throw new Error("storage unavailable");
    };

    setKanbanCardDetailsPreference(false);

    expect(getKanbanCardDetailsPreference()).toBe(false);
  });

  it("defaults to enabled when storage rejects reads", () => {
    window.localStorage.getItem = () => {
      throw new Error("storage unavailable");
    };

    expect(getKanbanCardDetailsPreference()).toBe(true);
  });
});
