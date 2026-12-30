const GIB = 1024 ** 3;

/** The least unused space that makes a shrink worth suggesting. */
export const SHRINK_MIN_REUSABLE_BYTES = GIB;

/** The unused share of the file that must be reached, as a divisor: a quarter. */
const SHRINK_MIN_REUSABLE_FRACTION = 4;

/** Whether unused space passes both shrink limits. Unknown values never pass. */
export function shrinkLimitsMet(
  databaseBytes: number | null | undefined,
  reusableBytes: number | null | undefined,
): boolean {
  if (typeof databaseBytes !== "number" || typeof reusableBytes !== "number") return false;
  return (
    databaseBytes > 0 &&
    reusableBytes >= SHRINK_MIN_REUSABLE_BYTES &&
    reusableBytes * SHRINK_MIN_REUSABLE_FRACTION >= databaseBytes
  );
}
