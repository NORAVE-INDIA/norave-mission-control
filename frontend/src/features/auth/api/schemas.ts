import { z } from "zod";

export const ROLES = ["owner", "admin", "editor", "operations", "finance", "viewer"] as const;
export const roleSchema = z.enum(ROLES);
export type Role = z.infer<typeof roleSchema>;

export const ROLE_LABEL: Record<Role, string> = {
  owner: "Owner",
  admin: "Admin",
  editor: "Editor",
  operations: "Operations",
  finance: "Finance",
  viewer: "Viewer",
};

/** What each role is for, in plain words. Shown when choosing a role. */
export const ROLE_HINT: Record<Role, string> = {
  owner: "Full control, including other owners.",
  admin: "Full control except the owner role.",
  editor: "Edits the store's content.",
  operations: "Handles orders and shipping.",
  finance: "Handles invoices and expenses.",
  viewer: "Can look but not change.",
};

export type Permission =
  | "dashboard.view"
  | "system.view"
  | "team.view"
  | "team.manage"
  | "audit.view"
  | "media.view"
  | "media.manage"
  | "vault.view"
  | "vault.manage"
  | "vault.reveal"
  | "integrations.view"
  | "integrations.manage"
  | "catalog.view"
  | "catalog.manage"
  | "stock.adjust"
  | "barcodes.assign"
  | "barcodes.replace"
  | "price.change"
  | "ai.manage"
  | "store.design"
  | "content.view"
  | "content.edit"
  | "publish.run"
  | "publish.restore"
  | "outbox.manage"
  | "store.mode"
  | "amazon.view"
  | "amazon.check"
  | "leads.view"
  | "leads.manage"
  | "seller.view"
  | "seller.manage"
  | "invoices.view"
  | "invoices.issue"
  | "invoices.cancel"
  | "analytics.view"
  | "analytics.manage"
  | "people.view"
  | "people.manage"
  | "campaigns.view"
  | "campaigns.edit"
  | "campaigns.send"
  | "reviews.manage"
  | "batches.view"
  | "batches.manage"
  | "orders.view"
  | "orders.view_contact"
  | "orders.refund"
  | "payments.switch"
  | "payments.live"
  | "delivery.manage"
  | "orders.fulfil"
  | "money.view"
  | "orders.export"
  | "support.view"
  | "support.reply"
  // Expenses and partners (Phase 9): a partner gets the expenses ones whatever their role.
  | "expenses.view"
  | "expenses.manage"
  | "partners.manage"
  // Vendors (Phase 11a): a partner sees them whatever their role.
  | "vendors.view"
  | "vendors.manage"
  // Purchase costs (Phase 11b): money roles only.
  | "costs.view"
  | "costs.manage"
  | "purchases.view"
  | "purchases.manage"
  // The team board (Phase 12e): every role reads it, every role but viewer adds and moves cards.
  | "board.view"
  | "board.use";

export const sessionSchema = z.object({
  user: z.object({
    id: z.string(),
    full_name: z.string(),
    email: z.string(),
    role: roleSchema,
    /** The profile picture, a small square WebP. Null shows the initials. */
    avatar_url: z.string().nullable().default(null),
    /** Whether the login code is on. Off: the password alone signs in and confirms sensitive actions. */
    two_factor: z.boolean().default(true),
  }),
  permissions: z.array(z.string()),
  csrf_token: z.string(),
  expires_at: z.string(),
  idle_expires_at: z.string(),
  step_up_until: z.string().nullable(),
  /** The menu items this person pinned, in order (Pinned pages). */
  pins: z.array(z.string()).default([]),
});
export type SessionBody = z.infer<typeof sessionSchema>;

// "done" when the person's login code is off (or a local DEV_SKIP_2FA run): signed in with the password alone.
const signedInSchema = z.object({ next: z.literal("done"), session: sessionSchema });
export const loginResponseSchema = z.union([z.object({ next: z.literal("2fa") }), signedInSchema]);

export const inviteInfoSchema = z.object({ full_name: z.string(), email: z.string() });
export type InviteInfo = z.infer<typeof inviteInfoSchema>;

/** Whose password an emailed reset link changes. */
export const resetInfoSchema = z.object({ full_name: z.string(), email: z.string() });
export const forgotSentSchema = z.object({ status: z.string() });

export const enrolSchema = z.object({ otpauth_url: z.string(), qr_png: z.string(), secret: z.string() });
export type Enrol = z.infer<typeof enrolSchema>;
/** Choosing a password answers with the authenticator to scan, or (local DEV_SKIP_2FA) signed in already. */
export const acceptInviteSchema = z.union([enrolSchema, signedInSchema]);
export type AcceptInviteResult = z.infer<typeof acceptInviteSchema>;

const codesSchema = z.array(z.string()).min(1);
export const inviteDoneSchema = z.object({ recovery_codes: codesSchema, session: sessionSchema });
/** Joining without an authenticator: signed in at once, no recovery codes to save. */
export const inviteSkippedSchema = signedInSchema;
export const recoveryCodesSchema = z.object({ recovery_codes: codesSchema });

export const stepUpSchema = z.object({ step_up_until: z.string() });

export const deviceSessionsSchema = z.object({
  items: z.array(
    z.object({
      id: z.string(),
      created_at: z.string(),
      last_seen_at: z.string(),
      ip: z.string().nullable(),
      user_agent: z.string().nullable(),
      current: z.boolean(),
    }),
  ),
});
export type DeviceSession = z.infer<typeof deviceSessionsSchema>["items"][number];

export const revokedSchema = z.object({ revoked: z.number() });

/** Your passkeys (Face ID, Touch ID or a security key), in the order they were added. */
export const passkeySchema = z.object({ id: z.string(), name: z.string(), created_at: z.string(), last_used_at: z.string().nullable().default(null) });
export type Passkey = z.infer<typeof passkeySchema>;
export const passkeysSchema = z.object({ items: z.array(passkeySchema) });
/** The server's WebAuthn question; the passkey helpers read the fields they need. */
export const passkeyOptionsSchema = z.object({ publicKey: z.record(z.string(), z.unknown()) });
/** A passkey signs in fully: it is both the password and the code. */
export const passkeySignInSchema = signedInSchema;

/** A changed password and how many other devices it signed out. */
export const passwordChangedSchema = z.object({ sessions_ended: z.number() });

/** The public settings the sign in page needs before anyone is signed in. */
export const authConfigSchema = z.object({ turnstile_site_key: z.string().min(1) });
