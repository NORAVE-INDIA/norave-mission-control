"use client";

import { useEffect, useRef, useState } from "react";

/**
 * Counts down whole seconds from `seconds` as soon as the component mounts, then calls `onDone` once.
 * It measures against a deadline, so a throttled background tab still hides on time.
 * The timer is cleared when it finishes or the component goes away.
 */
export function useCountdown(seconds: number, onDone: () => void): number {
  const [left, setLeft] = useState(seconds);
  const done = useRef(onDone);
  useEffect(() => {
    done.current = onDone;
  });

  useEffect(() => {
    const deadline = Date.now() + seconds * 1000;
    const timer = setInterval(() => {
      const remaining = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
      setLeft(remaining);
      if (remaining === 0) {
        clearInterval(timer);
        done.current();
      }
    }, 250);
    return () => clearInterval(timer);
  }, [seconds]);

  return left;
}
