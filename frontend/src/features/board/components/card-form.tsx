"use client";

import { useState } from "react";

import { DateField } from "@/components/shared/date-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { PxSelect } from "@/components/shared/px-select";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { ApiError, errorMessage } from "@/lib/api/client";

import { type Board, type Card, type Lane, pagePath, useSaveCard } from "../api/board";

const ROLE_WORDS: Record<string, string> = { owner: "Owner", admin: "Admin", editor: "Editor", operations: "Operations", finance: "Finance", viewer: "Viewer" };

type Draft = { title: string; note: string; for_id: string; due_on: string; link: string };

function draftOf(c: Card | null, me: string): Draft {
  return c
    ? { title: c.title, note: c.note, for_id: c.for_id, due_on: c.due_on, link: c.link }
    : { title: "", note: "", for_id: me, due_on: "", link: "" };
}

type Props = { board: Board; card: Card | null; lane: Lane; onClose: () => void };

/** Add or change a card in the shared form modal: what, a note, who it is for, a due day and a Mission Control page. */
export function CardForm({ board, card, lane, onClose }: Props) {
  const save = useSaveCard();
  const [draft, setDraft] = useState<Draft>(() => draftOf(card, board.me));
  const fields = save.error instanceof ApiError ? (save.error.fields ?? {}) : {};
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => {
    save.reset();
    setDraft((d) => ({ ...d, [k]: v }));
  };
  const own = new Set(["title", "note", "for_id", "due_on", "link"]);
  const general = save.error && !Object.keys(fields).some((k) => own.has(k)) ? errorMessage(save.error) : null;
  const people = [
    { value: "", label: "Anyone" },
    ...board.people.map((p) => ({ value: p.id, label: p.id === board.me ? `${p.name} (you)` : p.name, description: ROLE_WORDS[p.role] ?? "" })),
  ];
  const submit = () =>
    save.mutate(
      // The version on the board now, so a retry after someone else's change goes at theirs.
      { id: card?.id, version: (card && board.cards.find((c) => c.id === card.id)?.version) ?? card?.version ?? 0, lane: card ? undefined : lane, ...draft, link: pagePath(draft.link, window.location.origin) },
      { onSuccess: onClose },
    );
  return (
    <FormModal
      open
      onOpenChange={(o) => !o && onClose()}
      title={card ? "Change the card" : "Add a card"}
      description={card ? `Made by ${card.created_by_name}.` : "What needs doing, and who is on it."}
      submitLabel={card ? "Save card" : "Add card"}
      pending={save.isPending}
      error={general}
      onSubmit={submit}
    >
      <fieldset disabled={save.isPending} className="grid gap-4">
        <FormField id="card-title" label="What needs doing" error={fields.title}>
          <Input {...fieldProps("card-title", fields.title)} value={draft.title} onChange={(e) => set("title", e.target.value)} maxLength={140} autoFocus className="h-11 sm:h-9" />
        </FormField>
        <FormField id="card-note" label="Note (optional)" error={fields.note}>
          <Textarea {...fieldProps("card-note", fields.note, true)} value={draft.note} onChange={(e) => set("note", e.target.value)} maxLength={1000} rows={3} />
        </FormField>
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="card-for" label="For" error={fields.for_id}>
            <PxSelect id="card-for" value={draft.for_id} onChange={(v) => set("for_id", v)} items={people} invalid={Boolean(fields.for_id)} className="h-11 sm:h-9" />
          </FormField>
          <FormField id="card-due" label="Due (optional)" error={fields.due_on}>
            <DateField id="card-due" label="Due" value={draft.due_on} onChange={(v) => set("due_on", v)} clearable invalid={Boolean(fields.due_on)} />
          </FormField>
        </div>
        <FormField id="card-link" label="A Mission Control page (optional)" hint="Paste its address from the address bar." error={fields.link}>
          <Input {...fieldProps("card-link", fields.link)} value={draft.link} onChange={(e) => set("link", e.target.value)} maxLength={300} inputMode="url" autoComplete="off" className="h-11 sm:h-9" />
        </FormField>
      </fieldset>
    </FormModal>
  );
}
