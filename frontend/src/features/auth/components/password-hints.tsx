import { Check, Circle } from "lucide-react";

import { cn } from "@/lib/utils";

import { checkPassword } from "../lib/password-rules";

/** The password rules, ticking off live as the person types. Icon and words, never colour alone. */
export function PasswordHints({ password, email, id }: { password: string; email: string; id?: string }) {
  const rules = checkPassword(password, email);
  return (
    <ul id={id} aria-label="Password rules" className="flex flex-col gap-1.5">
      {rules.map((r) => (
        <li key={r.id} className={cn("flex items-center gap-2 text-xs", r.met ? "text-foreground" : "text-muted-foreground")}>
          {r.met ? <Check aria-hidden className="size-3.5 text-success" strokeWidth={2} /> : <Circle aria-hidden className="size-3.5" strokeWidth={1.5} />}
          <span>
            {r.label}
            <span className="sr-only">{r.met ? ", done" : ", not yet"}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}
