"use client";

import { Aperture, ArrowLeft, Plus, Sparkles, Tag, Trash2, X } from "lucide-react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";

import { TitleIcon } from "@/components/shared/title-icon";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { EmptyState } from "@/components/shared/empty-state";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { WhichSide } from "@/components/shared/which-side";
import { Reveal } from "@/components/shared/reveal";
import { Button, buttonVariants } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { useSession } from "@/features/auth/components/session-provider";
import { ApiError, errorMessage } from "@/lib/api/client";
import { formatPaise } from "@/lib/money";
import { cn } from "@/lib/utils";

import { MAX_LINE, MAX_PINS, MAX_TITLE, useDeleteLook, useLook, useSetPins, useUpdateLook, type Look, type LookPin } from "../api/looks";
import { type PieceIdea, useAiReady, usePieceIdeas } from "../api/ai";
import { round4, toPinInput } from "../lib/look-pins";
import { AddProductsDialog } from "./add-products-dialog";
import { LookCanvas } from "./look-canvas";
import { CloserPhotos, SceneFrame } from "./look-scene";
import { PieceIdeasPanel } from "./piece-ideas";

const BUTTON = "h-11 px-4 sm:h-9";
const SAVE_DELAY = 400;

/** Loading look of the editor: the photo and the fields beside it. */
export function LookEditorSkeleton() {
  return (
    <div aria-busy aria-label="Loading the look" className="grid gap-6 lg:grid-cols-[minmax(0,32rem)_minmax(0,1fr)]">
      <Skeleton className="aspect-[2/3] w-full" />
      <div className="flex flex-col gap-5">
        {Array.from({ length: 4 }, (_, i) => (
          <div key={i} className="flex flex-col gap-2">
            <Skeleton className="h-3 w-24" />
            <Skeleton className={cn("h-9", skeletonWidth(i))} />
          </div>
        ))}
      </div>
    </div>
  );
}

type Place = { x: number; y: number };

function PinRow({ pin, number, selected, canEdit, onSelect, onRemove }: { pin: LookPin; number: number; selected: boolean; canEdit: boolean; onSelect: (id: string) => void; onRemove: (id: string) => void }) {
  return (
    <li className={cn("flex min-h-11 items-center gap-2 border-b border-border px-3 py-1.5 last:border-b-0", selected && "bg-surface")}>
      <button type="button" onClick={() => onSelect(pin.product_id)} aria-pressed={selected} className="flex min-w-0 flex-1 items-center gap-3 text-left outline-none focus-visible:underline">
        <span className="flex size-6 shrink-0 items-center justify-center rounded-full border border-foreground text-xs tabular-nums">{number}</span>
        <span className="min-w-0">
          <span className="block truncate text-sm text-foreground">{pin.name}</span>
          <span className="block truncate text-xs text-muted-foreground">{pin.price_paise !== null ? formatPaise(pin.price_paise) : "No price yet"}{pin.on_store ? "" : ", not on the store"}</span>
        </span>
      </button>
      {canEdit ? (
        <Button type="button" variant="ghost" size="icon" aria-label={`Remove ${pin.name} from this look`} onClick={() => onRemove(pin.product_id)} className="size-11 sm:size-9">
          <X aria-hidden strokeWidth={1.5} />
        </Button>
      ) : null}
    </li>
  );
}

type LookTextProps = { label: string; hint: string; value: string; max: number; disabled: boolean; onSave: (next: string, failed: (message: string) => void) => void };

/** One line of a look's words, saved when the person leaves it. Keyed by the saved words, so a save never touches another field. */
function LookText({ label, hint, value, max, disabled, onSave }: LookTextProps) {
  const id = useId();
  const [text, setText] = useState(value);
  const [error, setError] = useState<string | undefined>();
  const save = () => {
    const next = text.trim();
    if (next === value) return;
    setError(undefined);
    onSave(next, setError);
  };
  return (
    <FormField id={id} label={label} error={error} hint={<>{hint} <LetterCount n={[...text.trim()].length} max={max} /></>}>
      <Input {...fieldProps(id, error, true)} value={text} maxLength={max} disabled={disabled} onChange={(e) => setText(e.target.value)} onBlur={save} onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()} />
    </FormField>
  );
}

