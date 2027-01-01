import { ROLE_LABEL, roleSchema } from "@/features/auth/api/schemas";
import { formatDateTime } from "@/lib/format";

import type { AuditItem } from "../api/schemas";
import { CATALOG_ACTION_OPTIONS, describeCatalogAudit } from "./catalog-sentence";

/** The actions the audit log knows, with plain names for the filter. */
export const ACTION_OPTIONS: { value: string; label: string }[] = [
  { value: "visiting_card.defaults_saved", label: "Visiting card defaults saved" },
  { value: "auth.signed_in", label: "Signed in" },
  { value: "auth.sign_in_failed", label: "Failed sign in" },
  { value: "auth.signed_out", label: "Signed out" },
  { value: "auth.locked", label: "Account locked" },
  { value: "auth.unlocked", label: "Lock cleared" },
  { value: "auth.enrolled", label: "Finished account setup" },
  { value: "auth.step_up", label: "Confirmed with a fresh code" },
  { value: "auth.recovery_codes_renewed", label: "New recovery codes" },
  { value: "auth.2fa_reset", label: "Sign in reset" },
  { value: "auth.login_code_off", label: "Login code turned off" },
  { value: "auth.login_code_on", label: "Login code turned on" },
  { value: "auth.password_reset_asked", label: "Password reset link asked for" },
  { value: "auth.password_reset", label: "Password reset" },
  { value: "auth.password_changed", label: "Password changed" },
  { value: "auth.passkey_added", label: "Passkey added" },
  { value: "auth.passkey_removed", label: "Passkey removed" },
  { value: "session.revoked", label: "Device signed out" },
  { value: "account.avatar_changed", label: "Profile picture changed" },
  { value: "account.avatar_removed", label: "Profile picture removed" },
  { value: "account.pins_changed", label: "Pinned pages changed" },
  { value: "mcp.app_connected", label: "App connected" },
  { value: "mcp.app_disconnected", label: "App disconnected" },
  { value: "mcp.ask_first_set", label: "App asks first changed" },
  { value: "mcp.tool_used", label: "App used a tool" },
  { value: "mcp.approval_approved", label: "App step approved" },
  { value: "mcp.approval_cancelled", label: "App step not approved" },
  { value: "team.invited", label: "Invited" },
  { value: "team.invite_renewed", label: "New invite link" },
  { value: "team.invite_emailed", label: "Invite link emailed" },
  { value: "team.password_reset_sent", label: "Password reset sent" },
  { value: "team.password_set", label: "Password set for someone" },
  { value: "orders.cancelled_refunded", label: "Order cancelled and refunded" },
  { value: "team.role_changed", label: "Role changed" },
  { value: "team.disabled", label: "Disabled" },
  { value: "team.enabled", label: "Enabled" },
  { value: "team.deleted", label: "Deleted for good" },
  { value: "media.uploaded", label: "Image uploaded" },
  { value: "media.updated", label: "Image changed" },
  { value: "media.deleted", label: "Image moved to the trash" },
  { value: "media.restored", label: "Image restored" },
  { value: "media.upload_discarded", label: "Upload discarded" },
  { value: "vault.created", label: "Vault item added" },
  { value: "vault.updated", label: "Vault item changed" },
  { value: "vault.deleted", label: "Vault item deleted" },
  { value: "vault.revealed", label: "Vault value shown" },
  { value: "integration.saved", label: "Integration saved" },
  { value: "ai_bot.changed", label: "AI bot changed" },
  { value: "ai_model.changed", label: "AI model chosen" },
  ...CATALOG_ACTION_OPTIONS,
];

function field(value: unknown, key: string): unknown {
  return value && typeof value === "object" ? (value as Record<string, unknown>)[key] : undefined;
}

function text(value: unknown): string | null {
  return typeof value === "string" && value.trim() ? value.trim() : null;
}

/** The person an entry is about: from what was recorded, else a kind fallback. */
function target(item: AuditItem): string {
  for (const side of [item.after, item.before]) {
    const n = text(field(side, "full_name")) ?? text(field(side, "name")) ?? text(field(side, "email"));
    if (n) return n;
  }
  return "a team member";
}

