import type { BrandValues } from "../lib/brand-form";

/**
 * The store's contact page as shoppers will see it: customer care, the questions, then the form to ask one. With no email the store has no
 * contact page, so links to it stay off. Not the live store.
 */
export function ContactPreview({ values }: { values: BrandValues }) {
  const email = values.email.trim();
  const care = [values.phone.trim(), values.hours.trim()].filter(Boolean);
  const asks = values.questions.map((q) => q.question.trim()).filter(Boolean);
  return (
    <section aria-label="Contact page preview" className="grid gap-3 border border-border bg-background p-4 sm:p-5">
      <p className="tracking-label text-[0.62rem] uppercase text-muted-foreground">Contact page, not the live store</p>
      <div className="grid gap-4 p-4 ring-1 ring-border" data-testid="contact-preview">
        {email ? (
          <>
            <div className="grid gap-1">
              <p className="tracking-label text-[0.6rem] uppercase text-muted-foreground">Customer care</p>
              <p className="text-sm break-all text-foreground underline underline-offset-4">{email}</p>
              {care.map((c) => (
                <p key={c} className="text-xs text-muted-foreground">{c}</p>
              ))}
            </div>
            {asks.length > 0 ? (
              <div className="grid gap-2 border-t border-border pt-4">
                <p className="tracking-label text-[0.6rem] uppercase text-muted-foreground">Common questions</p>
                <ul className="grid gap-2">
                  {asks.map((q, i) => (
                    <li key={i} className="text-sm text-pretty text-foreground">{q}</li>
                  ))}
                </ul>
              </div>
            ) : null}
            <p className="tracking-label border-t border-border pt-4 text-[0.6rem] uppercase text-muted-foreground">Ask us a question</p>
          </>
        ) : (
          <p className="text-sm text-pretty text-muted-foreground">No contact page yet. Links to /contact stay off until you add an email.</p>
        )}
      </div>
    </section>
  );
}
