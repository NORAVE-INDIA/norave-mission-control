"use client";

import { Bold, Eye, Italic, Link2, List, ListOrdered, PenLine } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState } from "react";

import { insertAtCursor } from "@/lib/insert-at-cursor";
import { type Edit, linkEdit, listEdit, wrapEdit } from "@/lib/markdown-edit";
import type { MarkdownKind } from "@/lib/markdown";
import { cn } from "@/lib/utils";

import { ChoiceToggle } from "./choice-toggle";
import { Markdown } from "./markdown";

type Field = HTMLTextAreaElement | HTMLInputElement;
type Action = "bold" | "italic" | "link" | "bullets" | "numbers";

const ACTIONS: { action: Action; label: string; keys?: string; icon: typeof Bold; text?: boolean }[] = [
  { action: "bold", label: "Bold", keys: "B", icon: Bold },
  { action: "italic", label: "Italic", keys: "I", icon: Italic },
  { action: "link", label: "Link", keys: "K", icon: Link2, text: true },
  { action: "bullets", label: "Bulleted list", icon: List, text: true },
  { action: "numbers", label: "Numbered list", icon: ListOrdered, text: true },
];

function editFor(action: Action, value: string, a: number, b: number): Edit {
  switch (action) {
    case "bold":
      return wrapEdit(value, a, b, "**");
    case "italic":
      return wrapEdit(value, a, b, "*");
    case "link":
      return linkEdit(value, a, b);
    case "bullets":
      return listEdit(value, a, b, false);
    case "numbers":
      return listEdit(value, a, b, true);
  }
}

/**
 * Puts an edit into the field the way typing would, so the browser's own undo (⌘Z) takes it back. Where the
 * browser cannot, the new text is set directly.
 */
function applyEdit(el: Field, e: Edit, onChange: (v: string) => void) {
  el.focus();
  el.setSelectionRange(e.from, e.to);
  const typed = typeof document.execCommand === "function" && document.execCommand("insertText", false, e.insert);
  if (!typed) onChange(el.value.slice(0, e.from) + e.insert + el.value.slice(e.to));
}

type ToolbarProps = { kind: MarkdownKind; name: string; disabled: boolean; onAction: (a: Action) => void; className?: string };

function Toolbar({ kind, name, disabled, onAction, className }: ToolbarProps) {
  return (
    <div role="group" aria-label={`Formatting for the ${name}`} className={cn("flex items-center gap-0.5", className)}>
      {ACTIONS.filter((x) => kind !== "line" || !x.text).map(({ action, label, keys, icon: Icon }) => (
        <button
          key={action}
          type="button"
          disabled={disabled}
          // Keeps the selection in the field while the button is pressed.
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => onAction(action)}
          aria-label={label}
          aria-keyshortcuts={keys ? `Meta+${keys} Control+${keys}` : undefined}
          title={keys ? `${label} (⌘${keys} or Ctrl+${keys})` : label}
          className="inline-flex size-11 items-center justify-center rounded-md text-muted-foreground transition-[background-color,color,transform] duration-150 ease-out hover:bg-surface-strong hover:text-foreground focus-visible:text-foreground focus-visible:ring-3 focus-visible:ring-ring/50 focus-visible:outline-none active:scale-[0.96] disabled:pointer-events-none disabled:opacity-50 sm:size-8"
        >
          <Icon aria-hidden strokeWidth={1.75} className="size-4" />
        </button>
      ))}
    </div>
  );
}

type FieldAttrs = { id: string; "aria-invalid"?: true; "aria-describedby"?: string };

type Props = {
  kind: MarkdownKind;
  /** The field's name in plain words, for the toolbar and preview labels ("body", "note"). */
  name: string;
  value: string;
  onChange: (next: string) => void;
  /** From `fieldProps(id, error, hint)`, so the label, error and hint are read out. */
  field: FieldAttrs;
  disabled?: boolean;
  rows?: number;
  placeholder?: string;
  /** Where the readiness list jumps to (`data-site-field`). */
  dataField?: string;
  /** Gets a function that types text into the box where the cursor is (details chips use it), and is cleared on unmount. */
  insertRef?: React.MutableRefObject<((text: string) => void) | null>;
  /** Called when the box gets focus, so a screen with a second box knows which one was used last. */
  onFocus?: () => void;
  /** False leaves out the preview and the Write or Preview switch, for a screen that shows its own preview. */
  preview?: boolean;
};

const FRAME =
  "rounded-lg border border-input bg-transparent transition-colors focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50 has-[[aria-invalid=true]]:border-destructive has-[[aria-invalid=true]]:ring-3 has-[[aria-invalid=true]]:ring-destructive/20 dark:bg-input/30";

