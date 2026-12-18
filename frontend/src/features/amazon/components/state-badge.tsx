import { CircleAlert, CircleCheck, CircleSlash } from "lucide-react";

import { StateMark, type Tone } from "@/components/shared/state-mark";

import type { AmazonState } from "../api/schemas";
import { STATE_TEXT } from "../lib/text";

const ICON = { match: CircleCheck, differs: CircleAlert, not_on_amazon: CircleSlash } as const;
const TONE: Record<AmazonState, Tone> = { match: "good", differs: "bad", not_on_amazon: "off" };

/** A state with an icon and a word, never colour alone. */
export function StateBadge({ state, className }: { state: AmazonState; className?: string }) {
  return (
    <StateMark icon={ICON[state]} tone={TONE[state]} className={className}>
      {STATE_TEXT[state]}
    </StateMark>
  );
}
