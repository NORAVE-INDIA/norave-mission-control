"use client";

import { MonitorSmartphone, PanelsTopBottom, SquarePlus } from "lucide-react";

import { TitleIcon } from "@/components/shared/title-icon";
import { NewsPart } from "@/features/news/components/news-bits";

import type { App, Frame } from "../api/schemas";
import type { BrandErrors, BrandValues } from "../lib/brand-form";
import { AppFields } from "./app-fields";
import { DesignFields } from "./design-fields";
import { FrameFields } from "./frame-fields";

type Props = {
  values: BrandValues;
  errors: BrandErrors;
  disabled: boolean;
  canRestore: boolean;
  defaults?: Frame;
  onChange: (next: BrandValues) => void;
};

/** The design switch card (Phase 19a), with its Blinking Dot when someone else moved it. */
export function StoreDesignCard({ values, errors, disabled, onChange }: Omit<Props, "canRestore" | "defaults">) {
  return (
    <section id="design" aria-labelledby="design-title" className="scroll-mt-20 border border-border bg-background">
      <header className="border-b border-border px-4 py-3 sm:px-5">
        <h2 id="design-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={MonitorSmartphone} />Store design</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">Which store people see: today&apos;s, or the new one for the team or for everyone.</p>
      </header>
      <NewsPart row="design" part="design" className="p-4 sm:p-5">
        <DesignFields value={values.design} error={errors.design} disabled={disabled} onChange={(design) => onChange({ ...values, design })} />
      </NewsPart>
    </section>
  );
}

/** The new store's dock, search and promise words card (Phases 19c and 19d). */
export function FrameCard({ values, errors, disabled, canRestore, defaults, onChange }: Props) {
  return (
    <section id="frame" aria-labelledby="frame-title" className="scroll-mt-20 border border-border bg-background">
      <header className="border-b border-border px-4 py-3 sm:px-5">
        <h2 id="frame-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={PanelsTopBottom} />New store words</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">The new store&apos;s dock and search words, its home page promises, the notes on a piece, the product page&apos;s Delivery and returns lines and the Journal&apos;s line.</p>
      </header>
      <div className="p-4 sm:p-5">
        <FrameFields defaults={defaults} canRestore={canRestore} values={values.frame} errors={errors} disabled={disabled} onChange={(frame) => onChange({ ...values, frame })} />
      </div>
    </section>
  );
}

/** The Home Screen app card: offers the store as an app on phones and computers, off until someone shows it. */
export function AppCard({ values, errors, disabled, canRestore, defaults, onChange }: Omit<Props, "defaults"> & { defaults?: App }) {
  return (
    <section id="app" aria-labelledby="app-title" className="scroll-mt-20 border border-border bg-background">
      <header className="border-b border-border px-4 py-3 sm:px-5">
        <h2 id="app-title" className="flex items-center gap-2 font-display text-lg leading-snug text-foreground"><TitleIcon icon={SquarePlus} />Home Screen app</h2>
        <p className="mt-0.5 text-sm text-muted-foreground">A small card that offers to add the store to a phone&apos;s Home Screen or a computer, with the steps for each one.</p>
      </header>
      <div className="p-4 sm:p-5">
        <AppFields defaults={defaults} canRestore={canRestore} values={values.app} errors={errors} disabled={disabled} onChange={(app) => onChange({ ...values, app })} />
      </div>
    </section>
  );
}
