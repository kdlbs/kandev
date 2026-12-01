import { useEffect, useState } from "react";
import { listSsoProviders, type SsoProviderPolicy } from "@/lib/api/domains/auth-api";
import { listOrgs } from "@/lib/api/domains/org-api";
import type { Org } from "@/lib/types/org";

type SettingsLoad =
  | { providers: SsoProviderPolicy[]; organizationTargets?: Org[] }
  | "error"
  | null;

export function ssoProviderKey(policy: SsoProviderPolicy) {
  return `${policy.plugin_id}/${policy.provider_id}`;
}

export function useSsoProviderSettings(multiTenancy: boolean) {
  const [result, setResult] = useState<SettingsLoad>(null);
  const [reload, setReload] = useState(0);
  useEffect(() => {
    const request = new AbortController();
    const orgs = multiTenancy
      ? listOrgs({ init: { signal: request.signal } }).then(({ orgs }) =>
          orgs.filter((org) => org.status === "active"),
        )
      : undefined;
    void Promise.all([listSsoProviders(request.signal), orgs]).then(
      ([providers, organizationTargets]) => {
        if (!request.signal.aborted) setResult({ providers, organizationTargets });
      },
      () => {
        if (!request.signal.aborted) setResult("error");
      },
    );
    return () => request.abort();
  }, [multiTenancy, reload]);

  function update(policy: SsoProviderPolicy) {
    const key = ssoProviderKey(policy);
    setResult((previous) => {
      if (!previous || previous === "error") return previous;
      return {
        ...previous,
        providers: previous.providers.map((item) => (ssoProviderKey(item) === key ? policy : item)),
      };
    });
  }

  function retry() {
    setResult(null);
    setReload((attempt) => attempt + 1);
  }

  return { result, update, retry };
}
