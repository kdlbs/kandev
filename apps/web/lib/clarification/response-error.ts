export type ClarificationFailureCode = "session_resuming" | "session_recovery_required";

/** Each surface passes the generic message it shows for every other failure. */
export function clarificationResponseErrorTranslationKey(
  code: string | undefined,
  genericKey: string,
): string {
  switch (code) {
    case "session_resuming":
      return "task:clarificationSessionResuming";
    case "session_recovery_required":
      return "task:clarificationSessionRecoveryRequired";
    default:
      return genericKey;
  }
}
