import { fireEvent, screen } from "@testing-library/react";

/** Opens the More actions menu of the recovery notice, where moved actions live. */
export function openRecoveryNoticeMenu() {
  fireEvent.pointerDown(screen.getByTestId("recovery-notice-more-actions"), { button: 0 });
}

/** Opens the menu and its Technical details, which are collapsed by default. */
export function openRecoveryTechnicalDetails() {
  openRecoveryNoticeMenu();
  fireEvent.click(screen.getByTestId("recovery-technical-details"));
}

/** A visible button is disabled by its property, and a menu item by its data attribute. */
export function isRecoveryActionDisabled(element: HTMLElement) {
  return (element as HTMLButtonElement).disabled || element.hasAttribute("data-disabled");
}
