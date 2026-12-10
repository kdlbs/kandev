"use client";

import { useMemo } from "react";
import { getInstalledPluginChangelog } from "@/lib/plugin-changelog";
import { usePlugins } from "./use-plugins";
import { usePluginUpdates } from "./use-plugin-updates";

export function usePluginChangelog() {
  const { items } = usePlugins();
  const { latestById } = usePluginUpdates();
  return useMemo(() => getInstalledPluginChangelog(items, latestById), [items, latestById]);
}
