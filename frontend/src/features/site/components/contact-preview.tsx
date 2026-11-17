import type { BrandValues } from "../lib/brand-form";

/**
 * The store's contact page as shoppers will see it: customer care, then the grievance officer. With neither filled
 * in the store has no contact page, so links to it stay off. Not the live store.
 */
export function ContactPreview({ values }: { values: BrandValues }) {
  const email = values.email.trim();
  const o = values.officer;
  const hasOfficer = o.name.trim() !== "";
  const care = [values.phone.trim(), values.hours.trim()].filter(Boolean);
  return (
    <section aria-label="Contact page preview" className="grid gap-3 border border-border bg-background p-4 sm:p-5">
      <p className="tracking-label text-[0.62rem] uppercase text-muted-foreground">Contact page, not the live store</p>
      <div className="grid gap-4 p-4 ring-1 ring-border" data-testid="contact-preview">
        {!email && !hasOfficer ? (
          <p className="text-sm text-pretty text-muted-foreground">No contact page yet. Links to /contact stay off until you add an email or the grievance officer.</p>
        ) : null}
        {email ? (
          <div className="grid gap-1">
            <p className="tracking-label text-[0.6rem] uppercase text-muted-foreground">Customer care</p>
            <p className="text-sm break-all text-foreground underline underline-offset-4">{email}</p>
            {care.map((c) => (
              <p key={c} className="text-xs text-muted-foreground">{c}</p>
            ))}
          </div>
        ) : null}
        {hasOfficer ? (
          <div className="grid gap-1">
            <p className="tracking-label text-[0.6rem] uppercase text-muted-foreground">Grievance officer</p>
            <p className="text-sm text-foreground">{o.name.trim()}</p>
            {[o.designation, o.email, o.phone].map((x) => x.trim()).filter(Boolean).map((x) => (
              <p key={x} className="text-xs break-all text-muted-foreground">{x}</p>
            ))}
          </div>
        ) : null}
      </div>
    </section>
  );
}
