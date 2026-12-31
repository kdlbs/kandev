"use client";

import { useEffect } from "react";
import { useWebSocketClient } from "@/lib/ws/connection";

export function useSystemMetricsSubscription(enabled: boolean, active = false) {
  const client = useWebSocketClient();

  useEffect(() => {
    if (!enabled || !client) return;
    return client.subscribeSystemMetrics();
  }, [client, enabled]);

  useEffect(() => {
    if (!enabled || !client || typeof client.setSystemMetricsActive !== "function") return;
    client.setSystemMetricsActive(active);
    return () => client.setSystemMetricsActive(false);
  }, [client, enabled, active]);
}
