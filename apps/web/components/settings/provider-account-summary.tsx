"use client";

import { useTranslation } from "react-i18next";
import { Badge } from "@kandev/ui/badge";
import type {
  BillingTier,
  ProviderAccountLimit,
  TierLimits,
} from "@/lib/api/domains/provider-limits-api";

const TIER_LABELS: Record<BillingTier, string> = {
  free: "agents:providerTierFree",
  subscription: "agents:providerTierSubscription",
  paid: "agents:providerTierPaid",
};

/**
 * Read-only view of one provider account: the tier of each profile on it, and
 * for each tier in use the effective limits routing applies with the usage
 * counted against them. Limits are edited through the provider limits API.
 */
export function ProviderAccountSummary({ account }: { account: ProviderAccountLimit }) {
  const { t } = useTranslation();
  const tiers = usedTiers(account);
  return (
    <div
      className="grid gap-2 rounded-md bg-muted/40 p-2"
      data-testid={`provider-account-${account.account_id}`}
    >
      <div className="flex flex-wrap items-center gap-2 text-sm">
        <span className="font-medium">{accountTitle(account, t)}</span>
        {account.profiles.map((profile) => (
          <Badge key={profile.id} variant="outline">
            {profile.name || t("agents:providerLimitsUnnamedProfile")} ·{" "}
            {t(TIER_LABELS[profile.tier])}
          </Badge>
        ))}
      </div>
      {tiers.map((tier) => (
        <TierSummary key={tier} account={account} tier={tier} />
      ))}
    </div>
  );
}

/**
 * A profile-scoped account has no provider account; its key holds an internal
 * profile id, so it is titled by the profile's name instead.
 */
function accountTitle(account: ProviderAccountLimit, t: (key: string) => string): string {
  if (account.account_kind !== "profile") return account.account_id;
  const name = account.profiles.find((profile) => profile.name.trim() !== "")?.name;
  return name ?? t("agents:providerLimitsUnnamedProfile");
}

function usedTiers(account: ProviderAccountLimit): BillingTier[] {
  const used = new Set(account.profiles.map((profile) => profile.tier));
  return (["free", "subscription", "paid"] as BillingTier[]).filter((tier) => used.has(tier));
}

function TierSummary({ account, tier }: { account: ProviderAccountLimit; tier: BillingTier }) {
  const { t } = useTranslation();
  const entry = account.tiers[tier];
  if (!entry) return null;
  const effective = entry.effective ?? {};
  const usage = entry.usage ?? {};
  return (
    <div
      className="grid gap-1 text-xs"
      data-testid={`provider-account-${account.account_id}-${tier}`}
    >
      <span className="font-medium">
        {t(TIER_LABELS[tier])} · {t("agents:providerTierEffective")}
      </span>
      <div className="grid gap-x-3 gap-y-1 sm:grid-cols-3">
        <LimitValue
          label={t("agents:providerTierConcurrency")}
          value={effective.max_concurrent_turns}
        />
        <LimitValue label={t("agents:providerTierMinute")} value={effective.requests_per_minute} />
        <LimitValue label={t("agents:providerTierDaily")} value={effective.requests_per_day} />
      </div>
      <span className="text-muted-foreground">
        {t("agents:providerTierCurrent", {
          turns: usage.active_turns ?? 0,
          minute: usage.requests_minute ?? 0,
          day: usage.requests_day ?? 0,
        })}
      </span>
      <ScopeSummary limits={effective} usage={usage.scopes} />
    </div>
  );
}

function LimitValue({ label, value }: { label: string; value: number | undefined }) {
  const { t } = useTranslation();
  return (
    <span>
      <span className="text-muted-foreground">{label}: </span>
      {value === undefined ? t("agents:providerTierUnknown") : value}
    </span>
  );
}

function ScopeSummary({
  limits,
  usage,
}: {
  limits: TierLimits;
  usage: Record<string, number> | undefined;
}) {
  const { t } = useTranslation();
  const scopes = limits.scopes ?? [];
  if (scopes.length === 0) return null;
  return (
    <ul className="grid gap-0.5">
      {scopes.map((scope) => (
        <li key={scope.id} className="text-muted-foreground">
          {(scope.models ?? []).join(", ")}: {usage?.[scope.id] ?? 0} /{" "}
          {scope.requests_per_day === undefined
            ? t("agents:providerTierUnknown")
            : scope.requests_per_day}
        </li>
      ))}
    </ul>
  );
}
