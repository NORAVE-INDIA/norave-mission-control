"use client";

import { useIsFetching } from "@tanstack/react-query";
import { useEffect, useRef } from "react";

/**
 * Arriving at a card from search (/#stock-and-batches), the browser jumps while the cards above are still skeletons,
 * then they fill and push the card off screen. This keeps the card in place each time the page changes height, until
 * the first loading is over or the person scrolls, taps or types.
 */
export function LandOnCard() {
  const busy = useIsFetching();
  const step = useRef<"waiting" | "loading" | "done">("waiting");

  useEffect(() => {
    const card = window.location.hash ? document.getElementById(decodeURIComponent(window.location.hash.slice(1))) : null;
    if (!card) {
      step.current = "done";
      return;
    }
    const stop = () => {
      step.current = "done";
    };
    // The card's own scroll margin keeps it clear of the top bar.
    const pin = new ResizeObserver(() => {
      if (step.current !== "done") card.scrollIntoView({ block: "start" });
    });
    pin.observe(document.body);
    const events = ["wheel", "touchstart", "keydown", "pointerdown"] as const;
    events.forEach((e) => window.addEventListener(e, stop, { passive: true, once: true }));
    return () => {
      pin.disconnect();
      events.forEach((e) => window.removeEventListener(e, stop));
    };
  }, []);

  useEffect(() => {
    if (busy > 0 && step.current === "waiting") step.current = "loading";
    else if (busy === 0 && step.current === "loading") step.current = "done";
  }, [busy]);

  return null;
}
