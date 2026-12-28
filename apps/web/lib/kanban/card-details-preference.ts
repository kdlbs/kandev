export const KANBAN_CARD_DETAILS_STORAGE_KEY = "kandev.kanban.cardDetails.v1";
export const KANBAN_CARD_DETAILS_CHANGE_EVENT = "kandev.kanban.cardDetails.change";

let transientValue: boolean | null = null;

export function getKanbanCardDetailsPreference(): boolean {
  if (transientValue !== null) return transientValue;
  if (typeof window === "undefined") return true;
  try {
    return window.localStorage.getItem(KANBAN_CARD_DETAILS_STORAGE_KEY) !== "false";
  } catch {
    return true;
  }
}

export function setKanbanCardDetailsPreference(value: boolean): void {
  if (typeof window === "undefined") return;
  try {
    window.localStorage.setItem(KANBAN_CARD_DETAILS_STORAGE_KEY, String(value));
    transientValue =
      window.localStorage.getItem(KANBAN_CARD_DETAILS_STORAGE_KEY) === String(value) ? null : value;
  } catch {
    transientValue = value;
  }
  window.dispatchEvent(new Event(KANBAN_CARD_DETAILS_CHANGE_EVENT));
}

export function subscribeToKanbanCardDetailsPreference(onChange: () => void): () => void {
  window.addEventListener(KANBAN_CARD_DETAILS_CHANGE_EVENT, onChange);
  window.addEventListener("storage", onChange);
  return () => {
    window.removeEventListener(KANBAN_CARD_DETAILS_CHANGE_EVENT, onChange);
    window.removeEventListener("storage", onChange);
  };
}
