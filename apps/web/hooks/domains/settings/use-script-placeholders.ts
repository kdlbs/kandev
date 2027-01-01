"use client";

import { useEffect, useState } from "react";
import { listScriptPlaceholders, type ScriptPlaceholder } from "@/lib/api/domains/settings-api";

export function useScriptPlaceholders() {
  const [placeholders, setPlaceholders] = useState<ScriptPlaceholder[]>([]);
  useEffect(() => {
    listScriptPlaceholders()
      .then((res) => setPlaceholders(res.placeholders ?? []))
      .catch(() => {});
  }, []);
  return placeholders;
}
