import dynamic from "@/lib/routing/client-dynamic";

const loadDesktopLayout = () =>
  import("./dockview-desktop-layout").then((mod) => mod.DockviewDesktopLayout);

export let DockviewDesktopLayout = dynamic(loadDesktopLayout, { ssr: false });

// Only called before createRoot: a direct desktop entry need not commit a
// Suspense fallback and wait for React to reveal the already selected panel.
export async function prepareDesktopTaskLayout() {
  DockviewDesktopLayout = await loadDesktopLayout();
}
