import { expect, type Locator } from "@playwright/test";

export async function expectOversizedAttachmentWarning(dialog: Locator) {
  const prompt = dialog.getByTestId("task-description-input");
  await expect(prompt).toBeEditable();
  await prompt.evaluate((element) => {
    const image = new File([new Uint8Array(100 * 1024 * 1024 + 1)], "copied-image.png", {
      type: "image/png",
    });
    const clipboardData = new DataTransfer();
    clipboardData.items.add(image);
    const pasteEvent = new Event("paste", { bubbles: true, cancelable: true });
    Object.defineProperty(pasteEvent, "clipboardData", { value: clipboardData });
    element.dispatchEvent(pasteEvent);
  });

  const warning = dialog.getByTestId("task-attachment-error");
  await expect(warning).toBeInViewport();
  await expect(warning).toContainText("Attachment is too large");
  await expect(warning).toContainText(
    "copied-image.png is 100.0 MB. The maximum file size is 100.0 MB.",
  );
  const duplicateToast = dialog
    .page()
    .getByTestId("toast-message")
    .filter({ hasText: "Attachment is too large" });
  await expect(duplicateToast).toHaveCount(0);
  await expect(prompt).toBeEditable();
}
