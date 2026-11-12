"use client";

import { useRef, useState } from "react";

import { cn } from "@/lib/utils";

/**
 * Puts typed or pasted characters into the boxes from `start`, digits only.
 * A full code pasted anywhere fills every box. Returns the new boxes and the
 * box to focus next.
 */
export function fillDigits(current: readonly string[], start: number, raw: string, length: number) {
  const clean = raw.replace(/\D/g, "");
  const from = clean.length >= length ? 0 : start;
  const chars = clean.slice(0, length - from);
  const next = [...current];
  for (let i = 0; i < chars.length; i++) next[from + i] = chars[i];
  return { next, focus: Math.min(from + chars.length, length - 1) };
}

type CodeInputProps = {
  label: string;
  /** Called once the last box is filled. */
  onComplete: (code: string) => void;
  length?: number;
  disabled?: boolean;
  invalid?: boolean;
  autoFocus?: boolean;
  /** Id of the element that explains an error, for screen readers. */
  describedBy?: string;
};

/**
 * Six boxes for a one time code. Numeric keyboard on phones, paste and the
 * phone's own code suggestion fill every box, and the code is sent as soon as
 * the last digit is in. To clear it after a wrong code, change its `key`.
 */
export function CodeInput({ label, onComplete, length = 6, disabled, invalid, autoFocus, describedBy }: CodeInputProps) {
  const [digits, setDigits] = useState<string[]>(() => Array.from({ length }, () => ""));
  const refs = useRef<(HTMLInputElement | null)[]>([]);

  const apply = (start: number, raw: string) => {
    const { next, focus } = fillDigits(digits, start, raw, length);
    setDigits(next);
    refs.current[focus]?.focus();
    if (next.every(Boolean)) onComplete(next.join(""));
  };

  return (
    <div role="group" aria-label={label} className="flex justify-center gap-2 sm:gap-3">
      {digits.map((digit, i) => (
        <input
          key={i}
          ref={(el) => {
            refs.current[i] = el;
          }}
          value={digit}
          inputMode="numeric"
          pattern="[0-9]*"
          autoComplete={i === 0 ? "one-time-code" : "off"}
          autoFocus={autoFocus && i === 0}
          disabled={disabled}
          aria-label={`${label}, digit ${i + 1} of ${length}`}
          aria-invalid={invalid || undefined}
          aria-describedby={describedBy}
          onFocus={(e) => e.currentTarget.select()}
          onChange={(e) => {
            const raw = e.target.value;
            if (raw === "") {
              setDigits(digits.map((d, j) => (j === i ? "" : d)));
              return;
            }
            // Typing over a filled box gives two characters: keep the new one.
            apply(i, raw.length === 2 && digit ? raw.replace(digit, "") || raw : raw);
          }}
          onPaste={(e) => {
            e.preventDefault();
            apply(i, e.clipboardData.getData("text"));
          }}
          onKeyDown={(e) => {
            if (e.key === "Backspace" && !digits[i] && i > 0) {
              e.preventDefault();
              setDigits(digits.map((d, j) => (j === i - 1 ? "" : d)));
              refs.current[i - 1]?.focus();
            } else if (e.key === "ArrowLeft" && i > 0) {
              e.preventDefault();
              refs.current[i - 1]?.focus();
            } else if (e.key === "ArrowRight" && i < length - 1) {
              e.preventDefault();
              refs.current[i + 1]?.focus();
            }
          }}
          className={cn(
            "h-12 w-10 min-w-0 border border-input bg-transparent text-center font-mono text-xl text-foreground outline-none transition-colors sm:h-14 sm:w-12",
            "focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/30 disabled:opacity-50",
            "aria-invalid:border-danger aria-invalid:ring-3 aria-invalid:ring-danger/20",
          )}
        />
      ))}
    </div>
  );
}
