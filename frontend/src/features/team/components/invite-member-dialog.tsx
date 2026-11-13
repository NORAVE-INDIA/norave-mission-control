"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { useId } from "react";
import { Controller, useForm } from "react-hook-form";
import { z } from "zod";

import { FormField, fieldProps } from "@/components/shared/form-field";
import { FormModal } from "@/components/shared/form-modal";
import { Input } from "@/components/ui/input";
import type { Role } from "@/features/auth/api/schemas";
import { ApiError, errorMessage } from "@/lib/api/client";

import { useInviteMember } from "../api/hooks";
import type { InviteLink } from "../api/schemas";
import { RoleSelect, rolesFor } from "./role-select";

const schema = z.object({
  full_name: z.string().trim().min(2, "Enter their full name."),
  email: z.string().trim().min(1, "Enter their email.").pipe(z.email("That does not look like an email address.")),
  role: z.enum(["owner", "admin", "editor", "operations", "finance", "viewer"]),
});
type Values = z.infer<typeof schema>;

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  actorRole: Role;
  onInvited: (link: InviteLink) => void;
};

/** Invite someone to the team. Opens in the shared form modal; the link then shows in its own dialog. */
export function InviteMemberDialog({ open, onOpenChange, actorRole, onInvited }: Props) {
  const invite = useInviteMember();
  const nameId = useId();
  const emailId = useId();
  const roleId = useId();
  const {
    register,
    handleSubmit,
    control,
    setError,
    reset,
    formState: { errors },
  } = useForm<Values>({ resolver: zodResolver(schema), defaultValues: { full_name: "", email: "", role: "viewer" } });

  const submit = handleSubmit((v) =>
    invite.mutate(v, {
      onSuccess: (out) => {
        onInvited({ invite_url: out.invite_url, expires_at: out.expires_at, full_name: out.member.full_name, email: out.member.email, emailed: out.emailed, email_note: out.email_note });
        reset();
        onOpenChange(false);
      },
      onError: (e) => {
        if (e instanceof ApiError && e.code === "ALREADY_IN_TEAM") setError("email", { message: "That person is already in the team." });
        else if (e instanceof ApiError && e.code === "VALIDATION" && e.fields) {
          for (const [k, msg] of Object.entries(e.fields)) {
            if (k === "full_name" || k === "email" || k === "role") setError(k, { message: msg });
          }
        } else setError("root", { message: errorMessage(e) });
      },
    }),
  );

  return (
    <FormModal
      open={open}
      onOpenChange={(next) => {
        if (!next) {
          reset();
          invite.reset();
        }
        onOpenChange(next);
      }}
      title="Invite someone to the team"
      description="They get a link to choose a password and set up their authenticator. The link works once for 7 days."
      submitLabel="Create invite"
      savingLabel="Creating"
      pending={invite.isPending}
      error={errors.root?.message}
      onSubmit={() => void submit()}
    >
      <FormField id={nameId} label="Full name" error={errors.full_name?.message}>
        <Input {...fieldProps(nameId, errors.full_name?.message)} {...register("full_name")} autoComplete="off" disabled={invite.isPending} className="h-11 text-base sm:h-9 sm:text-sm" />
      </FormField>
      <FormField id={emailId} label="Email" error={errors.email?.message}>
        <Input
          {...fieldProps(emailId, errors.email?.message)}
          {...register("email")}
          type="email"
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          disabled={invite.isPending}
          className="h-11 text-base sm:h-9 sm:text-sm"
        />
      </FormField>
      <FormField id={roleId} label="Role" error={errors.role?.message}>
        <Controller
          control={control}
          name="role"
          render={({ field }) => (
            <RoleSelect id={roleId} value={field.value} onChange={field.onChange} allowed={rolesFor(actorRole)} disabled={invite.isPending} invalid={!!errors.role} />
          )}
        />
      </FormField>
    </FormModal>
  );
}
