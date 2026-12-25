import { useState } from "react";

/** Keeps the last settled value while the preview reloads or fails. */
export function useSettled<T>(value: T, pending: boolean): T {
  const [settled, setSettled] = useState(value);
  if (!pending && value !== settled) {
    setSettled(value);
  }
  return pending ? settled : value;
}
