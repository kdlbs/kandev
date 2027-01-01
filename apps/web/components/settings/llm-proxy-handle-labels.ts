import type { TFunction } from "i18next";
import type { LLMProxyRoute } from "@/lib/api/domains/llm-proxy-api";

/** Localized display label for a server-owned auth kind. Unknown kinds stay raw. */
export function llmProxyAuthKindLabel(t: TFunction, authKind: string): string {
  if (authKind === "authorization_bearer") return t("settings:llmProxyAuthKindBearer");
  if (authKind === "x_api_key") return t("settings:llmProxyAuthKindApiKey");
  if (authKind === "x_goog_api_key") return t("settings:llmProxyAuthKindGoogleApiKey");
  return authKind;
}

/** Counts UTF-8 bytes so client validation matches the server's byte limits. */
export function utf8ByteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

/** Picks the route's default auth kind, or its first allowed kind as a fallback. */
export function defaultLLMProxyAuthKind(route?: LLMProxyRoute): string {
  if (!route) return "";
  return route.allowed_auth_kinds.includes(route.default_auth_kind)
    ? route.default_auth_kind
    : (route.allowed_auth_kinds[0] ?? "");
}
