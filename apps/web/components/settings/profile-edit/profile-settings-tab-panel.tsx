"use client";

import { useEffect, useRef, type ReactNode } from "react";
import { SettingsTabsPanel } from "@/components/settings/settings-tabs";

export function ProfileSettingsTabPanel({
  value,
  children,
  onDirtyChange,
}: {
  value: string;
  children: ReactNode;
  onDirtyChange: (dirty: boolean) => void;
}) {
  const content = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const node = content.current;
    if (!node) return;
    const update = () => {
      onDirtyChange(node.querySelector('[data-settings-dirty="true"]') !== null);
    };
    update();
    const observer = new MutationObserver(update);
    observer.observe(node, { attributes: true, childList: true, subtree: true });
    return () => observer.disconnect();
  }, [onDirtyChange]);

  return (
    <SettingsTabsPanel value={value}>
      <div ref={content} className="min-w-0 space-y-8">
        {children}
      </div>
    </SettingsTabsPanel>
  );
}
