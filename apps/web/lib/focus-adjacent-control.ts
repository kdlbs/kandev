const FOCUSABLE_SELECTOR = [
  "a[href]",
  "button:not([disabled])",
  "input:not([disabled]):not([type='hidden'])",
  "select:not([disabled])",
  "textarea:not([disabled])",
  "[tabindex]:not([tabindex='-1'])",
  "[role='combobox']:not([aria-disabled='true'])",
].join(",");

type VisibilityElement = HTMLElement & {
  checkVisibility?: (options?: { checkVisibilityCSS?: boolean }) => boolean;
};

function isUsableFocusTarget(target: HTMLElement): boolean {
  if (!target.isConnected) return false;
  if (target.hasAttribute("disabled") || target.getAttribute("aria-hidden") === "true") {
    return false;
  }
  if (target.closest("[hidden],[aria-hidden='true']")) return false;
  const element = target as VisibilityElement;
  if (typeof element.checkVisibility === "function") {
    return element.checkVisibility({ checkVisibilityCSS: true });
  }
  return true;
}

function findFocusable(root: Element): HTMLElement | null {
  if (root instanceof HTMLElement && root.matches(FOCUSABLE_SELECTOR)) {
    return isUsableFocusTarget(root) ? root : null;
  }
  for (const candidate of root.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)) {
    if (isUsableFocusTarget(candidate)) return candidate;
  }
  return null;
}

/**
 * Finds the nearest stable control beside a picker before it unmounts, so a
 * clear that removes the picker can return keyboard focus to a usable neighbor.
 */
export function findAdjacentFocusable(source: Element | null): HTMLElement | null {
  if (!source) return null;
  let node: Element | null = source;
  while (node && node !== document.body) {
    for (let sibling = node.nextElementSibling; sibling; sibling = sibling.nextElementSibling) {
      const target = findFocusable(sibling);
      if (target) return target;
    }
    for (
      let sibling = node.previousElementSibling;
      sibling;
      sibling = sibling.previousElementSibling
    ) {
      const target = findFocusable(sibling);
      if (target) return target;
    }
    node = node.parentElement;
  }
  return null;
}
