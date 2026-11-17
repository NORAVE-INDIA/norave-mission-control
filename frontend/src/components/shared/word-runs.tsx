import type { Word } from "@/lib/markdown";

/** One word of a Mission Control line, with its bold and italic parts. Safe in client components. */
export function WordRuns({ word }: { word: Word }) {
  return word.map((r, i) => {
    let node: React.ReactNode = r.text;
    if (r.em) node = <em className="italic">{node}</em>;
    if (r.strong) node = <strong className="font-medium">{node}</strong>;
    return <span key={i}>{node}</span>;
  });
}
