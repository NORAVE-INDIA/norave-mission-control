"use client";

import { useCallback, useEffect, useRef, useState } from "react";

/**
 * Shows a change at once and saves it after a short pause, so a run of small moves (a focus point, a stepper) is one
 * save. The saved value shows again once the last save is answered. Leaving the page saves what is still waiting.
 * Returns the value on screen and how to change it; `wait` 0 saves straight away.
 */
export function useLateSave<T>(saved: T, save: (value: T, done: () => void) => void): [T, (next: T, wait?: number) => void] {
  const [local, setLocal] = useState<{ value: T } | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const waiting = useRef<{ value: T } | null>(null);
  const latest = useRef(0);
  const saveRef = useRef(save);
  useEffect(() => {
    saveRef.current = save;
  });
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
      if (waiting.current) saveRef.current(waiting.current.value, () => undefined);
    },
    [],
  );

  const change = useCallback((next: T, wait = 400) => {
    const mine = ++latest.current;
    setLocal({ value: next });
    waiting.current = { value: next };
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(() => {
      waiting.current = null;
      saveRef.current(next, () => {
        if (latest.current === mine) setLocal(null);
      });
    }, wait);
  }, []);
  return [local ? local.value : saved, change];
}
