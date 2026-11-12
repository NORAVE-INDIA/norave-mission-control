"use client";

import { useEffect, useRef } from "react";

const SCRIPT_SRC = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";

type TurnstileApi = {
  render: (
    el: HTMLElement,
    options: {
      sitekey: string;
      theme: "auto";
      callback: (token: string) => void;
      "expired-callback": () => void;
      "error-callback": () => void;
    },
  ) => string;
  reset: (widgetId?: string) => void;
  remove: (widgetId?: string) => void;
};

declare global {
  interface Window {
    turnstile?: TurnstileApi;
  }
}

let loading: Promise<TurnstileApi> | null = null;

/** Loads Cloudflare's script once per page. */
function loadTurnstile(): Promise<TurnstileApi> {
  if (window.turnstile) return Promise.resolve(window.turnstile);
  loading ??= new Promise<TurnstileApi>((resolve, reject) => {
    const script = document.createElement("script");
    script.src = SCRIPT_SRC;
    script.async = true;
    script.onload = () => (window.turnstile ? resolve(window.turnstile) : reject(new Error("Turnstile missing")));
    script.onerror = () => {
      loading = null;
      reject(new Error("Turnstile blocked"));
    };
    document.head.appendChild(script);
  });
  return loading;
}

type TurnstileProps = {
  /** The Cloudflare site key. A new key draws the check again. */
  siteKey: string;
  /** Called with the pass token, or null when it expires or fails. */
  onToken: (token: string | null) => void;
  /** Called when the check cannot load at all, so the page can say so. */
  onUnavailable?: () => void;
  /** Change this number to start the check again, for example after a failed sign in. */
  resetSignal: number;
};

/** The Cloudflare check on the sign in page. Rendered explicitly, so it can be reset after a failure. */
export function Turnstile({ siteKey, onToken, onUnavailable, resetSignal }: TurnstileProps) {
  const box = useRef<HTMLDivElement>(null);
  const widget = useRef<string | null>(null);
  const handlers = useRef({ onToken, onUnavailable });
  useEffect(() => {
    handlers.current = { onToken, onUnavailable };
  });

  useEffect(() => {
    let cancelled = false;
    loadTurnstile()
      .then((api) => {
        if (cancelled || !box.current) return;
        widget.current = api.render(box.current, {
          sitekey: siteKey,
          theme: "auto",
          callback: (token) => handlers.current.onToken(token),
          "expired-callback": () => handlers.current.onToken(null),
          "error-callback": () => {
            handlers.current.onToken(null);
            handlers.current.onUnavailable?.();
          },
        });
      })
      .catch(() => handlers.current.onUnavailable?.());
    return () => {
      cancelled = true;
      // A pass belongs to one site key, so a new key starts without one.
      if (widget.current) handlers.current.onToken(null);
      if (widget.current && window.turnstile) window.turnstile.remove(widget.current);
      widget.current = null;
    };
  }, [siteKey]);

  useEffect(() => {
    if (resetSignal > 0 && widget.current && window.turnstile) {
      handlers.current.onToken(null);
      window.turnstile.reset(widget.current);
    }
  }, [resetSignal]);

  return <div ref={box} aria-label="Security check" className="flex min-h-[65px] justify-center overflow-hidden" />;
}