/** The image an entry is about. Uploads and edits record the description, deletes and restores the file name too. */
function imageName(item: AuditItem): string {
  for (const side of [item.after, item.before]) {
    const n = text(field(side, "alt_text")) ?? text(field(side, "filename"));
    if (n) return n;
  }
  return "an image";
}

/** The Vault item or integration an entry is about. The value itself is never recorded. */
function vaultName(item: AuditItem, fallback: string): string {
  for (const side of [item.after, item.before]) {
    const n = text(field(side, "name")) ?? text(field(side, "integration"));
    if (n) return n;
  }
  return fallback;
}

/** ", Safari on iPhone" for the passkey an entry names, else nothing. Sign ins record the name as "passkey"; adds and
 * removals record it as "name", with the passkey's id under "passkey", so "name" is read first. */
function passkeyName(side: unknown): string {
  const n = text(field(side, "name")) ?? text(field(side, "passkey"));
  return n ? `, ${n}` : "";
}

function roleWord(item: AuditItem): string {
  const r = text(field(item.after, "role"));
  const parsed = roleSchema.safeParse(r);
  return parsed.success ? ROLE_LABEL[parsed.data].toLowerCase() : (r ?? "a new role");
}

function humanise(action: string): string {
  const words = action.replace(/[._]/g, " ").trim();
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : "Something changed";
}

/**
 * One plain sentence for an audit entry, without the person who did it (that has
 * its own column). For example "Changed Akash Boparai's role to admin".
 */
