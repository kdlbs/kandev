export function cardReadsTasks(data?: string): boolean {
  return data?.split(/\s+/).includes("tasks") ?? false;
}
