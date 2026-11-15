import type { Nodes } from "mdast";
import { fromMarkdown } from "mdast-util-from-markdown";

/**
 * The Markdown that Mission Control writes (S6f). The same rules live on the
 * Mission Control server (backend internal/site/markdown.go, which has the last
 * word) and on the store (frontend src/lib/markdown.ts). Change all three
 * together. Two kinds:
 *
 * - a line (eyebrow, headline): bold and italic only, one line of words;
 * - a text (home body, footer note): paragraphs, bold, italic, links and lists.
 *
 * Raw HTML is never rendered: it shows as the plain text that was typed.
 */

/** The elements a text may hold. Anything else is unwrapped to its words. */
export const TEXT_ELEMENTS = ["p", "strong", "em", "a", "ul", "ol", "li", "br"];
/** A document (the Document section, Privacy and Terms) also has parts: ## and ### headings. */
export const DOC_ELEMENTS = [...TEXT_ELEMENTS, "h2", "h3"];

/**
 * Where a link may lead: a page on this store, an https address or an email
 * address. Anything else loses its link and stays as words.
 */
export function safeHref(url: string): string {
  const u = url.trim();
  if (u.startsWith("/") && !u.startsWith("//") && !u.includes("\\")) return u;
  if (/^https:\/\/[^\s/?#]+/i.test(u)) return u;
  if (/^mailto:[^\s@/?]+@[^\s@/?]+$/i.test(u)) return u;
  return "";
}

/** One stretch of words with the same marks. */
export type Run = { text: string; strong: boolean; em: boolean };
/** A word, made of one or more runs (a word can be part bold). */
export type Word = Run[];

function runsOf(md: string): Run[] {
  const out: Run[] = [];
  const push = (text: string, strong: boolean, em: boolean) => out.push({ text, strong, em });
  const walk = (n: Nodes, strong: boolean, em: boolean) => {
    switch (n.type) {
      case "text":
      case "html":
      case "inlineCode":
        push(n.value, strong, em);
        return;
      case "break":
        push(" ", strong, em);
        return;
      case "strong":
        n.children.forEach((c) => walk(c, true, em));
        return;
      case "emphasis":
        n.children.forEach((c) => walk(c, strong, true));
        return;
      default:
        if ("children" in n) {
          // Blocks (paragraphs, list items) are kept apart by a space; words inside a paragraph are not.
          const blocks = n.type === "root" || n.type === "list" || n.type === "listItem" || n.type === "blockquote";
          n.children.forEach((c, i) => {
            if (blocks && i > 0) push(" ", strong, em);
            walk(c as Nodes, strong, em);
          });
        } else if ("value" in n && typeof n.value === "string") {
          push(n.value, strong, em);
        }
    }
  };
  walk(fromMarkdown(md), false, false);
  return out;
}

/** A line split into words, each keeping its bold and italic parts. */
export function lineWords(md: string): Word[] {
  const words: Word[] = [];
  let word: Word = [];
  for (const run of runsOf(md)) {
    for (const part of run.text.split(/(\s+)/)) {
      if (!part) continue;
      if (/^\s+$/.test(part)) {
        if (word.length) words.push(word);
        word = [];
      } else {
        word.push({ text: part, strong: run.strong, em: run.em });
      }
    }
  }
  if (word.length) words.push(word);
  return words;
}

/** The words of a line as plain text, for screen readers and page titles. */
export function plainLine(words: Word[]): string {
  return words.map((w) => w.map((r) => r.text).join("")).join(" ");
}

/** line: bold and italic. text: also links and lists. doc: a text with ## and ### headings (the Document section). */
export type MarkdownKind = "line" | "text" | "doc";

/** What a field holds: the letters a shopper reads, and what is wrong in plain words (null when nothing). */
export type MarkdownCheck = { visible: number; problem: string | null };

const LINK_PROBLEM = "A link in this text goes somewhere the store cannot link to. Use a page on this store like /products, an address starting with https:// or an email address.";

/** The server's link rule: a store path, an https address, or one email address. */
function goodHref(url: string): boolean {
  if (/^mailto:/i.test(url)) return /^mailto:[^\s@/?&,;<>]+@[^\s@/?&,;<>]+$/i.test(url);
  if (url.startsWith("/")) return !url.startsWith("//") && !/[\s\\]/.test(url);
  try {
    const u = new URL(url);
    return u.protocol === "https:" && u.hostname !== "" && !u.username && !/\s/.test(url);
  } catch {
    return false;
  }
}

function notAllowed(n: Nodes, kind: MarkdownKind): string | null {
  switch (n.type) {
    case "heading":
      if (kind === "doc") {
        if (n.depth === 2 || n.depth === 3) return null;
        return n.depth === 1 ? "page title (a line starting with a single #). Start each part with ## instead" : "small heading (#### or more). Use ### for the smallest heading";
      }
      return "heading (a line starting with #)";
    case "image":
    case "imageReference":
      return "picture (pictures go in the media library)";
    case "inlineCode":
    case "code":
      return "code (text between backticks or indented by four spaces)";
    case "blockquote":
      return "quote (a line starting with >)";
    case "thematicBreak":
      return "divider (a line of only stars or dashes)";
  }
  if (kind === "line") {
    if (n.type === "link" || n.type === "linkReference") return "link";
    if (n.type === "list" || n.type === "listItem") return "list (a line starting with a dash or a number)";
  }
  return null;
}

/** The same check as the server, so a mistake shows while typing. */
export function checkMarkdown(md: string, kind: MarkdownKind): MarkdownCheck {
  let visible = 0;
  let problem: string | null = null;
  const walk = (n: Nodes) => {
    if (problem) return;
    const name = notAllowed(n, kind);
    if (name) {
      problem =
        kind === "line"
          ? `This line can use bold and italic only. Take out the ${name}.`
          : kind === "doc"
            ? `This page can use headings (## and ###), bold, italic, links and lists. Take out the ${name}.`
            : `This text can use bold, italic, links and lists. Take out the ${name}.`;
      return;
    }
    if (n.type === "link" && !goodHref(n.url)) {
      problem = LINK_PROBLEM;
      return;
    }
    if (n.type === "text" || n.type === "html") visible += [...n.value.replace(/\r?\n/g, "")].length; // line breaks are not letters, as on the server
    if ("children" in n) n.children.forEach((c) => walk(c as Nodes));
  };
  walk(fromMarkdown(md));
  return { visible, problem };
}

/** The plain message for a Markdown field, or null when it is fine. The same words as the server. */
export function markdownError(md: string, kind: MarkdownKind, label: string, max: number): string | null {
  const tooLong = `Keep the ${label} to ${max} characters or fewer.`;
  if ([...md].length > max * 4) return tooLong;
  const c = checkMarkdown(md, kind);
  if (c.problem) return c.problem;
  if (c.visible > max) return `${tooLong} This is ${c.visible}.`;
  return null;
}
