"use client";

import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { IconChevronDown, IconPlus, IconRefresh, IconSettings } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { cn } from "@/lib/utils";
import { settingsActionClassName } from "@/components/settings/settings-control";

/** The element id a sign-in surface returns focus to when its opener has left the row. */
export function agentExpandControlId(agentName: string): string {
  return `agent-expand-${agentName}`;
}

/**
 * The header's collapse toggle. Sized and styled like the row menu beside it
 * (`ghost` + `icon`, grey only on hover). The profiles body is a
 * `CollapsibleContent` driven by this button.
 */
export function AgentCollapseControl({
  agentName,
  displayName,
  isCollapsed,
  onToggle,
}: {
  agentName: string;
  displayName: string;
  isCollapsed: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Button
      id={agentExpandControlId(agentName)}
      type="button"
      variant="ghost"
      size="icon"
      // The ghost variant paints `aria-expanded:bg-muted`, which would give a
      // permanent grey while expanded. This button uses aria-expanded as a
      // disclosure state, so it stays transparent at rest.
      className="cursor-pointer active:scale-95 aria-expanded:bg-transparent hover:bg-muted!"
      onClick={onToggle}
      data-testid={`collapse-agent-${agentName}`}
      aria-expanded={!isCollapsed}
      aria-label={
        isCollapsed
          ? t("agents:expandAgentProfiles", { name: displayName })
          : t("agents:collapseAgentProfiles", { name: displayName })
      }
    >
      <IconChevronDown
        className={`size-4 transition-transform ${isCollapsed ? "" : "rotate-180"}`}
      />
    </Button>
  );
}

/**
 * The saved profile count beside the agent name. It gives way before the name:
 * at 320px always, and at common phone widths when the row holds more content.
 */
export function ProfileCountLabel({
  agentName,
  count,
  yieldsWhenNarrow = false,
}: {
  agentName: string;
  count: number;
  yieldsWhenNarrow?: boolean;
}) {
  const { t } = useTranslation();
  const label = count === 0 ? t("agents:noProfilesYetShort") : t("agents:profileCount", { count });
  return (
    <span
      className={cn(
        "shrink-0 whitespace-nowrap text-sm text-muted-foreground",
        yieldsWhenNarrow ? "@max-sm:hidden" : "@max-xs:hidden",
      )}
      data-testid={`profile-count-${agentName}`}
    >
      {label}
    </span>
  );
}

/**
 * The quiet last line of an agent's profile list: "New profile" once the agent
 * has profiles, "Setup Profile" otherwise (create mode when a saved record
 * exists so the first profile is drafted). Disabled for native Codex when the
 * feature is off.
 */
export function AgentProfileAddLine({
  agentName,
  configured,
  hasAgentRecord,
  agentHref,
  disabled,
}: {
  agentName: string;
  configured: boolean;
  hasAgentRecord: boolean;
  agentHref: string;
  disabled: boolean;
}) {
  const { t } = useTranslation();
  const lineClassName =
    "flex min-h-9 w-full items-center gap-2 pl-9 pr-3 text-sm text-muted-foreground hover:text-foreground max-md:min-h-[44px] [@media(pointer:coarse)]:min-h-[44px]";
  if (disabled) {
    return (
      <Button
        type="button"
        variant="ghost"
        disabled
        title={t("agents:nativeCodexUnavailable")}
        className={`${lineClassName} h-auto justify-start rounded-none font-normal`}
        data-testid={`profile-unavailable-${agentName}`}
      >
        {t("agents:nativeCodexUnavailableShort")}
      </Button>
    );
  }
  if (configured) {
    return (
      <Link
        href={`${agentHref}?mode=create`}
        className={`${lineClassName} cursor-pointer`}
        data-testid={`new-profile-${agentName}`}
      >
        <IconPlus className="size-4" aria-hidden="true" />
        {t("agents:newProfile")}
      </Link>
    );
  }
  // Keep the setup action for agents without a usable profile. A saved record
  // needs create mode so its first profile is drafted.
  return (
    <Link
      href={hasAgentRecord ? `${agentHref}?mode=create` : agentHref}
      className={`${lineClassName} cursor-pointer`}
      data-testid={`setup-profile-${agentName}`}
    >
      <IconSettings className="size-4" aria-hidden="true" />
      {t("agents:setupProfile")}
    </Link>
  );
}

export function OpenCodeReinstallAction({ agentName, href }: { agentName: string; href: string }) {
  const { t } = useTranslation();
  return (
    <Button asChild variant="outline" className={settingsActionClassName("cursor-pointer")}>
      <Link href={href} data-testid={`reinstall-${agentName}`}>
        <IconRefresh className="mr-2 h-4 w-4" />
        {t("agents:reinstallOpenCode")}
      </Link>
    </Button>
  );
}
