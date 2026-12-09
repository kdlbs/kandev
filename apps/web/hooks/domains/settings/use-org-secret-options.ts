"use client";

import { useEffect, useRef, useState } from "react";
import { useAppStore } from "@/components/state-provider";
import { listSecrets } from "@/lib/api/domains/secrets-api";
import type { SecretListItem } from "@/lib/types/http-secrets";

/** Org metadata belongs to the current authenticated identity, never the personal cache. */
export function useOrgSecretOptions(enabled: boolean) {
  const auth = useAppStore((state) => state.auth);
  const identity =
    auth?.mode === "enabled" && auth.authenticated && auth.user?.status === "active"
      ? JSON.stringify(auth)
      : "";
  const key = enabled ? identity : "";
  const currentKey = useRef(key);
  currentKey.current = key;
  const mutation = useRef(0);
  const [revision, setRevision] = useState(0);
  const [result, setResult] = useState({
    key: "",
    items: [] as SecretListItem[],
    loaded: false,
    failed: false,
  });
  useEffect(() => {
    if (!key) return;
    let current = true;
    const startedMutation = mutation.current;
    const controller = new AbortController();
    listSecrets({
      scope: "global",
      includeOrg: true,
      cache: "no-store",
      init: { signal: controller.signal },
    })
      .then((items) => {
        if (current && startedMutation === mutation.current)
          setResult({
            key,
            items: (items ?? []).filter((item) => item.owner_kind === "org"),
            loaded: true,
            failed: false,
          });
      })
      .catch(() => {
        if (current && startedMutation === mutation.current)
          setResult((value) => ({
            key,
            items: value.key === key ? value.items : [],
            loaded: true,
            failed: true,
          }));
      });
    return () => {
      current = false;
      controller.abort();
    };
  }, [key, revision]);
  return {
    items: key && result.key === key ? result.items : [],
    loaded: !key || (result.key === key && result.loaded),
    failed: Boolean(key && result.key === key && result.failed),
    setItems: (update: (items: SecretListItem[]) => SecretListItem[]) => {
      if (key !== currentKey.current) return;
      mutation.current += 1;
      setRevision((value) => value + 1);
      setResult((value) => ({
        key,
        items: update(value.key === key ? value.items : []),
        loaded: true,
        failed: false,
      }));
    },
  };
}
