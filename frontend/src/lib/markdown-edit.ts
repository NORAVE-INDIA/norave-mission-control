/**
 * What each button of the Markdown editor does to the text (components/shared/markdown-editor.tsx). Each
 * returns one edit: replace `from` to `to` with `insert`, then select `selStart` to `selEnd`. Pure, so it is
 * tested without a browser.
 */
export type Edit = { from: number; to: number; insert: string; selStart: number; selEnd: number };

/** The selection without spaces at its ends (a double click often takes the space after a word). */
function trimmed(value: string, start: number, end: number): [number, number] {
  while (start < end && /\s/.test(value[start])) start++;
  while (end > start && /\s/.test(value[end - 1])) end--;
  return [start, end];
}

/** True when the text from `a` to `b` sits right inside `mark`, and not inside a longer run of stars. */
function inside(value: string, a: number, b: number, mark: string): boolean {
  if (value.slice(a - mark.length, a) !== mark || value.slice(b, b + mark.length) !== mark) return false;
  if (mark === "*") return value[a - 2] !== "*" || value.slice(a - 3, a) === "***";
  return true;
}

/** Bold (`**`) or italic (`*`): wraps the selection, or takes the marks off when it already has them. */
export function wrapEdit(value: string, start: number, end: number, mark: "**" | "*"): Edit {
  const [a, b] = trimmed(value, start, end);
  const m = mark.length;
  if (a === b) {
    return { from: a, to: a, insert: mark + mark, selStart: a + m, selEnd: a + m };
  }
  if (inside(value, a, b, mark)) {
    const sel = value.slice(a, b);
    return { from: a - m, to: b + m, insert: sel, selStart: a - m, selEnd: b - m };
  }
  const sel = value.slice(a, b);
  if (sel.length > 2 * m && sel.startsWith(mark) && sel.endsWith(mark) && inside(` ${sel} `, 1 + m, 1 + sel.length - m, mark)) {
    const bare = sel.slice(m, -m);
    return { from: a, to: b, insert: bare, selStart: a, selEnd: a + bare.length };
  }
  return { from: a, to: b, insert: mark + sel + mark, selStart: a + m, selEnd: b + m };
}

const PLACEHOLDER = "link text";
const ADDRESS = "https://";

/**
 * A link: the selected words become its text and the address is selected for typing. A selected address
 * becomes the address, with the words selected instead.
 */
export function linkEdit(value: string, start: number, end: number): Edit {
  const [a, b] = trimmed(value, start, end);
  const sel = value.slice(a, b);
  if (/^(https:\/\/|\/|mailto:)\S*$/.test(sel)) {
    const insert = `[${PLACEHOLDER}](${sel})`;
    return { from: a, to: b, insert, selStart: a + 1, selEnd: a + 1 + PLACEHOLDER.length };
  }
  if (!sel) {
    const insert = `[${PLACEHOLDER}](${ADDRESS})`;
    return { from: a, to: a, insert, selStart: a + 1, selEnd: a + 1 + PLACEHOLDER.length };
  }
  const insert = `[${sel}](${ADDRESS})`;
  const at = a + sel.length + 3;
  return { from: a, to: b, insert, selStart: at, selEnd: at + ADDRESS.length };
}

const BULLET = /^[-*+]\s+/;
const NUMBER = /^\d+[.)]\s+/;

/** A bulleted or numbered list from the selected lines, or plain lines again when they already are one. */
export function listEdit(value: string, start: number, end: number, ordered: boolean): Edit {
  const from = value.lastIndexOf("\n", start - 1) + 1;
  let stop = end > start && value[end - 1] === "\n" ? end - 1 : end;
  const next = value.indexOf("\n", stop);
  stop = next === -1 ? value.length : next;
  const lines = value.slice(from, stop).split("\n");
  const mark = ordered ? NUMBER : BULLET;
  const filled = lines.filter((l) => l.trim());
  const already = filled.length > 0 && filled.every((l) => mark.test(l));
  let n = 1;
  const insert = lines
    .map((l) => {
      if (already) return l.replace(mark, "");
      if (!l.trim() && lines.length > 1) return l;
      const bare = l.replace(BULLET, "").replace(NUMBER, "");
      return `${ordered ? `${n++}.` : "-"} ${bare}`;
    })
    .join("\n");
  const caretOnly = start === end && lines.length === 1;
  return { from, to: stop, insert, selStart: caretOnly ? from + insert.length : from, selEnd: from + insert.length };
}
