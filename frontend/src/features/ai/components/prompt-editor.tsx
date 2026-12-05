"use client";

import { Braces, Eye, PenLine } from "lucide-react";
import { useState, type ReactNode } from "react";
import Editor from "react-simple-code-editor";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { Markdown } from "@/components/shared/markdown";
import { Button } from "@/components/ui/button";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { cn } from "@/lib/utils";

import type { Bot } from "../api/bots";

type Var = Bot["vars"][number];

const TOKEN = /\{([a-z_]+)\}/g;

/** The words with each {variable} coloured: one the bot knows quietly, one it does not as a warning. */
export function highlight(text: string, known: ReadonlySet<string>): ReactNode[] {
  const out: ReactNode[] = [];
  let last = 0;
  let key = 0;
  for (const m of text.matchAll(TOKEN)) {
    const at = m.index ?? 0;
    if (at > last) out.push(text.slice(last, at));
    out.push(
      <span key={key++} className={cn("rounded-sm", known.has(m[1]) ? "bg-muted text-foreground" : "bg-danger/15 text-danger")}>
        {m[0]}
      </span>,
    );
    last = at + m[0].length;
  }
  if (last < text.length) out.push(text.slice(last));
  out.push("\n"); // keeps the coloured layer as tall as the box on a last empty line
  return out;
}

/** The variables written in the words that the bot does not know: they would reach the bot as they are. */
export function unknownVars(text: string, vars: Var[]): string[] {
  const known = new Set(vars.map((v) => v.name));
  return [...new Set([...text.matchAll(TOKEN)].map((m) => m[1]).filter((n) => !known.has(n)))];
}

/** The words as the bot reads them on a usual call: every variable filled with its usual value. */
export function withUsual(text: string, vars: Var[]): string {
  const usual = new Map(vars.map((v) => [v.name, v.usual]));
  return text.replace(TOKEN, (all, name: string) => (usual.has(name) ? `**${usual.get(name)}**` : all));
}

type Props = { id: string; value: string; vars: Var[]; readOnly: boolean; invalid?: boolean; onChange: (next: string) => void };

/**
 * A bot's instructions (Phase D, Df, after Ardoise's bot editor): a code style box where each {variable} is coloured
 * as it is typed, a Variables menu that puts one in at the cursor, and a Preview of the words as Markdown with the
 * usual values filled in.
 */
export function PromptEditor({ id, value, vars, readOnly, invalid, onChange }: Props) {
  const [mode, setMode] = useState<"write" | "preview">("write");
  const known = new Set(vars.map((v) => v.name));
  const strangers = unknownVars(value, vars);
  const insert = (token: string) => {
    const box = document.getElementById(id) as HTMLTextAreaElement | null;
    const start = box?.selectionStart ?? value.length;
    const end = box?.selectionEnd ?? value.length;
    onChange(value.slice(0, start) + token + value.slice(end));
    requestAnimationFrame(() => {
      box?.focus();
      box?.setSelectionRange(start + token.length, start + token.length);
    });
  };
  return (
    <div className="grid gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <ChoiceToggle
          label="Show"
          value={mode}
          onChange={setMode}
          options={[
            { value: "write", label: "Write", icon: PenLine },
            { value: "preview", label: "Preview", icon: Eye },
          ]}
        />
        {!readOnly && mode === "write" && vars.length ? (
          <DropdownMenu>
            <DropdownMenuTrigger render={<Button type="button" variant="ghost" className="h-11 gap-1.5 px-2 text-xs sm:h-8" />}>
              <Braces aria-hidden strokeWidth={1.5} className="size-3.5" />
              Variables
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-72">
              {vars.map((v) => (
                <DropdownMenuItem key={v.name} className="grid min-h-11 gap-0.5 px-2 py-1.5 md:min-h-9" onClick={() => insert(`{${v.name}}`)}>
                  <span className="flex items-center justify-between gap-2">
                    <span className="font-mono text-xs text-foreground">{`{${v.name}}`}</span>
                    <span className="text-xs text-muted-foreground">usually {v.usual}</span>
                  </span>
                  <span className="text-xs text-pretty text-muted-foreground">{v.meaning}</span>
                </DropdownMenuItem>
              ))}
            </DropdownMenuContent>
          </DropdownMenu>
        ) : null}
      </div>
      {mode === "write" ? (
        <div className={cn("max-h-[32rem] min-h-48 resize-y overflow-auto border bg-background", invalid ? "border-danger" : "border-border", readOnly && "bg-surface")}>
          <Editor
            value={value}
            onValueChange={onChange}
            highlight={(code) => highlight(code, known)}
            readOnly={readOnly}
            ignoreTabKey
            textareaId={id}
            padding={12}
            spellCheck={false}
            aria-invalid={invalid}
            className="min-h-48 break-words"
            textareaClassName="font-mono! leading-relaxed outline-none"
            preClassName="font-mono! leading-relaxed text-foreground"
            style={{ fontFamily: "inherit", fontSize: "13px" }}
          />
        </div>
      ) : (
        <div className="min-h-48 border border-border bg-surface p-4 text-sm">
          {value.trim() ? <Markdown text={withUsual(value, vars)} /> : <p className="text-muted-foreground">No instructions yet.</p>}
          <p className="mt-3 border-t border-border pt-2 text-xs text-muted-foreground">Roughly as the bot reads it: variables are shown with their usual values, in bold.</p>
        </div>
      )}
      {strangers.length ? (
        <p className="text-xs text-danger">
          {strangers.map((n) => `{${n}}`).join(", ")} {strangers.length === 1 ? "is" : "are"} not a variable of this bot, so the bot reads {strangers.length === 1 ? "it" : "them"} as written.
        </p>
      ) : null}
    </div>
  );
}
