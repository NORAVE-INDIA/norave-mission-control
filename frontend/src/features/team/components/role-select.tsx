"use client";

import { ROLE_HINT, ROLE_LABEL, ROLES, type Role } from "@/features/auth/api/schemas";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";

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
  const items = ROLES.filter((r) => allowed.includes(r)).map((r) => ({ value: r, label: ROLE_LABEL[r] }));
  return (
    <div className="flex flex-col gap-1.5">
      <Select
        value={value}
        items={items}
        disabled={disabled}
        onValueChange={(v) => {
          if (v) onChange(v as Role);
        }}
      >
        <SelectTrigger id={id} aria-invalid={invalid || undefined} aria-describedby={describedBy} className="h-11 w-full text-base sm:h-9 sm:text-sm">
          <SelectValue />
        </SelectTrigger>
        <SelectContent alignItemWithTrigger={false}>
          {items.map((i) => (
            <SelectItem key={i.value} value={i.value} className="min-h-10 sm:min-h-8">
              {i.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <p className="text-xs text-muted-foreground">{ROLE_HINT[value]}</p>
    </div>
  );
}

/** Owners can give any role. Everyone else cannot give the owner role. */
export function rolesFor(actorRole: Role): Role[] {
  return actorRole === "owner" ? [...ROLES] : ROLES.filter((r) => r !== "owner");
}
