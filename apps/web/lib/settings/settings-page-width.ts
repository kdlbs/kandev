export function settingsPageWidthClass(pathname: string): "max-w-4xl" | "max-w-7xl" {
  return pathname === "/settings/preferences/layouts" ? "max-w-7xl" : "max-w-4xl";
}
