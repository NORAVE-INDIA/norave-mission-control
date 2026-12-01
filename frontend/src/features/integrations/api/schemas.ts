import { z } from "zod";

/** One setting of an integration. A secret's value is never sent, only whether it is set and its last characters. */
export const integrationFieldSchema = z.object({
  key: z.string(),
  label: z.string(),
  secret: z.boolean(),
  set: z.boolean(),
  hint: z.string().nullish(),
  /** Only for settings that are not secret. */
  value: z.string().nullish(),
  /** May stay empty: the integration works without it. */
  optional: z.boolean().optional(),
  /** An email address, so the box opens the email keyboard and the browser can suggest one. */
  email: z.boolean().optional(),
});
export type IntegrationField = z.infer<typeof integrationFieldSchema>;

export const integrationSchema = z.object({
  key: z.string(),
  name: z.string(),
  description: z.string(),
  status: z.enum(["live", "later"]),
  available_in_step: z.union([z.string(), z.number()]).nullish(),
  fields: z.array(integrationFieldSchema),
  last_tested_at: z.string().nullish(),
  last_test_ok: z.boolean().nullish(),
  store_uses: z.union([z.boolean(), z.string(), z.array(z.string())]).nullish(),
});
export type Integration = z.infer<typeof integrationSchema>;

export const integrationListSchema = z.object({ items: z.array(integrationSchema) });

export const testResultSchema = z.object({ ok: z.boolean(), message: z.string() });
export type TestResult = z.infer<typeof testResultSchema>;

/** The payments switch on the Razorpay card: which engine the store's checkout uses, and what the saved keys allow. */
export const paymentsEngineSchema = z.enum(["simulator", "razorpay_test", "razorpay_live"]);
export type PaymentsEngine = z.infer<typeof paymentsEngineSchema>;

export const paymentsSchema = z.object({
  engine: paymentsEngineSchema,
  /** "test" or "live" from the saved key ID, "" when none is saved. */
  key_mode: z.enum(["", "test", "live"]),
  secret_saved: z.boolean(),
});
export type Payments = z.infer<typeof paymentsSchema>;
