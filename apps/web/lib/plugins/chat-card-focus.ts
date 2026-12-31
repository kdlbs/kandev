function focusNow(): void {
  const composer = document.querySelector<HTMLElement>('[data-testid="workspace-home-composer"]');
  const target = composer?.querySelector<HTMLElement>(
    "textarea, input, [contenteditable='true'], button",
  );
  (target ?? composer)?.focus();
}

/** Returns focus to the Home message box, including after the layout settles. */
export function focusHomeComposer(): void {
  focusNow();
  if (typeof requestAnimationFrame === "function") {
    requestAnimationFrame(focusNow);
  } else {
    setTimeout(focusNow, 0);
  }
}
