"use client";

import { Aperture, FlaskConical, Flag, Package, Search, Ticket, type LucideIcon } from "lucide-react";
import Link from "next/link";
import { useId, useState } from "react";

import { PxSelect } from "@/components/shared/px-select";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useCollections } from "@/features/catalog/api/collection-hooks";
import { useProducts } from "@/features/catalog/api/hooks";
import { DEFAULT_FILTERS } from "@/features/catalog/lib/product-filters";
import { ApiError, errorMessage } from "@/lib/api/client";
import { env } from "@/lib/env";
import { cn } from "@/lib/utils";

import { type AiField, type Bot, type BotTest, useTestBot } from "../api/bots";

/** Bots that write from a whole record are tried where that record is, not here: their words and the page to open. */
const TRIED_ELSEWHERE: Record<string, { words: string; href: string; page: string; icon: LucideIcon }> = {
  // The Campaign image bot (15b) writes from a whole campaign.
  campaign_image: {
    words: "This bot writes from a whole campaign: its title, offer and pieces. Try it on one: open a campaign and press Write the image prompt. Save the words here first.",
    href: "/campaigns",
    page: "Open Campaigns",
    icon: Flag,
  },
  // The Code ideas bot (7a) writes from the first answers of a new code and what it is for.
  code_ideas: {
    words: "This bot suggests codes from the first answers of a new code and what it is for. Try it there: start a new code, say what it is for and press Suggest codes. Save the words here first.",
    href: "/discounts",
    page: "Open Discounts",
    icon: Ticket,
  },
  // The Wear it with ideas bot (U4) chooses from a whole product and the pieces on the store.
  wear_with_ideas: {
    words: "This bot suggests pieces to wear with a product, from the pieces on the store. Try it on one: open a product and press Suggest with AI under Wear it with. Save the words here first.",
    href: "/products",
    page: "Open Products",
    icon: Package,
  },
  // The Look pieces bot (U4) reads a look's photo.
  look_pieces: {
    words: "This bot finds the store's pieces in a look's photo and where to pin each one. Try it on one: open a look in the Lookbook and press Find pieces. Save the words here first.",
    href: "/looks",
    page: "Open the Lookbook",
    icon: Aperture,
  },
  // The Shop search bot (owner, 10 Dec 2026) reads what shoppers type or say in the store's search.
  shop_search: {
    words: "This bot reads a long search in the store, typed or spoken, like black boots for a wedding in size 9. Try it there: save the words here first, then search in the store. The store takes new words within five minutes.",
    href: `${env.NEXT_PUBLIC_STORE_URL}/search`,
    page: "Open the store's search",
    icon: Search,
  },
};

/** Whether a bot is tried on its own page instead of here. */
export const triedElsewhere = (key: string) => key in TRIED_ELSEWHERE;

/** Where a bot that writes from a whole record is tried. */
export function ElsewhereBotTest({ botKey }: { botKey: string }) {
  const at = TRIED_ELSEWHERE[botKey];
  if (!at) return null;
  return (
    <section aria-labelledby="elsewhere-bot-test" className="grid content-start gap-3 border border-border bg-background p-4 sm:p-5">
      <h2 id="elsewhere-bot-test" className="flex items-center gap-2 font-display text-lg text-foreground">
        <FlaskConical aria-hidden strokeWidth={1.5} className="size-4 text-muted-foreground" />
        Test
      </h2>
      <p className="text-sm text-muted-foreground">{at.words}</p>
      <Link href={at.href} className={cn(buttonVariants({ variant: "outline" }), "h-11 w-fit gap-2 sm:h-9")}>
        <at.icon aria-hidden strokeWidth={1.5} />
        {at.page}
      </Link>
    </section>
  );
}

/** Whether a bot reworks a field's words (the word bots) or writes search words for a product or collection. */
export const isWordBot = (key: string) => key.startsWith("words_");

/** What the search bots can be tried on: products for product_seo, collections for collection_seo, either for the rest. */
function sampleKinds(key: string): ("product" | "collection")[] {
  if (key === "product_seo") return ["product"];
  if (key === "collection_seo") return ["collection"];
  return ["product", "collection"];
}

type Props = { bot: Bot; prompt: string; fields: AiField[] };

/**
 * Test a bot (Phase D, Df, after Ardoise's bot chat): fill its variables, choose what it works on, and run it with the
 * words in the box now, saved or not. The answer is shown with the house rules it still breaks. Nothing is saved.
 */