/** The look's title, line, side and switch, saved as they change. */
function LookDetails({ look, canEdit, onProblem }: { look: Look; canEdit: boolean; onProblem: (m: string | null) => void }) {
  const switchId = useId();
  const update = useUpdateLook(look.id);
  const sideId = useId();
  const [sideError, setSideError] = useState<string | undefined>();
  const saveSide = (side: Look["side"]) => {
    setSideError(undefined);
    update.mutate({ side }, { onError: (e) => setSideError(errorMessage(e)) });
  };
  const scene = look.kind === "scene";
  const toggle = (visible: boolean) => {
    onProblem(null);
    update.mutate({ visible }, { onError: (e) => onProblem(`That did not save. ${errorMessage(e)}`) });
  };
  const blocked = !look.visible && !look.can_show;
  return (
    <div className="flex flex-col gap-5">
      <LookText key={`title ${look.title}`} label="Title" hint="Shown with the look on the store. You can leave it empty." value={look.title} max={MAX_TITLE} disabled={!canEdit} onSave={(title, failed) => update.mutate({ title }, { onError: (e) => failed(errorMessage(e)) })} />
      <Reveal show={look.side !== "men"} className="-mx-1 px-1">
        <LookText key={`line ${look.line}`} label="A line under the title" hint="One short thought about the moment, on the women's side. You can leave it empty." value={look.line} max={MAX_LINE} disabled={!canEdit} onSave={(line, failed) => update.mutate({ line }, { onError: (e) => failed(errorMessage(e)) })} />
      </Reveal>
      <div className="grid gap-1.5">
        <span className="text-sm font-medium text-foreground">Whose Lookbook</span>
        {scene ? null : <WhichSide label="Whose Lookbook the look is in" value={look.side} disabled={!canEdit || update.isPending} describedBy={sideId} onChange={saveSide} />}
        <p id={sideId} className={cn("text-xs text-pretty", sideError ? "text-danger" : "text-muted-foreground")}>
          {sideError ?? (scene ? "The women's. A whole scene shows only there, the men's takes models cut out for the runway." : "Every piece tagged must be made for that side. Until the women's side is open, the store shows the men's.")}
        </p>
      </div>
      <div className="flex flex-col gap-1.5">
        <div className="flex items-center gap-3">
          <Switch id={switchId} checked={look.visible} disabled={!canEdit || update.isPending || blocked} onCheckedChange={toggle} aria-describedby={`${switchId}-note`} />
          <label htmlFor={switchId} className="text-sm font-medium text-foreground">
            Show this look on the store
          </label>
        </div>
        <p id={`${switchId}-note`} className="text-xs text-muted-foreground">
          {look.reason || (look.visible ? "Shoppers see this look now." : "Hidden. Shoppers do not see it.")}
        </p>
      </div>
    </div>
  );
}

