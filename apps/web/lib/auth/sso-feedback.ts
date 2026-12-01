export function ssoFeedbackKey(search: string) {
  const params = new URLSearchParams(search);
  const codes = params.getAll("sso_error");
  switch (codes.length === 1 ? codes[0] : undefined) {
    case "expired":
      return params.getAll("intent").join(",") === "link"
        ? "auth:ssoLinkSessionLost"
        : "auth:ssoExpired";
    case "not_allowed":
      return "auth:ssoNotAllowed";
    case "email_unverified":
      return "auth:ssoEmailUnverified";
    case "unavailable":
      return "auth:ssoUnavailable";
    case "isolated_recovery":
      return "auth:ssoIsolatedRecovery";
    default:
      return "auth:ssoFailed";
  }
}
