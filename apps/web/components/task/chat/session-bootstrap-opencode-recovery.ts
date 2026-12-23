import type { TFunction } from "i18next";

const openCodeCredentialReasonKeys: Record<string, string> = {
  opencode_credential_inspection_failed: "task:sessionOpenCodeCredentialInspectionFailed",
  opencode_credential_store_unresolved: "task:sessionOpenCodeCredentialStoreUnresolved",
};

export function openCodeCredentialReasonKey(reason?: string): string | undefined {
  return reason ? openCodeCredentialReasonKeys[reason] : undefined;
}

export function openCodeCredentialDetailMessage(
  reason: string | undefined,
  detail: string | undefined,
  translate: TFunction,
): string | undefined {
  // Store-path failures use the localized guidance even when legacy/raw detail
  // is present. Other inspection failures retain the backend's bounded,
  // stage-specific safe detail (capability, export, import, lock, or runtime)
  // and fall back to the localized generic copy when detail is absent.
  if (reason === "opencode_credential_store_unresolved") {
    const key = openCodeCredentialReasonKey(reason);
    return key ? translate(key) : detail || undefined;
  }
  if (detail) return detail;
  const key = openCodeCredentialReasonKey(reason);
  return key ? translate(key) : undefined;
}