export function describeAudit(item: AuditItem): string {
  const who = target(item);
  switch (item.action) {
    case "visiting_card.defaults_saved":
      return "Changed the shared visiting card defaults";
    case "auth.signed_in":
      return field(item.after, "method") === "passkey" ? `Signed in with a passkey${passkeyName(item.after)}` : "Signed in";
    case "auth.sign_in_failed": {
      const email = text(field(item.after, "email"));
      return email ? `Failed sign in for ${email}` : "Failed sign in";
    }
    case "auth.signed_out":
      return "Signed out";
    case "mcp.app_connected": {
      const app = text(field(item.after, "app"));
      return `Connected ${app || "an app"}${field(item.after, "look_and_change") === true ? ", Look and change" : ", Look only"}`;
    }
    case "mcp.app_disconnected": {
      const app = text(field(item.before, "app"));
      return `Disconnected ${app || "an app"}`;
    }
    case "mcp.ask_first_set": {
      const app = text(field(item.after, "app")) || "An app";
      return field(item.after, "ask_first") === false ? `${app} now makes everyday changes without asking` : `${app} asks before every change again`;
    }
    case "mcp.approval_approved":
    case "mcp.approval_cancelled": {
      const app = text(field(item.after, "app")) || "an app";
      return item.action === "mcp.approval_approved" ? `Approved a step for ${app}` : `Did not approve a step for ${app}`;
    }
    case "mcp.tool_used":
      return `Used ${item.entity_id || "a tool"}${field(item.after, "outcome") === "refused" ? ", refused" : ""}`;
    case "auth.locked":
      // The person column already names who was locked out.
      return "Locked out for 15 minutes after too many wrong tries";
    case "auth.unlocked":
      return who === "a team member" ? "Cleared a sign in lock" : `Cleared the sign in lock for ${who}`;
    case "auth.enrolled":
      return "Finished setting up their account";
    case "auth.step_up":
      return field(item.after, "method") === "passkey" ? `Confirmed with a passkey${passkeyName(item.after)}` : "Confirmed with a fresh code";
    case "auth.passkey_added":
      return `Added a passkey${passkeyName(item.after)}`;
    case "auth.passkey_removed":
      return `Removed a passkey${passkeyName(item.before)}`;
    case "auth.recovery_codes_renewed":
      return "Made new recovery codes";
    case "auth.2fa_reset":
      return `Reset the sign in of ${who}`;
    case "auth.login_code_off":
      return "Turned their login code off";
    case "auth.login_code_on":
      return "Turned their login code on with a new authenticator";
    case "auth.password_reset_asked":
      return "Asked for a link to choose a new password";
    case "auth.password_reset":
      return "Chose a new password from an emailed link";
    case "auth.password_changed":
      return "Changed their password";
    case "account.pins_changed": {
      const n = (item.after as { pins?: unknown[] } | null)?.pins?.length ?? 0;
      return n === 0 ? "Unpinned every page in their menu" : `Pinned ${n} ${n === 1 ? "page" : "pages"} in their menu`;
    }
    case "account.avatar_changed":
      return field(item.before, "picture") === true ? "Changed their profile picture" : "Added a profile picture";
    case "account.avatar_removed":
      return "Removed their profile picture";
    case "session.revoked": {
      const n = field(item.after, "revoked") ?? field(item.after, "count");
      return typeof n === "number" && n !== 1 ? `Signed out ${n} devices` : "Signed out a device";
    }
    case "team.invited":
      return `Invited ${who} as ${roleWord(item)}`;
    case "team.invite_renewed":
      return `Made a new invite link for ${who}`;
    case "team.invite_emailed":
      return `Emailed the invite link to ${who}`;
    case "team.password_reset_sent":
      return `Emailed ${who} a password reset link`;
    case "team.password_set":
      return `Set a new password for ${who}`;
    case "orders.cancelled_refunded": {
      const number = text(field(item.after, "number"));
      const reason = text(field(item.after, "reason"));
      if (field(item.after, "retry") === true) return `Sent the refund for ${number || "an order"} again`;
      return `Cancelled and refunded ${number || "an order"}${reason ? `: ${reason}` : ""}`;
    }
    case "team.role_changed":
      return `Changed ${who}'s role to ${roleWord(item)}`;
    case "team.disabled":
      return `Disabled ${who}`;
    case "team.enabled":
      return `Enabled ${who}`;
    case "team.deleted":
      return `Deleted ${who} for good`;
    case "media.uploaded":
      return `Uploaded ${imageName(item)}`;
    case "media.updated":
      return `Changed the description or crops of ${imageName(item)}`;
    case "media.deleted":
      return `Moved ${imageName(item)} to the trash`;
    case "media.restored":
      return `Restored ${imageName(item)}`;
    case "media.upload_discarded":
      return "Discarded an upload";
    case "vault.created":
      return `Added ${vaultName(item, "a secret")} to the Vault`;
    case "vault.updated":
      return `Changed ${vaultName(item, "a secret")} in the Vault`;
    case "vault.deleted":
      return `Deleted ${vaultName(item, "a secret")} from the Vault`;
    case "vault.revealed":
      return `Looked at the value of ${vaultName(item, "a secret")}`;
    case "ai_bot.changed": {
      const bot = field(item.after, "bot");
      if (field(item.after, "reset")) return `Put the ${typeof bot === "string" ? bot : "AI"} bot back to its built-in words`;
      return `Changed the ${typeof bot === "string" ? bot : "AI"} bot`;
    }
    case "ai_model.changed": {
      const job = field(item.after, "job");
      const what = typeof job === "string" ? job.toLowerCase() : "an AI job's";
      const model = field(item.after, "model");
      if (field(item.after, "default")) return `Put the ${what} model back to its default`;
      return `Chose ${typeof model === "string" ? model : "a new model"} for ${what}`;
    }
    case "integration.saved": {
      const name = vaultName(item, "");
      return name ? `Saved the ${name} settings` : "Saved an integration's settings";
    }
    default:
      return describeCatalogAudit(item) ?? humanise(item.action);
  }
}

/** True when there is something recorded to expand. */
export function hasDetails(item: AuditItem): boolean {
  return item.before != null || item.after != null;
}

/** The most letters Read it for me sends; the server takes 4,000. */
const MAX_FACTS = 3900;

/** What Read it for me sends from the audit log (E8f): each entry's time, who and its plain sentence, never the recorded details. */
export function auditFacts(items: readonly AuditItem[]): string {
  const lines: string[] = [];
  let size = 0;
  for (const i of items) {
    const line = `${formatDateTime(new Date(i.created_at))}, ${i.actor_label}: ${describeAudit(i)}${i.via ? ` through ${i.via}` : ""}`;
    if (size + line.length + 1 > MAX_FACTS) break;
    lines.push(line);
    size += line.length + 1;
  }
  return lines.join("\n");
}
