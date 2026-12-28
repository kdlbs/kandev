"use client";
import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { ComboboxOption } from "@/components/combobox";
import { listSSHIdentities } from "@/lib/api/domains/ssh-api";
import type { SSHIdentity } from "@/lib/types/http-ssh";

// i18n-exempt: internal sentinel for manual path entry, never rendered.
export const CUSTOM_SSH_PATH = "__custom_path__";
type DiscoveryState =
  | { status: "loading" }
  | { status: "ready"; identities: SSHIdentity[] }
  | { status: "unavailable" };

export function useSSHIdentityFiles(absolutePaths = false) {
  const { t } = useTranslation();
  const [discovery, setDiscovery] = useState<DiscoveryState>({ status: "loading" });

  useEffect(() => {
    let active = true;
    listSSHIdentities()
      .then((response) => {
        if (!active) return;
        setDiscovery(
          response.identities.length > 0
            ? { status: "ready", identities: response.identities }
            : { status: "unavailable" },
        );
      })
      .catch(() => {
        if (active) setDiscovery({ status: "unavailable" });
      });
    return () => {
      active = false;
    };
  }, []);

  const identities = discovery.status === "ready" ? discovery.identities : [];

  const options = useMemo<ComboboxOption[]>(() => {
    const rows: ComboboxOption[] = identities.map((identity) => ({
      value: absolutePaths ? identity.path : identity.display_path,
      label: identity.display_path,
      keywords: [identity.display_path, identity.key_type ?? ""],
      description: identity.encrypted
        ? t("executors:sshIdentityEncrypted")
        : (identity.key_type ?? undefined),
      disabled: identity.encrypted,
      disabledReason: identity.encrypted ? t("executors:sshIdentityEncryptedReason") : undefined,
    }));
    rows.push({ value: CUSTOM_SSH_PATH, label: t("executors:sshIdentityCustomPath") });
    return rows;
  }, [identities, t, absolutePaths]);

  return { discovery, identities, options };
}
