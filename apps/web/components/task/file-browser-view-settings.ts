import { useMemo, type RefObject } from "react";
import { useShowIgnoredPreference } from "@/hooks/domains/settings/use-show-ignored-preference";
import { hasUnclassifiedNodes } from "./file-browser-ignored";
import { useFileBrowserTree } from "./file-browser-hooks";
import { useFileBrowserRootFocus } from "./use-file-browser-root-focus";

export function useFileBrowserViewSettings(
  treeState: ReturnType<typeof useFileBrowserTree>,
  containerRef: RefObject<HTMLDivElement | null>,
) {
  useFileBrowserRootFocus(containerRef, treeState.setExpandedPaths);
  const { showIgnored, saving, setShowIgnored } = useShowIgnoredPreference("filesPanelShowIgnored");
  const failed = useMemo(() => hasUnclassifiedNodes(treeState.tree), [treeState.tree]);
  return {
    showIgnored,
    saving,
    onShowIgnoredChange: (checked: boolean) => void setShowIgnored(checked),
    onRetry: failed
      ? () => treeState.refreshChanges([{ path: "", operation: "refresh" }])
      : undefined,
  };
}
