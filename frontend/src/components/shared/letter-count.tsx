/** Letters used of the most allowed ("12 of 40"), red once over. Every text field with a limit shows this. */
export function LetterCount({ n, max }: { n: number; max: number }) {
  return <span className={n > max ? "text-danger tabular-nums" : "tabular-nums"}>{n} of {max}</span>;
}
