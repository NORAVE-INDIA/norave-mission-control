import type { Root } from "hast";
import ReactMarkdown, { type Components } from "react-markdown";
import rehypeSanitize, { defaultSchema } from "rehype-sanitize";
import { visit } from "unist-util-visit";

import { lineWords, safeHref, TEXT_ELEMENTS } from "@/lib/markdown";
import { cn } from "@/lib/utils";

import { WordRuns } from "./word-runs";

/** Pasted HTML shows as the words that were typed, never as HTML. Runs before the clean up, which would drop it. */
function rawAsText() {
  return (tree: Root) => {
    visit(tree, "raw", (node, index, parent) => {
      if (parent && typeof index === "number") parent.children[index] = { type: "text", value: node.value };
    });
  };
}

const SCHEMA = {
  ...defaultSchema,
  tagNames: TEXT_ELEMENTS,
  attributes: { a: ["href"], ol: ["start"] },
  protocols: { href: ["https", "mailto"] },
  clobber: [],
};

const LINK = "underline decoration-current/40 decoration-1 underline-offset-[0.22em]";

// The store's renderer (store frontend components/shared/markdown.tsx) with the same elements and classes, so
// the preview reads like the store. Links are drawn but do not leave the editor: the address shows on hover.
const COMPONENTS: Components = {
  p: ({ children }) => <p>{children}</p>,
  strong: ({ children }) => <strong className="font-medium">{children}</strong>,
  em: ({ children }) => <em className="italic">{children}</em>,
  ul: ({ children }) => <ul className="list-disc space-y-1 pl-[1.2em] text-left marker:text-current/50">{children}</ul>,
  ol: ({ children, start }) => (
    <ol start={start} className="list-decimal space-y-1 pl-[1.4em] text-left marker:text-current/60">
      {children}
    </ol>
  ),
  a: ({ href = "", children }) =>
    href ? (
      <span className={LINK} title={href.replace(/^mailto:/, "")}>
        {children}
      </span>
    ) : (
      <>{children}</>
    ),
};

/** A Markdown text as the store will show it (the home body, the footer note). */
export function Markdown({ text, className }: { text: string; className?: string }) {
  if (!text.trim()) return null;
  return (
    <div className={cn("[&>*+*]:mt-[0.85em]", className)}>
      <ReactMarkdown allowedElements={TEXT_ELEMENTS} unwrapDisallowed urlTransform={(url) => safeHref(url)} rehypePlugins={[rawAsText, [rehypeSanitize, SCHEMA]]} components={COMPONENTS}>
        {text}
      </ReactMarkdown>
    </div>
  );
}

/** A one line Markdown text (eyebrow, headline), bold and italic only. */
export function MarkdownLine({ text }: { text: string }) {
  const words = lineWords(text);
  return words.map((w, i) => (
    <span key={i}>
      <WordRuns word={w} />
      {i < words.length - 1 ? " " : null}
    </span>
  ));
}
