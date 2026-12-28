"use client";

import { useId } from "react";

import { DateField } from "@/components/shared/date-field";
import { FormField, fieldProps } from "@/components/shared/form-field";
import { LetterCount } from "@/components/shared/letter-count";
import { Reveal } from "@/components/shared/reveal";
import { WhichSide } from "@/components/shared/which-side";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { useSession } from "@/features/auth/components/session-provider";
import { todayLocal } from "@/lib/datetime-parts";

import type { PageErrors, PageValue, StoryValue } from "../lib/pages-form";
import { LIMITS } from "../lib/sections";
import { SectionImageField } from "./section-image-field";

type Props = { page: PageValue; errors: PageErrors; disabled: boolean; onChange: (patch: Partial<StoryValue>) => void };

/** Whether a page is a Journal story, and its cover, date and excerpt. Switched off, the words are kept. */
export function StorySettings({ page, errors, disabled, onChange }: Props) {
  const ids = { on: useId(), side: useId(), date: useId(), excerpt: useId() };
  const editor = useSession().can("content.edit");
  const { on, date, excerpt, cover, side } = page.story;
  const setExcerpt = (v: string) => onChange({ excerpt: v.replace(/\s*\n\s*/g, " ") });
  return (
    <div>
      <div className="flex items-center gap-2">
        <Switch id={ids.on} checked={on} disabled={disabled} onCheckedChange={(v) => onChange({ on: v })} />
        <label htmlFor={ids.on} className="min-w-0 text-sm text-pretty text-foreground">
          {!on ? "Not a Journal story." : page.hidden ? "A Journal story, once the page is shown." : "A Journal story once published."}
        </label>
      </div>
      {/* A refused field stays in view even when the story is switched off, or saving would stop for no visible reason. */}
      <Reveal show={on || Object.keys(errors).some((k) => k.startsWith("story."))} className="-mx-1 px-1 pb-1">
        <div className="grid gap-5 pt-5">
          <div className="grid gap-1.5">
            <span className="text-sm font-medium text-foreground">Whose Journal</span>
            <WhichSide label="Whose Journal the story is in" value={side || "both"} disabled={disabled} describedBy={ids.side} onChange={(v) => onChange({ side: v === "both" ? "" : v })} />
            <p id={ids.side} className={errors["story.side"] ? "text-xs text-danger" : "text-xs text-muted-foreground"}>{errors["story.side"] ?? "Until the women's side is open to everyone, every story shows in the one Journal."}</p>
          </div>
          <SectionImageField cover section={cover} errors={{ photo: errors["story.cover.asset_id"] ?? errors["story.cover.focus"], alt: errors["story.cover.alt"] }} disabled={disabled} onChange={(patch) => onChange({ cover: { ...cover, ...patch } })} />
          <FormField id={ids.date} label="Date" error={errors["story.date"]} hint="Stories show newest first. Left empty, it becomes the day you publish.">
            <DateField id={ids.date} label="Date" value={date} max={todayLocal()} placeholder="The day you publish" clearable disabled={disabled} invalid={!!errors["story.date"]} onChange={(v) => onChange({ date: v })} className="w-full sm:w-56" />
          </FormField>
          <FormField
            id={ids.excerpt}
            label="Excerpt"
            error={errors["story.excerpt"]}
            hint={<>What the reader will learn, in plain words. Left empty, the search description shows. <LetterCount n={[...excerpt.trim()].length} max={LIMITS.excerpt} /></>}
            ai={editor ? { field: "page.excerpt", value: excerpt, onChange: setExcerpt, disabled } : undefined}
          >
            <Textarea {...fieldProps(ids.excerpt, errors["story.excerpt"], true)} value={excerpt} disabled={disabled} rows={3} onChange={(e) => setExcerpt(e.target.value)} className="min-h-24 text-base sm:text-sm" />
          </FormField>
        </div>
      </Reveal>
    </div>
  );
}
