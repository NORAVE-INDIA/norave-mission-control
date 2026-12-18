"use client";

import { Crown, Eye, PenLine, ReceiptText, ShieldCheck, Truck } from "lucide-react";

import { ChoiceToggle } from "@/components/shared/choice-toggle";
import { ROLE_HINT, ROLE_LABEL, ROLES, type Role } from "@/features/auth/api/schemas";

const ICONS = { owner: Crown, admin: ShieldCheck, editor: PenLine, operations: Truck, finance: ReceiptText, viewer: Eye } as const;

type RoleSelectProps = {
  id: string;
  value: Role;
  onChange: (role: Role) => void;
  /** Roles the person choosing is allowed to give. */
  allowed: readonly Role[];
  disabled?: boolean;
  /** Reads out the field's error (`<id>-error`) with the choice. */
  invalid?: boolean;
};

/** The roles the person may give as cards (E8f), each saying what it is for, so the choice is made with the reason in view. */
export function RoleSelect({ id, value, onChange, allowed, disabled, invalid }: RoleSelectProps) {
  const options = ROLES.filter((r) => allowed.includes(r)).map((r) => ({ value: r, label: ROLE_LABEL[r], description: ROLE_HINT[r], icon: ICONS[r] }));
  return <ChoiceToggle label="Role" options={options} value={value} onChange={onChange} disabled={disabled} describedBy={invalid ? `${id}-error` : undefined} className="grid-cols-1 sm:grid-cols-2" />;
}

/** Owners can give any role. Everyone else cannot give the owner role. */
export function rolesFor(actorRole: Role): Role[] {
  return actorRole === "owner" ? [...ROLES] : ROLES.filter((r) => r !== "owner");
}