/**
 * The one Markdown editor for every text shoppers read. A line (eyebrow, headline) is one box with bold and
 * italic. A text (home body, footer note) adds links and lists, with a preview beside it when there is room
 * and a Write or Preview switch above it when there is not. ⌘B, ⌘I and ⌘K work in the box.
 */
export function MarkdownEditor({ kind, name, value, onChange, field, disabled = false, rows = 4, placeholder, dataField, insertRef, onFocus, preview = true }: Props) {
  const ref = useRef<Field | null>(null);
  const [mode, setMode] = useState<"write" | "preview">("write");
  // The selection to show once the edited text is in the box. Set right after the render that put it there,
  // so a later click or selection is never overwritten.
  const pending = useRef<Edit | null>(null);
  useLayoutEffect(() => {
    const e = pending.current;
    if (e && ref.current) {
      pending.current = null;
      ref.current.setSelectionRange(e.selStart, e.selEnd);
    }
  });

  useEffect(() => {
    if (!insertRef) return;
    insertRef.current = (text) => {
      if (ref.current && !disabled) insertAtCursor(ref.current, text, onChange);
    };
    return () => {
      insertRef.current = null;
    };
  });

  const run = (action: Action) => {
    const el = ref.current;
    if (!el || disabled) return;
    const e = editFor(action, el.value, el.selectionStart ?? 0, el.selectionEnd ?? 0);
    if (el.value.slice(e.from, e.to) === e.insert) {
      // Nothing changes, so there is no new render to wait for.
      el.focus();
      el.setSelectionRange(e.selStart, e.selEnd);
      return;
    }
    pending.current = e;
    applyEdit(el, e, onChange);
  };
  const onKeyDown = (e: React.KeyboardEvent) => {
    if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
    const hit = ACTIONS.find((x) => x.keys?.toLowerCase() === e.key.toLowerCase() && (kind !== "line" || !x.text));
    if (!hit) return;
    e.preventDefault();
    run(hit.action);
  };
  const common = { ...field, value, disabled, placeholder, onKeyDown, "data-site-field": dataField, onFocus, onChange: (e: React.ChangeEvent<Field>) => onChange(e.target.value) };

  if (kind === "line") {
    return (
      <div className={cn(FRAME, "flex items-center", disabled && "opacity-50")}>
        <input {...common} ref={(el) => void (ref.current = el)} autoComplete="off" className="h-11 min-w-0 flex-1 bg-transparent px-2.5 text-base outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed sm:h-9 sm:text-sm" />
        <Toolbar kind={kind} name={name} disabled={disabled} onAction={run} className="border-l border-border px-0.5" />
      </div>
    );
  }

  if (!preview) {
    return (
      <div className={cn(FRAME, disabled && "opacity-50")}>
        <Toolbar kind={kind} name={name} disabled={disabled} onAction={run} className="border-b border-border px-0.5" />
        <textarea {...common} ref={(el) => void (ref.current = el)} rows={rows} className="block min-h-20 w-full resize-y bg-transparent px-2.5 py-2 text-base outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed sm:text-sm" />
      </div>
    );
  }

  return (
    <div className="@container grid gap-2">
      <ChoiceToggle
        label={`Write or preview the ${name}`}
        options={[
          { value: "write", label: "Write", icon: PenLine },
          { value: "preview", label: "Preview", icon: Eye },
        ]}
        value={mode}
        onChange={setMode}
        className="w-fit @2xl:hidden"
        itemClassName="min-h-11 px-4 py-1 sm:min-h-8"
      />
      <div className="grid gap-3 @2xl:grid-cols-2">
        <div className={cn(FRAME, mode === "preview" && "hidden @2xl:block", disabled && "opacity-50")}>
          <Toolbar kind={kind} name={name} disabled={disabled} onAction={run} className="border-b border-border px-0.5" />
          <textarea {...common} ref={(el) => void (ref.current = el)} rows={rows} className="block min-h-20 w-full resize-y bg-transparent px-2.5 py-2 text-base outline-none placeholder:text-muted-foreground disabled:cursor-not-allowed sm:text-sm" />
        </div>
        <section aria-label={`Preview of the ${name}`} className={cn("min-h-28 rounded-lg bg-surface px-3 py-2.5", mode === "write" && "hidden @2xl:block")}>
          <p className="mb-2 text-xs text-muted-foreground">As shoppers will see it</p>
          {value.trim() ? <Markdown text={value} doc={kind === "doc"} className="text-sm leading-relaxed text-pretty text-foreground" /> : <p className="text-sm text-muted-foreground">Nothing written yet.</p>}
        </section>
      </div>
    </div>
  );
}
