import { useOptionalAppStore } from "@/components/state-provider";

export function useMarkdownPreviewWidthClass() {
  const width = useOptionalAppStore((state) => state.userSettings.markdownPreviewWidth, "compact");
  if (width === "full") return "max-w-none";
  return width === "wide" ? "max-w-5xl" : "max-w-3xl";
}
