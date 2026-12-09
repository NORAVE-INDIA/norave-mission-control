"use client";

import { UserCheck, UserRound, Users } from "lucide-react";
import { useState } from "react";

import { DebouncedSearch } from "@/components/shared/debounced-search";
import { AnswerRow } from "@/components/shared/question-steps";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";

import { type CodePerson, useDiscountShoppers } from "../api/discounts";

type Props = {
  /** What the search starts with: the name heard in what the code is for, or "". */
  first: string;
  chosen: CodePerson | null;
  onPick: (p: CodePerson) => void;
};

/** A shopper's other details in a line, to tell two people of one name apart. */
const detail = (p: CodePerson) => [p.name ? p.email : "", p.phone, p.place].filter(Boolean).join(" · ");

/**
 * The shopper a code is kept for (owner, 9 Dec 2026): search by name, email, phone or an address they had an order
 * sent to, and tap one. Only shoppers with an account are listed, as only they can sign in to use it.
 */
export function ShopperChoices({ first, chosen, onPick }: Props) {
  const [q, setQ] = useState(first);
  const found = useDiscountShoppers(q);
  const items = found.data?.items;
  return (
    <div className="grid gap-2">
      <DebouncedSearch value={q} onCommit={setQ} label="Search shoppers by name, email, phone or address" placeholder="Name, email, phone or address" />
      {found.error ? (
        <p role="alert" className="text-xs text-danger">
          {errorMessage(found.error)}
        </p>
      ) : !items ? (
        <ShopperSkeleton />
      ) : items.length === 0 ? (
        <p className="py-3 text-sm text-muted-foreground">
          {q ? "No shopper with an account matches. They need an account on the store to be given a code." : "No shoppers with an account yet."}
        </p>
      ) : (
        <div role="radiogroup" aria-label="Shoppers" aria-busy={found.isFetching || undefined} data-answers className="grid max-h-80 gap-2 overflow-y-auto">
          {items.map((p) => (
            <AnswerRow key={p.id} answer={{ value: p.id, label: p.name || p.email, hint: detail(p) || undefined, icon: UserRound }} on={chosen?.id === p.id} multi={false} onPick={() => onPick(p)} />
          ))}
        </div>
      )}
    </div>
  );
}

/** Three shopper rows while they come. */
function ShopperSkeleton() {
  return (
    <div role="status" aria-label="Finding shoppers" className="grid gap-2">
      {Array.from({ length: 3 }, (_, i) => (
        <div key={i} className="flex min-h-14 items-center gap-3 border border-border px-3 py-2.5">
          <Skeleton className="size-9 shrink-0" />
          <div className="grid flex-1 gap-1.5">
            <Skeleton className={`h-3.5 ${skeletonWidth(i)} max-w-48`} />
            <Skeleton className={`h-3 ${skeletonWidth(i + 3)}`} />
          </div>
        </div>
      ))}
    </div>
  );
}

type FieldProps = {
  person: CodePerson | null;
  error?: string;
  onChange: (p: CodePerson | null) => void;
};

/** A made code's shopper on its form: who it is kept for, a way to choose or change them, and Let anyone use it. */
export function ShopperField({ person, error, onChange }: FieldProps) {
  const [choosing, setChoosing] = useState(false);
  return (
    <div className="grid gap-2">
      <p className="text-sm text-foreground">Only for one shopper</p>
      <p className="text-xs text-muted-foreground">
        {!person
          ? "Anyone can use it."
          : person.hidden
            ? "Kept for one shopper. Only owners, admins and operations see who."
            : person.gone
            ? "The shopper it was kept for is no longer in People, so no one can use it. Choose someone, or let anyone use it."
            : `Only ${person.name || person.email} can use it, signed in as ${person.email}.`}
      </p>
      {error ? (
        <p role="alert" className="text-xs text-danger">
          {error}
        </p>
      ) : null}
      {choosing ? (
        <ShopperChoices
          first=""
          chosen={person}
          onPick={(p) => {
            onChange(p);
            setChoosing(false);
          }}
        />
      ) : null}
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" className="h-11 w-fit gap-2 px-4 sm:h-9" aria-expanded={choosing} onClick={() => setChoosing((c) => !c)}>
          <UserCheck aria-hidden strokeWidth={1.5} />
          {choosing ? "Close the list" : person ? "Choose someone else" : "Choose a shopper"}
        </Button>
        {person ? (
          <Button type="button" variant="ghost" className="h-11 w-fit gap-2 px-4 sm:h-9" onClick={() => onChange(null)}>
            <Users aria-hidden strokeWidth={1.5} />
            Let anyone use it
          </Button>
        ) : null}
      </div>
    </div>
  );
}