/** One look: its photo with pins, its title and its switch. Every change is live at once. */
export function LookEditor({ id }: { id: string }) {
  const router = useRouter();
  const { can } = useSession();
  const canEdit = can("content.edit");
  const query = useLook(id);
  const setPins = useSetPins(id);
  const del = useDeleteLook();
  const ready = useAiReady(canEdit).data?.ready ?? false;
  const ask = usePieceIdeas(`/looks/${encodeURIComponent(id)}/pin-ideas`);
  const [local, setLocal] = useState<LookPin[] | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [pending, setPending] = useState<Place | null>(null);
  const [problem, setProblem] = useState<string | null>(null);
  const [asking, setAsking] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const latest = useRef(0);
  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );

  const look = query.data;
  const saved = look?.pins;
  const pins = useMemo(() => local ?? saved ?? [], [local, saved]);
  const { mutate } = setPins;

  /** Saves pins after a short pause, so a run of arrow keys or a drag is one save. The page shows them at once. */
  const commit = useCallback(
    (next: LookPin[], wait: number) => {
      setProblem(null);
      setLocal(next);
      const mine = ++latest.current;
      if (timer.current) clearTimeout(timer.current);
      timer.current = setTimeout(() => {
        mutate(toPinInput(next), {
          onError: (e) => setProblem(`The pins were not saved. ${errorMessage(e)}`),
          onSettled: () => {
            if (latest.current === mine) setLocal(null);
          },
        });
      }, wait);
    },
    [mutate],
  );

  const onMove = useCallback((next: LookPin[], final: boolean) => (final ? commit(next, SAVE_DELAY) : setLocal(next)), [commit]);
  const onRemove = useCallback((pid: string) => commit(pins.filter((p) => p.product_id !== pid), 0), [commit, pins]);
  const onAdd = useCallback(
    (at: Place) => {
      if (pins.length >= MAX_PINS) {
        setProblem(`A look can tag at most ${MAX_PINS} products. Remove a pin to add another.`);
        return;
      }
      setSelected(null);
      setPending(at);
      setAsking(true);
    },
    [pins.length],
  );
  const onPick = (ids: string[]) => {
    const at = pending ?? { x: 0.5, y: 0.5 };
    setProblem(null);
    mutate(toPinInput([...pins, { product_id: ids[0], ...at }]), {
      onSuccess: (saved) => setSelected(saved.pins.at(-1)?.product_id ?? null),
      onError: (e) => setProblem(`The product was not tagged. ${errorMessage(e)}`),
      onSettled: () => setPending(null),
    });
  };
  /** An AI idea lands where the AI saw the piece, selected so it can be dragged into place. */
  const onIdea = (idea: PieceIdea) => {
    setProblem(null);
    mutate(toPinInput([...pins, { product_id: idea.product_id, x: round4(idea.x ?? 0.5), y: round4(idea.y ?? 0.5) }]), {
      onSuccess: () => setSelected(idea.product_id),
      onError: (e) => setProblem(`The product was not tagged. ${errorMessage(e)}`),
    });
  };
  const closePicker = (open: boolean) => {
    setAsking(open);
    if (!open && !setPins.isPending) setPending(null);
  };

  if (query.isPending) return <LookEditorSkeleton />;
  if (!look) {
    const missing = query.error instanceof ApiError && query.error.status === 404;
    return (
      <div className="border border-border">
        <EmptyState
          icon={Aperture}
          title={missing ? "That look was not found" : "The look did not load"}
          text={missing ? "It may have been deleted." : errorMessage(query.error)}
          action={<Link href="/looks" className={cn(buttonVariants({ variant: "outline" }), BUTTON)}>Back to the lookbook</Link>}
        />
      </div>
    );
  }

  const back = look.side === "women" ? "/looks?side=women" : "/looks";
  return (
    <div className="flex flex-col gap-6">
      <div className="flex flex-wrap items-end justify-between gap-3 border-b border-border pb-4">
        <div className="min-w-0">
          <Link href={back} className="inline-flex min-h-11 items-center gap-1.5 text-xs text-muted-foreground underline-offset-4 hover:underline sm:min-h-6">
            <ArrowLeft aria-hidden strokeWidth={1.5} className="size-3.5" />
            {look.side === "women" ? "Back to the women's Lookbook" : "Back to the lookbook"}
          </Link>
          <h1 className="font-display text-2xl text-foreground">{look.title || "Untitled look"}</h1>
        </div>
        {canEdit ? (
          <Button type="button" variant="outline" className={BUTTON} onClick={() => setConfirmDelete(true)}>
            <Trash2 aria-hidden strokeWidth={1.5} />
            Delete look
          </Button>
        ) : null}
      </div>
      <p role="status" aria-live="polite" className={problem ? "border border-danger px-4 py-3 text-sm text-danger" : "sr-only"}>
        {problem ?? (setPins.isPending ? "Saving the pins" : "")}
      </p>
      <div className="grid gap-6 lg:grid-cols-[minmax(0,32rem)_minmax(0,1fr)] lg:items-start">
        <LookCanvas src={look.image_url ?? look.thumb_url} alt={look.alt_text} pins={pins} selected={selected} disabled={!canEdit || setPins.isPending} pending={pending} onAdd={onAdd} onSelect={setSelected} onMove={onMove} onRemove={onRemove} />
        <div className="flex flex-col gap-6">
          <LookDetails look={look} canEdit={canEdit} onProblem={setProblem} />
          <section aria-labelledby="pins-heading" className="flex flex-col gap-2">
            <div className="flex items-baseline justify-between gap-3">
              <h2 id="pins-heading" className="flex items-center gap-2 font-display text-lg text-foreground"><TitleIcon icon={Tag} />Tagged products</h2>
              <span className="text-xs text-muted-foreground tabular-nums">{`${pins.length} of ${MAX_PINS}`}</span>
            </div>
            <p className="text-xs text-muted-foreground">{canEdit ? "Tap the photo where a product is worn to tag it. Drag a pin to move it, or select it and use the arrow keys." : "Only people who edit the store can change the pins."}</p>
            {pins.length === 0 ? (
              <p className="border border-dashed border-border px-4 py-6 text-center text-sm text-muted-foreground">No products tagged yet.</p>
            ) : (
              <ul aria-label="Tagged products" className="border border-border">
                {pins.map((p, i) => (
                  <PinRow key={p.product_id} pin={p} number={i + 1} selected={selected === p.product_id} canEdit={canEdit} onSelect={setSelected} onRemove={onRemove} />
                ))}
              </ul>
            )}
            {canEdit ? (
              <div className="flex flex-wrap gap-2">
                <Button type="button" variant="outline" className={BUTTON} disabled={pins.length >= MAX_PINS || setPins.isPending} onClick={() => onAdd({ x: 0.5, y: 0.5 })}>
                  <Plus aria-hidden strokeWidth={1.5} />
                  Tag a product
                </Button>
                {ready ? (
                  <Button type="button" variant="outline" className={BUTTON} disabled={pins.length >= MAX_PINS || ask.isPending} onClick={() => ask.mutate(pins.map((p) => p.product_id))}>
                    <Sparkles aria-hidden strokeWidth={1.5} />
                    {ask.isPending ? "Finding" : ask.data ? "Find again" : "Find pieces"}
                  </Button>
                ) : null}
              </div>
            ) : null}
            {canEdit ? (
              <PieceIdeasPanel
                pending={ask.isPending}
                error={ask.error}
                ideas={ask.data?.ideas.filter((i) => !pins.some((p) => p.product_id === i.product_id))}
                full={pins.length >= MAX_PINS || setPins.isPending}
                onAdd={onIdea}
                onAgain={() => ask.mutate(pins.map((p) => p.product_id))}
                note="Ideas from AI, read from the photo. Each lands where the piece is worn; drag it if it is off."
              />
            ) : null}
          </section>
          {look.kind === "scene" ? (
            <>
              <SceneFrame look={look} canEdit={canEdit} onProblem={setProblem} />
              <CloserPhotos look={look} canEdit={canEdit} onProblem={setProblem} />
            </>
          ) : null}
        </div>
      </div>
      <AddProductsDialog open={asking} onOpenChange={closePicker} exclude={pins.map((p) => p.product_id)} max={pins.length + 1} onPick={onPick} title="Tag a product" description="Choose the product worn at this spot. It shows with its name and price on the store." alreadyText="Already tagged in this look" side={look.side} />
      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={(o) => !del.isPending && setConfirmDelete(o)}
        title="Delete this look"
        description="The look and its pins are removed and shoppers stop seeing it. The photo stays in the media library."
        confirmLabel="Delete look"
        pendingLabel="Deleting"
        pending={del.isPending}
        destructive
        onConfirm={() => del.mutate(id, { onSuccess: () => { setConfirmDelete(false); router.push(back); }, onError: (e) => { setConfirmDelete(false); setProblem(`The look was not deleted. ${errorMessage(e)}`); } })}
      />
    </div>
  );
}
