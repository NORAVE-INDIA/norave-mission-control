"use client";

import { Popover } from "@base-ui/react/popover";
import { CalendarDays, ChevronLeft, ChevronRight } from "lucide-react";
import { AnimatePresence, domAnimation, LazyMotion } from "motion/react";
import { type KeyboardEvent, useEffect, useRef, useState } from "react";

import { cn } from "@/lib/utils";

import { ExpandingPopup } from "./dropdown/expanding-popup";
import { dropdownSurface } from "./dropdown/surface";

const MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const WEEK = ["Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"];
const DAY = /^\d{4}-\d{2}-\d{2}$/;

/** A "2026-12-02" day as a UTC date, so no time zone moves it. */
function dateOf(day: string): Date {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(Date.UTC(y, m - 1, d));
}

function dayOf(d: Date): string {
  return d.toISOString().slice(0, 10);
}

export function addDays(day: string, n: number): string {
  const d = dateOf(day);
  d.setUTCDate(d.getUTCDate() + n);
  return dayOf(d);
}

function addMonths(day: string, n: number): string {
  const d = dateOf(day);
  const want = d.getUTCDate();
  d.setUTCDate(1);
  d.setUTCMonth(d.getUTCMonth() + n);
  const last = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 0)).getUTCDate();
  d.setUTCDate(Math.min(want, last));
  return dayOf(d);
}

/** Today in IST, the house's day. */
export function todayIst(now = new Date()): string {
  return dayOf(new Date(now.getTime() + 5.5 * 3600_000));
}

