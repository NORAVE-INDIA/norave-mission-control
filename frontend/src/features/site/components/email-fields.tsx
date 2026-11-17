import type { EmailKind } from "../api/schemas";
import type { EmailErrors, EmailValues } from "../lib/emails-form";
import { EmailCard } from "./email-card";

type Props = { kinds: EmailKind[]; values: EmailValues; errors: EmailErrors; disabled: boolean; onChange: (next: EmailValues) => void };

/** Every customer email the server lists, one card each. A new kind on the server shows here with no change. */
export function EmailFields({ kinds, values, errors, disabled, onChange }: Props) {
  return (
    <div className="grid gap-8">
      {kinds.map((k) => (
        <EmailCard key={k.key} kind={k} value={values[k.key] ?? { subject: k.default_subject, body: k.default_body }} errors={errors} disabled={disabled} onChange={(t) => onChange({ ...values, [k.key]: t })} />
      ))}
    </div>
  );
}
