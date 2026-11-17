import { cn } from "@/lib/utils";

/** The last characters of a saved key, from whatever the server sends ("abcd" or "•••• abcd"). */
export function hintTail(hint: string | null | undefined): string | null {
  const tail = (hint ?? "").replace(/^[\s•*.·]+/, "").trim();
  return tail === "" ? null : tail;
}

/**
 * A secret that is hidden: four dots and the last characters, or "Hidden" when there
 * is nothing safe to show. Screen readers hear the words, not the dots.
 */
export function MaskedHint({ hint, className }: { hint: string | null | undefined; className?: string }) {
  const tail = hintTail(hint);
  if (!tail) return <span className={cn("text-sm text-muted-foreground", className)}>Hidden</span>;
  return (
    <span className={cn("font-mono text-sm text-muted-foreground", className)}>
      <span aria-hidden>{`•••• ${tail}`}</span>
      <span className="sr-only">{`Hidden, ends in ${tail}`}</span>
    </span>
  );
}