export function BotTestPanel({ bot, prompt, fields }: Props) {
  const id = useId();
  const test = useTestBot(bot.key);
  const words = isWordBot(bot.key);
  // Left empty, a variable takes its real value on the server (for {max}, the chosen field's own limit); only values
  // typed here are sent.
  const [vars, setVars] = useState<Record<string, string>>({});
  const [field, setField] = useState(fields.find((f) => f.key === "site.footer.note")?.key ?? fields[0]?.key ?? "");
  const [text, setText] = useState("");
  const kinds = sampleKinds(bot.key);
  const [kind, setKind] = useState(kinds[0]);
  const [sample, setSample] = useState("");
  // shortcut: the 100 most recently changed products are offered, enough for a small catalog; add search past that.
  const products = useProducts({ ...DEFAULT_FILTERS, size: 100 }, !words && kinds.includes("product"));
  const collections = useCollections("live", "", !words && kinds.includes("collection"));
  const items =
    kind === "product"
      ? (products.data?.items ?? []).map((p) => ({ value: p.id, label: p.name }))
      : (collections.data?.items ?? []).map((c) => ({ value: c.id, label: c.name }));
  const run = () => {
    const body: BotTest = { prompt, vars: Object.fromEntries(Object.entries(vars).filter(([, v]) => v.trim())) };
    if (words) Object.assign(body, { field, text });
    else Object.assign(body, kind === "product" ? { product_id: sample } : { collection_id: sample });
    test.mutate(body);
  };
  const fieldErrors = test.error instanceof ApiError ? test.error.fields ?? {} : {};
  const result = test.data;
  return (
    <section aria-labelledby={`${id}-title`} className="grid content-start gap-4 border border-border bg-background p-4 sm:p-5">
      <header className="grid gap-1">
        <h2 id={`${id}-title`} className="flex items-center gap-2 font-display text-lg text-foreground">
          <FlaskConical aria-hidden strokeWidth={1.5} className="size-4 text-muted-foreground" />
          Test
        </h2>
        <p className="text-sm text-muted-foreground">Runs the words in the box now, saved or not. Nothing is saved and nothing reaches the store.</p>
      </header>

      {bot.vars.length ? (
        <fieldset className="grid gap-3 sm:grid-cols-2">
          <legend className="mb-1 text-xs tracking-[0.18em] text-muted-foreground uppercase">Variables, empty for the real value</legend>
          {bot.vars.map((v) => (
            <div key={v.name} className="grid gap-1">
              <Label htmlFor={`${id}-${v.name}`} className="font-mono text-xs">{`{${v.name}}`}</Label>
              <Input id={`${id}-${v.name}`} value={vars[v.name] ?? ""} placeholder={v.name === "max" ? String(fields.find((f) => f.key === field)?.max ?? v.usual) : v.usual} maxLength={5} inputMode="numeric" onChange={(e) => setVars((old) => ({ ...old, [v.name]: e.target.value }))} className="h-11 text-base sm:h-9 sm:text-sm" />
            </div>
          ))}
        </fieldset>
      ) : null}

      {words ? (
        <div className="grid gap-3">
          <div className="grid gap-1">
            <Label htmlFor={`${id}-field`}>Field</Label>
            <PxSelect id={`${id}-field`} value={field} onChange={setField} items={fields.map((f) => ({ value: f.key, label: f.what.charAt(0).toUpperCase() + f.what.slice(1), description: `Up to ${f.max} letters` }))} className="h-11 w-full sm:h-9" contentClassName="max-h-80" />
          </div>
          <div className="grid gap-1">
            <Label htmlFor={`${id}-text`}>Words to try it on</Label>
            <Textarea id={`${id}-text`} value={text} rows={3} maxLength={6000} aria-invalid={!!fieldErrors.text} onChange={(e) => setText(e.target.value)} className="text-base sm:text-sm" />
          </div>
        </div>
      ) : (
        <div className="grid gap-3 sm:grid-cols-[minmax(0,10rem)_minmax(0,1fr)]">
          {kinds.length > 1 ? (
            <div className="grid gap-1">
              <Label htmlFor={`${id}-kind`}>Try it on</Label>
              <PxSelect id={`${id}-kind`} value={kind} onChange={(k) => { setKind(k as typeof kind); setSample(""); }} items={[{ value: "product", label: "A product" }, { value: "collection", label: "A collection" }]} className="h-11 w-full sm:h-9" />
            </div>
          ) : null}
          <div className="grid gap-1 sm:col-start-2">
            <Label htmlFor={`${id}-sample`}>{kind === "product" ? "Product" : "Collection"}</Label>
            <PxSelect id={`${id}-sample`} value={sample} onChange={setSample} items={items} placeholder={kind === "product" ? "Choose a product" : "Choose a collection"} invalid={!!fieldErrors.sample} className="h-11 w-full sm:h-9" contentClassName="max-h-80" />
          </div>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-3">
        <Button type="button" className="h-11 gap-2 sm:h-9" disabled={test.isPending || !prompt.trim() || (words ? !text.trim() || !field : !sample)} onClick={run}>
          <FlaskConical aria-hidden strokeWidth={1.5} className="size-4" />
          {test.isPending ? "Running" : "Run test"}
        </Button>
        <p role="status" className="text-sm text-danger">
          {test.error ? Object.values(fieldErrors)[0] || errorMessage(test.error) : ""}
        </p>
      </div>

      {result && !test.isPending ? (
        <div className="grid gap-3 border-t border-border pt-4" aria-live="polite">
          <p className="text-xs tracking-[0.18em] text-muted-foreground uppercase">Answer</p>
          {words ? (
            <p className="text-sm whitespace-pre-wrap text-foreground">{result.text}</p>
          ) : (
            <div className="grid gap-1">
              <p className="text-base text-foreground">{result.title}</p>
              <p className="text-sm text-muted-foreground">{result.description}</p>
            </div>
          )}
          {result.problems.length ? (
            <ul className="grid gap-1 text-sm text-danger">
              {result.problems.map((p) => (
                <li key={p}>{p}</li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-muted-foreground">Keeps every house rule.</p>
          )}
        </div>
      ) : null}
    </section>
  );
}