/** "12 Dec 2026" from a "2026-12-12" day. */
export function dayLabel(day: string): string {
  if (!DAY.test(day)) return "";
  const d = dateOf(day);
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()].slice(0, 3)} ${d.getUTCFullYear()}`;
}

/** The weeks of a month, Monday first; days of the months around it fill the gaps. */
export function monthGrid(month: string): string[][] {
  const first = dateOf(`${month.slice(0, 7)}-01`);
  const lead = (first.getUTCDay() + 6) % 7;
  let day = addDays(dayOf(first), -lead);
  const weeks: string[][] = [];
  do {
    const week: string[] = [];
    for (let i = 0; i < 7; i++) {
      week.push(day);
      day = addDays(day, 1);
    }
    weeks.push(week);
  } while (day.slice(0, 7) === month.slice(0, 7));
  return weeks;
}

type DateFieldProps = {
  id?: string;
  /** The day as "2026-12-02", or "" for none. */
  value: string;
  onChange: (day: string) => void;
  /** Names the field for screen readers when no visible label is tied to `id`. */
  label: string;
  /** Earliest and latest day that can be chosen, as "2026-12-02". */
  min?: string;
  max?: string;
  placeholder?: string;
  /** Offer Clear, for a field that may be left empty (a filter). */
  clearable?: boolean;
  disabled?: boolean;
  invalid?: boolean;
  describedBy?: string;
  className?: string;
};

/**
 * The one date field, in Mission Control's own look (never the browser's date box): a button like the Pixel Select
 * that grows into a month, Monday first. Arrow keys move a day or a week, Page Up and Down a month, Home and End the
 * week's ends, Enter picks, Esc closes. Days outside min and max cannot be picked.
 */
export function DateField({ id, value, onChange, label, min, max, placeholder, clearable, disabled, invalid, describedBy, className }: DateFieldProps) {
  const [open, setOpen] = useState(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const shown = DAY.test(value) ? dayLabel(value) : "";
  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger
        ref={triggerRef}
        id={id}
        disabled={disabled}
        aria-label={`${label}: ${shown || "not set"}. Choose a day`}
        aria-invalid={invalid || undefined}
        aria-describedby={describedBy}
        className={cn(
          "group flex h-11 w-full min-w-0 items-center gap-2 rounded-lg border border-input bg-transparent pr-2.5 pl-3 text-left text-base outline-none select-none sm:h-9 sm:text-sm",
          "transition-colors duration-(--duration-fast) ease-(--ease-soft) hover:border-border-strong",
          "focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 data-popup-open:border-ring",
          "disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20",
          className,
        )}
      >
        <span className={cn("min-w-0 flex-1 truncate tabular-nums", !shown && "text-muted-foreground")}>{shown || placeholder || "Choose a day"}</span>
        <CalendarDays aria-hidden strokeWidth={1.5} className="size-4 shrink-0 text-muted-foreground" />
      </Popover.Trigger>
      <LazyMotion features={domAnimation}>
        <AnimatePresence>
          {open ? (
            <Popover.Portal keepMounted key="date-field">
              <Popover.Positioner side="bottom" align="start" sideOffset={6} collisionPadding={12} className="z-50">
                <ExpandingPopup triggerRef={triggerRef} className={cn(dropdownSurface, "w-[min(20rem,calc(100vw-1.5rem))] overflow-hidden p-3")}>
                  <Popover.Title className="sr-only">{label}</Popover.Title>
                  <Month
                    value={value}
                    min={min}
                    max={max}
                    clearable={clearable}
                    onPick={(day) => {
                      onChange(day);
                      setOpen(false);
                      triggerRef.current?.focus();
                    }}
                  />
                </ExpandingPopup>
              </Popover.Positioner>
            </Popover.Portal>
          ) : null}
        </AnimatePresence>
      </LazyMotion>
    </Popover.Root>
  );
}

type MonthProps = { value: string; min?: string; max?: string; clearable?: boolean; onPick: (day: string) => void };

/** One month to pick a day from, opened at the chosen day (or today). */
function Month({ value, min, max, clearable, onPick }: MonthProps) {
  const today = todayIst();
  const outside = (day: string) => (min ? day < min : false) || (max ? day > max : false);
  const start = DAY.test(value) ? value : outside(today) ? (min ?? max ?? today) : today;
  const [focus, setFocus] = useState(start);
  const gridRef = useRef<HTMLDivElement>(null);
  const moved = useRef(false);

  useEffect(() => {
    if (!moved.current) return;
    gridRef.current?.querySelector<HTMLButtonElement>(`[data-day="${focus}"]`)?.focus();
  }, [focus]);

  const go = (day: string) => {
    moved.current = true;
    setFocus(day);
  };
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const steps: Record<string, () => string> = {
      ArrowLeft: () => addDays(focus, -1),
      ArrowRight: () => addDays(focus, 1),
      ArrowUp: () => addDays(focus, -7),
      ArrowDown: () => addDays(focus, 7),
      PageUp: () => addMonths(focus, -1),
      PageDown: () => addMonths(focus, 1),
      Home: () => addDays(focus, -((dateOf(focus).getUTCDay() + 6) % 7)),
      End: () => addDays(focus, 6 - ((dateOf(focus).getUTCDay() + 6) % 7)),
    };
    const step = steps[e.key];
    if (!step) return;
    e.preventDefault();
    go(step());
  };

  const d = dateOf(focus);
  const title = `${MONTHS[d.getUTCMonth()]} ${d.getUTCFullYear()}`;
  const prevOk = !min || addMonths(focus, -1).slice(0, 7) >= min.slice(0, 7);
  const nextOk = !max || addMonths(focus, 1).slice(0, 7) <= max.slice(0, 7);
  const arrow = "inline-flex size-11 items-center justify-center rounded-md text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-30 sm:size-8";

  return (
    <div className="grid gap-2">
      <div className="flex items-center justify-between gap-2">
        <button type="button" className={arrow} disabled={!prevOk} aria-label="Previous month" onClick={() => go(addMonths(focus, -1))}>
          <ChevronLeft aria-hidden strokeWidth={1.5} className="size-4" />
        </button>
        <p aria-live="polite" className="font-display text-base text-foreground">
          {title}
        </p>
        <button type="button" className={arrow} disabled={!nextOk} aria-label="Next month" onClick={() => go(addMonths(focus, 1))}>
          <ChevronRight aria-hidden strokeWidth={1.5} className="size-4" />
        </button>
      </div>
      <div ref={gridRef} role="grid" aria-label={title} onKeyDown={onKey} className="grid gap-0.5">
        <div role="row" className="grid grid-cols-7">
          {WEEK.map((w) => (
            <span key={w} role="columnheader" className="tracking-label py-1 text-center text-[0.6rem] uppercase text-muted-foreground">
              {w}
            </span>
          ))}
        </div>
        {monthGrid(focus).map((week) => (
          <div key={week[0]} role="row" className="grid grid-cols-7">
            {week.map((day) => {
              const here = day.slice(0, 7) === focus.slice(0, 7);
              const blocked = outside(day);
              const chosen = day === value;
              return (
                <span key={day} role="gridcell" aria-selected={chosen}>
                  <button
                    type="button"
                    data-day={day}
                    tabIndex={day === focus ? 0 : -1}
                    disabled={blocked}
                    aria-label={`${dayLabel(day)}${day === today ? ", today" : ""}`}
                    onClick={() => onPick(day)}
                    className={cn(
                      "relative flex h-10 w-full items-center justify-center rounded-md text-sm tabular-nums outline-none sm:h-8",
                      "transition-colors duration-(--duration-fast) ease-(--ease-soft) focus-visible:ring-2 focus-visible:ring-ring",
                      chosen ? "bg-foreground text-background" : "text-foreground hover:bg-muted",
                      !here && !chosen && "text-muted-foreground/60",
                      blocked && "pointer-events-none opacity-30",
                    )}
                  >
                    {dateOf(day).getUTCDate()}
                    {day === today && !chosen ? <span aria-hidden className="absolute bottom-1 h-px w-3 bg-foreground" /> : null}
                  </button>
                </span>
              );
            })}
          </div>
        ))}
      </div>
      <div className="flex items-center justify-between gap-2 border-t border-border pt-2">
        <button
          type="button"
          disabled={outside(today)}
          onClick={() => onPick(today)}
          className="inline-flex min-h-11 items-center px-1 text-sm text-foreground underline-offset-4 outline-none hover:underline focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40 sm:min-h-8"
        >
          Today
        </button>
        {clearable && value ? (
          <button
            type="button"
            onClick={() => onPick("")}
            className="inline-flex min-h-11 items-center px-1 text-sm text-muted-foreground underline-offset-4 outline-none hover:text-foreground hover:underline focus-visible:ring-2 focus-visible:ring-ring sm:min-h-8"
          >
            Clear
          </button>
        ) : null}
      </div>
    </div>
  );
}
