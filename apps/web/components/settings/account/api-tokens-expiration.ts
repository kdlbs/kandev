"use client";

import { useState } from "react";
import type { TFunction } from "i18next";
import { formatDateTime } from "@/lib/i18n/formats";

export type TokenExpirationChoice = "7" | "30" | "90" | "custom" | "none";

export type TokenTypeForExpiration = "personal_access" | "external_agent";

export const MAX_CUSTOM_EXPIRATION_DAYS = 365;
export const HOURS_PER_DAY = 24;
export const MS_PER_HOUR = 60 * 60 * 1000;

export function defaultTokenExpiration(tokenType: TokenTypeForExpiration): TokenExpirationChoice {
  return tokenType === "external_agent" ? "30" : "none";
}

export function useTokenTypeAndExpiration() {
  const [tokenType, setTokenTypeState] = useState<TokenTypeForExpiration>("personal_access");
  const [expiration, setExpiration] = useState<TokenExpirationChoice>(
    defaultTokenExpiration("personal_access"),
  );
  const [customDays, setCustomDays] = useState("");
  const reset = () => {
    setTokenTypeState("personal_access");
    setExpiration(defaultTokenExpiration("personal_access"));
    setCustomDays("");
  };
  const setTokenType = (value: TokenTypeForExpiration) => {
    setTokenTypeState(value);
    setExpiration(defaultTokenExpiration(value));
    setCustomDays("");
  };
  return {
    tokenType,
    setTokenType,
    expiration,
    setExpiration,
    customDays,
    setCustomDays,
    reset,
  };
}

export function parseCustomExpirationDays(raw: string): number | null {
  if (!/^\d+$/.test(raw)) return null;
  const days = Number(raw);
  return days >= 1 && days <= MAX_CUSTOM_EXPIRATION_DAYS ? days : null;
}

export type ResolvedTokenExpiration =
  | { valid: true; days: number | null }
  | { valid: false; days: null };

export function resolveTokenExpiration(
  choice: TokenExpirationChoice,
  customDays: string,
): ResolvedTokenExpiration {
  if (choice === "none") return { valid: true, days: null };
  if (choice === "custom") {
    const days = parseCustomExpirationDays(customDays);
    return days === null ? { valid: false, days: null } : { valid: true, days };
  }
  return { valid: true, days: Number(choice) };
}

export function expirationTtlHours(days: number | null): number | null {
  return days === null ? null : days * HOURS_PER_DAY;
}

export function estimatedExpiration(days: number, now: number = Date.now()): Date {
  return new Date(now + days * HOURS_PER_DAY * MS_PER_HOUR);
}

export function formatTokenExpiration(expiresAt: string | null | undefined, t: TFunction): string {
  return expiresAt
    ? `${t("account:expires")} ${formatDateTime(expiresAt)}`
    : t("account:expirationNone");
}
