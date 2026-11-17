import type { Root } from "hast";
import ReactMarkdown, { type Components } from "react-markdown";
import rehypeSanitize, { defaultSchema } from "rehype-sanitize";
import { visit } from "unist-util-visit";

import { DOC_ELEMENTS, lineWords, safeHref, TEXT_ELEMENTS } from "@/lib/markdown";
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

const DOC_SCHEMA = { ...SCHEMA, tagNames: DOC_ELEMENTS };

const LINK = "underline decoration-current/40 decoration-1 underline-offset-[0.22em]";

// The store's renderer (store frontend components/shared/markdown.tsx) with the same elements and classes, so
// the preview reads like the store. Links are drawn but do not leave the editor: the address shows on hover.
const COMPONENTS: Components = {
  p: ({ children }) => <p>{children}</p>,
  strong: ({ children }) => <strong className="font-medium">{children}</strong>,
  em: ({ children }) => <em className="italic">{children}</em>,
  ul: ({ children }) => <ul className="list-inside list-disc space-y-1 marker:text-current/50">{children}</ul>,
  ol: ({ children, start }) => (
    <ol start={start} className="list-inside list-decimal space-y-1 marker:text-current/60">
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

// A document's parts, as headings in the preview (the store sets them in its reading type).
const DOC_COMPONENTS: Components = {
  ...COMPONENTS,
  h2: ({ children }) => <h2 className="pt-2 font-display text-lg text-foreground">{children}</h2>,
  h3: ({ children }) => <h3 className="font-medium text-foreground">{children}</h3>,
};

/** A Markdown text as the store will show it (the home body, the footer note). `doc` also shows ## and ### parts. */
export function Markdown({ text, className, doc = false }: { text: string; className?: string; doc?: boolean }) {
  if (!text.trim()) return null;
  return (
    <div className={cn("[&>*+*]:mt-[0.85em]", className)}>
      <ReactMarkdown
        allowedElements={doc ? DOC_ELEMENTS : TEXT_ELEMENTS}
        unwrapDisallowed
        urlTransform={(url) => safeHref(url)}
        rehypePlugins={[rawAsText, [rehypeSanitize, doc ? DOC_SCHEMA : SCHEMA]]}
        components={doc ? DOC_COMPONENTS : COMPONENTS}
      >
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
