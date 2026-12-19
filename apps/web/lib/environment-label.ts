export function formatEnvironmentLabel(
  executorName: string | null | undefined,
  profileName: string | null | undefined,
): string {
  const executor = executorName?.trim() ?? "";
  if (!executor) return "";
  const profile = profileName?.trim() ?? "";
  return profile && profile !== executor ? `${executor} · ${profile}` : executor;
}
