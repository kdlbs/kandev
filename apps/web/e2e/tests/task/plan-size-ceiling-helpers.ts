/** Expected English KB label for the byte counts in the plan size ceiling tests. */
export function planSizeLabel(bytes: number): string {
  return `${(bytes / 1024).toFixed(1)} KB`;
}
