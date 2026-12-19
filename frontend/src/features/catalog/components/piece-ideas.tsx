"use client";

import { Plus } from "lucide-react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";

import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { errorMessage } from "@/lib/api/client";
import { duration, ease, easeInOut } from "@/lib/motion";
import { cn } from "@/lib/utils";

import type { PieceIdea } from "../api/ai";

const BUTTON = "h-11 gap-2 px-4 sm:h-9";

type IdeasProps = { ideas: PieceIdea[]; full: boolean; onAdd: (idea: PieceIdea) => void };

/** The AI's ideas, each added with a tap. The list is four at most, so each row animates on its own. */
function Ideas({ ideas, full, onAdd }: IdeasProps) {
  const reduce = useReducedMotion();
  return (
    <ul aria-label="Ideas from AI" className="grid gap-2">
      <AnimatePresence initial={false}>
        {ideas.map((idea) => (
          <motion.li
            key={idea.product_id}
            layout={!reduce}
            initial={{ opacity: 0, y: reduce ? 0 : 6 }}
            animate={{ opacity: 1, y: 0, transition: { duration: duration.base, ease } }}
            exit={{ opacity: 0, transition: { duration: duration.fast, ease: easeInOut } }}
            className="flex flex-wrap items-center gap-3 border border-dashed border-border p-3"
          >
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium text-foreground">{idea.name}</p>
              {idea.why ? <p className="text-xs text-muted-foreground">{idea.why}</p> : null}
            </div>
            <Button type="button" variant="outline" className="h-11 shrink-0 gap-1.5 px-3 sm:h-9" disabled={full} aria-label={`Add ${idea.name}`} onClick={() => onAdd(idea)}>
              <Plus aria-hidden strokeWidth={1.5} className="size-4" />
              Add
            </Button>
          </motion.li>
        ))}
      </AnimatePresence>
    </ul>
  );
}

/** While the ideas come: rows like the ideas, at varied widths. */
export function IdeasSkeleton() {
  return (
    <div aria-busy aria-label="Finding ideas" className="grid gap-2">
      {[0, 1, 2].map((i) => (
        <div key={i} className="grid gap-1.5 border border-dashed border-border p-3">
          <Skeleton className={cn("h-4", skeletonWidth(i))} />
          <Skeleton className={cn("h-3", skeletonWidth(i + 3))} />
        </div>
      ))}
    </div>
  );
}

type Props = {
  pending: boolean;
  error: unknown;
  /** The ideas not added yet; undefined before the AI was asked. */
  ideas: PieceIdea[] | undefined;
  full: boolean;
  onAdd: (idea: PieceIdea) => void;
  onAgain: () => void;
  /** Said under the ideas: where they come from and what to do next. */
  note: string;
};

/**
 * AI piece ideas (U4), for Wear it with and a look's pins: a skeleton while they come, the ideas with Add, why a call
 * failed with Try again, and a plain line when there is nothing more to suggest. Each state fades into the next.
 */
export function PieceIdeasPanel({ pending, error, ideas, full, onAdd, onAgain, note }: Props) {
  const fade = { initial: { opacity: 0 }, animate: { opacity: 1, transition: { duration: duration.base, ease } }, exit: { opacity: 0, transition: { duration: duration.fast, ease: easeInOut } } };
  return (
    <AnimatePresence mode="wait" initial={false}>
      {pending ? (
        <motion.div key="wait" {...fade}>
          <IdeasSkeleton />
        </motion.div>
      ) : error ? (
        <motion.div key="failed" role="alert" {...fade} className="flex flex-wrap items-center justify-between gap-2">
          <p className="text-sm text-danger">{errorMessage(error)}</p>
          <Button type="button" variant="outline" className={BUTTON} onClick={onAgain}>
            Try again
          </Button>
        </motion.div>
      ) : ideas ? (
        <motion.div key="ideas" {...fade} className="grid gap-2">
          {ideas.length ? (
            <>
              <Ideas ideas={ideas} full={full} onAdd={onAdd} />
              <p className="text-xs text-muted-foreground">{note}</p>
            </>
          ) : (
            <p className="text-sm text-muted-foreground">No more ideas. Add pieces from the list instead.</p>
          )}
        </motion.div>
      ) : null}
    </AnimatePresence>
  );
}
