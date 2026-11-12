"use client";

import { ROLE_HINT, ROLE_LABEL, ROLES, type Role } from "@/features/auth/api/schemas";
import { PxSelect } from "@/components/shared/px-select";

type RoleSelectProps = {
  id: string;
  value: Role;
  onChange: (role: Role) => void;
  /** Roles the person choosing is allowed to give. */
  allowed: readonly Role[];
  disabled?: boolean;
  invalid?: boolean;
  describedBy?: string;
};

/** The roles the person may give, each with a line saying what it is for. */
export function RoleSelect({ id, value, onChange, allowed, disabled, invalid, describedBy }: RoleSelectProps) {
  const items = ROLES.filter((r) => allowed.includes(r)).map((r) => ({ value: r, label: ROLE_LABEL[r], description: ROLE_HINT[r] }));
  return (
    <div className="flex flex-col gap-1.5">
      <PxSelect id={id} value={value} items={items} disabled={disabled} invalid={invalid} describedBy={describedBy} onChange={(v) => onChange(v as Role)} />
      <p className="text-xs text-muted-foreground">{ROLE_HINT[value]}</p>
    </div>
  );
}

/** Owners can give any role. Everyone else cannot give the owner role. */
export function rolesFor(actorRole: Role): Role[] {
  return actorRole === "owner" ? [...ROLES] : ROLES.filter((r) => r !== "owner");
}
