"use client";

import { Cake, HandHeart, Heart, Megaphone, PenLine, RefreshCw, Sparkles, type LucideIcon } from "lucide-react";
import { useState } from "react";

import { Answers } from "@/components/shared/question-steps";
import { Button } from "@/components/ui/button";
import { Skeleton, skeletonWidth } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { VoiceButton } from "@/features/ai/components/voice-button";
import { errorMessage } from "@/lib/api/client";

import type { CodeIdea } from "../api/discounts";

/** The most letters said about what a code is for; the server takes the same. */
export const MAX_STORY = 300;

const HINTS: readonly { words: string; icon: LucideIcon }[] = [
  { words: "A friend's birthday", icon: Cake },
  { words: "Our anniversary", icon: Heart },
  { words: "A thank you", icon: HandHeart },
  { words: "A creator's followers", icon: Megaphone },
];

/** Adds words to what is already in the box, within the limit. */
export function addWords(story: string, words: string): string {
  const w = words.trim();
  if (!w) return story;
  return (story.trim() ? `${story.trim()} ${w}` : w).slice(0, MAX_STORY);
}

type StoryProps = {
  label: string;
  story: string;
  onStory: (next: (story: string) => string) => void;
  /** Skip the ideas and go on to type the code. */
  onSelf: () => void;
};

/**
 * What the code is for, typed or said aloud (owner, 9 Dec 2026): a friend's name, an anniversary, a festival. The AI
 * suggests codes from it and the first three answers. "Set it up myself" skips the ideas.
 */
export function StoryQuestion({ label, story, onStory, onSelf }: StoryProps) {
  const [problem, setProblem] = useState("");
  return (
    <div className="grid gap-4">
      <div className="grid gap-2">
        <Textarea
          aria-label={label}
          value={story}
          maxLength={MAX_STORY}
          rows={3}
          placeholder="Riya's birthday, she has shopped with us since the start"
          onChange={(e) => onStory(() => e.target.value)}
          className="rounded-none"
        />
        <div className="flex flex-wrap items-center gap-2">
          <VoiceButton onText={(t) => onStory((s) => addWords(s, t))} onProblem={setProblem} />
          {HINTS.map((h) => (
            <Button key={h.words} type="button" variant="outline" className="h-11 gap-1.5 px-3 text-xs sm:h-9" onClick={() => onStory((s) => addWords(s, h.words))}>
              <h.icon aria-hidden strokeWidth={1.5} className="size-3.5" />
              {h.words}
            </Button>
          ))}
        </div>
        {problem ? (
          <p role="alert" className="text-xs text-danger">
            {problem}
          </p>
        ) : null}
        <p className="text-xs text-muted-foreground">What you say or type goes to the AI only to suggest codes. It is not kept with the code.</p>
      </div>
      <div className="grid gap-1 border-t border-border pt-4">
        <Button type="button" variant="ghost" className="h-11 w-fit gap-2 px-3 sm:h-9" onClick={onSelf}>
          <PenLine aria-hidden strokeWidth={1.5} />
          Set it up myself
        </Button>
        <p className="px-3 text-xs text-muted-foreground">Skip the ideas and type the code yourself.</p>
      </div>
    </div>
  );
}

type IdeasProps = {
  label: string;
  ideas: readonly CodeIdea[] | undefined;
  pending: boolean;
  error: unknown;
  /** The answers changed after these ideas were made. */
  stale: boolean;
  code: string;
  onPick: (code: string) => void;
  onAgain: () => void;
};

/** The AI's code ideas above "Or type your own": a skeleton while they come, a way to ask again, and why one failed. */
export function CodeIdeaPicks({ label, ideas, pending, error, stale, code, onPick, onAgain }: IdeasProps) {
  if (pending) return <CodeIdeasSkeleton />;
  if (error) {
    return (
      <div className="grid gap-2">
        <p role="alert" className="text-sm text-danger">
          {errorMessage(error)}
        </p>
        <Again onAgain={onAgain} words="Try again" />
      </div>
    );
  }
  if (!ideas?.length) return null;
  if (stale) {
    return (
      <div className="flex flex-wrap items-center justify-between gap-2 border border-dashed border-border p-3">
        <p className="text-sm text-muted-foreground">Your answers changed since these ideas.</p>
        <Again onAgain={onAgain} words="Suggest again" />
      </div>
    );
  }
  return (
    <div className="grid gap-2">
      <Answers label={`${label}, ideas`} answers={ideas.map((i) => ({ value: i.code, label: i.code, hint: i.why || undefined, icon: Sparkles }))} picked={[code]} onPick={onPick} />
      <Again onAgain={onAgain} words="Suggest others" />
    </div>
  );
}

function Again({ onAgain, words }: { onAgain: () => void; words: string }) {
  return (
    <Button type="button" variant="ghost" className="h-11 w-fit gap-2 px-3 sm:h-9" onClick={onAgain}>
      <RefreshCw aria-hidden strokeWidth={1.5} />
      {words}
    </Button>
  );
}

/** Three answer rows while the ideas come. */
export function CodeIdeasSkeleton() {
  return (
    <div role="status" aria-label="Finding codes" className="grid gap-2">
      {Array.from({ length: 3 }, (_, i) => (
        <div key={i} className="flex min-h-14 items-center gap-3 border border-border px-3 py-2.5">
          <Skeleton className="size-9 shrink-0" />
          <div className="grid flex-1 gap-1.5">
            <Skeleton className={`h-3.5 ${skeletonWidth(i * 2)} max-w-40`} />
            <Skeleton className={`h-3 ${skeletonWidth(i * 2 + 1)}`} />
          </div>
          <Skeleton className="size-5 shrink-0 rounded-full" />
        </div>
      ))}
    </div>
  );
}
