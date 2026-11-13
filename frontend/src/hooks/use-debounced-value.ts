"use client";

import { useEffect, useState } from "react";

/** The value, but only after it has stopped changing for `delay` ms. For live previews that call the server. */
export function useDebouncedValue<T>(value: T, delay = 400): T {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(t);
  }, [value, delay]);
  return settled;
}
