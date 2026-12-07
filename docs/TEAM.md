# Team

## Delete a member for good

Disabling a member signs them out everywhere and stops them signing in, but keeps their account so they can be enabled again. When someone has left for good, an owner can delete them.

1. Open **Team**, open the member's menu and choose **Disable**.
2. Open the menu again and choose **Delete for good**. Only owners see it, only on disabled members, and never on themselves.
3. Type your own password and confirm. Mission Control also asks for a fresh 2FA code, like every team change. The password is checked on every delete.

What is removed, for good: the account, name, email, password, authenticator secret, recovery codes, passkeys (Face ID), sign in sessions and challenges, invites, password resets and the profile photo file. The email can be invited again as a new person.

What stays: the activity log keeps every entry under the name it was written with, and records the delete (who deleted whom, their name and role, never the email or password). Places that show who did something by id (price history, media "uploaded by", Vault "changed by" and "last revealed by") show **Former team member**. Orders, invoices and everything on the store are not touched.

## Technical

| Piece | What |
|---|---|
| Route | `DELETE /v1/team/{id}` with `{"password": "..."}`, permission `team.manage` plus the 2FA step up. Answers 204. |
| Refusals | 403 `FORBIDDEN` (not an owner, or yourself), 409 `NOT_DISABLED`, 422 `WRONG_PASSWORD`, 404 `NOT_FOUND`, 400 without a password. |
| Service | `team.Service.Delete` (`internal/team/delete.go`): checks the owner's password with `auth.VerifyPassword`, locks the member, deletes the sign in rows, then the `admin.staff_users` row, and records `team.deleted`, all in one transaction. The profile photo file is removed after, through `media.Service.DropAvatar`. |
| Names | The joins in `media.sql`, `vault.sql` and `catalog_variants.sql` fall back to "Former team member" when the person's row is gone. |
| Tests | `internal/team/delete_test.go` (rules), `internal/app/team_delete_test.go` (database), `features/team/components/member-menu.test.tsx`. |
