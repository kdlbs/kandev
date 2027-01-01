import type { SettingsInvalidField, SettingsSaveContributor } from "./settings-save-provider";

const MAX_INVALID_FIELD_REVEAL_WAIT_MS = 1000;

export function isInvalidContributor(contributor: SettingsSaveContributor): boolean {
  return contributor.canSave === false || Boolean(contributor.invalidFields?.length);
}

export function sameInvalidFields(
  left: SettingsInvalidField[] | undefined,
  right: SettingsInvalidField[] | undefined,
): boolean {
  if (left === right) return true;
  if (!left || !right || left.length !== right.length) return false;
  return left.every(
    (field, index) =>
      field.elementId === right[index]?.elementId && field.message === right[index]?.message,
  );
}

export function revealInvalidContributor(contributor: SettingsSaveContributor): void {
  contributor.onInvalid?.();
  const firstField = contributor.invalidFields?.[0];
  if (!firstField) return;
  if (focusInvalidField(firstField.elementId)) return;

  const observer = new MutationObserver(() => {
    if (!focusInvalidField(firstField.elementId)) return;
    observer.disconnect();
    window.clearTimeout(timeout);
  });
  const timeout = window.setTimeout(() => observer.disconnect(), MAX_INVALID_FIELD_REVEAL_WAIT_MS);
  observer.observe(document.documentElement, { attributes: true, childList: true, subtree: true });
}

function focusInvalidField(elementId: string): boolean {
  const element = document.getElementById(elementId);
  if (!(element instanceof HTMLElement) || !isSettingsTargetVisible(element)) return false;
  element.focus();
  element.scrollIntoView?.({ block: "center", inline: "nearest" });
  return true;
}

function isSettingsTargetVisible(element: HTMLElement): boolean {
  if (
    !element.isConnected ||
    element.closest('[hidden], [aria-hidden="true"], details:not([open])')
  ) {
    return false;
  }
  for (let ancestor: HTMLElement | null = element; ancestor; ancestor = ancestor.parentElement) {
    const style = window.getComputedStyle(ancestor);
    if (style.display === "none" || style.visibility === "hidden") return false;
  }
  return true;
}

export function summarizeDirtyContributors(
  contributors: SettingsSaveContributor[],
  describeInvalidFields: (count: number) => string,
) {
  const invalidFieldCount = contributors.reduce(
    (count, contributor) => count + (contributor.invalidFields?.length ?? 0),
    0,
  );
  const firstInvalid = contributors.find(isInvalidContributor);
  const revealable = contributors.find(
    (contributor) => contributor.invalidFields?.length || contributor.onInvalid,
  );
  return {
    invalidReason: invalidFieldCount
      ? describeInvalidFields(invalidFieldCount)
      : firstInvalid?.invalidReason,
    hasInvalid: Boolean(firstInvalid),
    canRevealInvalid: Boolean(revealable),
    revealInvalid: () => {
      if (revealable) revealInvalidContributor(revealable);
    },
    statusMessage: contributors.find((contributor) => contributor.statusMessage)?.statusMessage,
  };
}
