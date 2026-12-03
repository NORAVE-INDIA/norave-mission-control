import type { BatchAction, BatchState } from "../api/schemas";

const STATE_WORDS: Record<BatchState, string> = {
  planned: "Planned",
  open: "Open",
  closed: "Closed",
  being_made: "Being made",
  ready: "Ready",
  dispatched: "Dispatched",
  called_off: "Called off",
};

/** A batch state as the screens say it. */
export function stateLabel(state: BatchState): string {
  return STATE_WORDS[state];
}

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];

/** A day sent as YYYY-MM-DD, in words: 30 Nov 2026. */
export function dayLabel(day: string): string {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day);
  const month = m ? MONTHS[Number(m[2]) - 1] : undefined;
  return m && month ? `${Number(m[3])} ${month} ${m[1]}` : day;
}

/** The dispatch clock in words: days left, today, or days late. Done batches say so. */
export function clockText(days: number, state: BatchState): string {
  if (state === "dispatched") return "Dispatched";
  if (state === "called_off") return "Called off";
  if (days === 0) return "Due today";
  if (days < 0) return `${-days} ${-days === 1 ? "day" : "days"} late`;
  return `${days} ${days === 1 ? "day" : "days"} left`;
}

/** How many are reserved, as a short line. */
export function reservedText(held: number, pieces: number): string {
  return `${held} of ${pieces} reserved`;
}

/** The button words of each action. */
export const ACTION_WORDS: Record<BatchAction, string> = {
  edit: "Edit",
  open: "Open reservations",
  close: "Close reservations",
  go_ahead: "Go ahead",
  extend: "New dispatch date",
  call_off: "Call off",
  arrive: "Batch arrived",
  dispatch: "Mark dispatched",
};

/** A size of the product, in words. */
export function sizeLabel(size: string, colour: string): string {
  return [size, colour].filter(Boolean).join(", ") || "One size";
}

/** Today in IST as YYYY-MM-DD, plus n days, for the date fields. */
export function istDay(n = 0, now = new Date()): string {
  const ist = new Date(now.getTime() + (5 * 60 + 30) * 60_000);
  ist.setUTCDate(ist.getUTCDate() + n);
  return ist.toISOString().slice(0, 10);
}

/** A count box's number: whole digits only, anything else (empty, "5a") is 0. */
export function countOf(text: string | undefined): number {
  const t = (text ?? "").trim();
  return /^\d+$/.test(t) ? Number(t) : 0;
}

/**
 * Count arrival by scanning (S17): the form's counts after one scanned piece of size i (or one taken off, step -1).
 * While the form still holds its untouched reserved numbers, counting starts every size from 0; numbers the person
 * typed are kept and the scan adds to them. Never below 0.
 */
export function scanArrival(values: readonly string[], held: readonly number[], i: number, step: 1 | -1 = 1): number[] {
  const untouched = arrivalUntouched(values, held);
  const counts = values.map((v) => (untouched ? 0 : countOf(v)));
  counts[i] = Math.max(0, counts[i] + step);
  return counts;
}

/** Whether the form still holds its untouched reserved numbers, so the first scan starts every size from 0. */
export function arrivalUntouched(values: readonly string[], held: readonly number[]): boolean {
  return values.every((v, j) => countOf(v) === held[j] && (v ?? "").trim() !== "");
}
