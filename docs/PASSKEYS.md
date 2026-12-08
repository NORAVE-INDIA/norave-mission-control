# Face ID sign in (passkeys)

Owner asked, 8 Dec 2026: "can we use face id to sign in to mission control on iphone?", then "plan this thing ... push this to stage, prod". Step id **P1**.

A passkey is a sign in kept on the person's phone or computer and unlocked with Face ID, Touch ID, a fingerprint or the device PIN (the web standard WebAuthn). Apple keeps it in iCloud Keychain, so a passkey added on an iPhone also works on the same person's Mac and iPad. It only ever works on the real Mission Control address, so a fake sign in page cannot use it.

## What a person can do

1. **Add Face ID** in Account settings ("Face ID and passkeys"). Adding asks for a fresh confirmation first (the code, the password when the login code is off, or a passkey already added), like scanning a new authenticator.
2. **Sign in with Face ID** on the sign in page: one tap, no email, no password, no code.
3. **Confirm with Face ID** wherever Mission Control asks for a fresh code: the in-app "Confirm it is you" dialog (Vault, recovery codes, exports, refunds...), and the Connect and Approve pages for apps.
4. **Remove a passkey** in Account settings (asks first, then a fresh confirmation, so a borrowed session cannot take a way in away). The password and code always stay as the way back in.

## Decisions

- A passkey with Face ID counts as both steps of sign in (something you have and something you are), so it skips the 6 digit code, and it counts as the fresh code for step up everywhere, apps' Connect and Approve pages included.
- Every passkey needs the device check (Face ID, Touch ID or PIN): `userVerification: required`. A passkey that only proves "a person tapped" is refused.
- Passkey sign in works even while wrong passwords have locked the account for a while: the lock stops guessing, and a passkey cannot be guessed. A passkey sign in clears the count like any good sign in.
- No sign in check (Turnstile) on the passkey door: a passkey cannot be stuffed or guessed. Both passkey doors are rate limited per address like the password ones.
- Each Mission Control address has its own passkeys (the address is the passkey's home): staging and production are added separately, and a phone shows only the ones for the page it is on.
- At most 10 passkeys per person.
- Passkeys are named from the device they were added on (for example "Safari on iPhone"), shown only to their owner.
- Nobody sees or removes another person's passkeys, the owner included. Removing a member from the team removes their passkeys with the account.

## Impact map

| Part | What changes |
|---|---|
| Sign in page | A "Sign in with Face ID" button under Sign in (Touch ID on a Mac, "a passkey" elsewhere), only where the browser can use passkeys. |
| Account settings | New panel "Face ID and passkeys": list (name, added, last used), Add, Remove with confirm. Skeleton while loading. |
| Confirm it is you dialog, Connect and Approve pages | A "Use Face ID" button above the code boxes or password, only when the person has a passkey and the browser can use it. |
| Sessions | A passkey sign in opens a normal 12 hour session (30 minutes idle), listed under "Where you are signed in". |
| Audit log | `auth.passkey_added`, `auth.passkey_removed`; sign in and step up rows say `method: passkey`. |
| Team | Deleting a member deletes their passkeys (database cascade). Disabled members cannot sign in by passkey. The owner's sign in reset (a lost or stolen phone) removes every passkey of that person, so the old phone's Face ID stays out after they join again. |
| MCP | Nothing for apps: sign in security never passes through an app. The new routes join the `own_account` how to entry. Face ID can approve app steps on the Approve page. |
| Store, stock, orders, money, GST, publishing, search | Not touched. |
| Emails | None (the audit log records each change; no security email exists today to extend). |

**Blinking Dot:** none. Only the person adds or removes their own passkey, so there is nothing new for anyone else to notice.

**Roles:** the same for all six roles (owner, admin, editor, operations, finance, viewer): each may add, use and remove their own passkeys and nobody else's. The server scopes every query to the signed in person; there is no role permission to check.

## How it is built

- **Server:** `internal/auth/passkey.go` (service) and `passkey_handlers.go` (routes), on the `go-webauthn/webauthn` library. The relying party is the host of `PUBLIC_BASE_URL`, the only origin allowed is `PUBLIC_BASE_URL` itself, attestation is not asked for, and resident keys (discoverable) and user verification are required.
- **Ceremonies:** each start ("options") stores the challenge in `admin.passkey_challenges` for 5 minutes and sets a cookie for its purpose, `__Host-mc_passkey_sign_in`, `_add` or `_step_up` (HttpOnly, Secure, SameSite Strict), so a sign in in one tab and a confirmation in another never take each other's question. Two questions of the same purpose at once: the later one wins and the earlier answer is refused, then works on a retry. The finish takes the row in one `DELETE ... RETURNING`, so a challenge works once. Add and step up rows carry the person's id; sign in rows carry none. Rows past their time are pruned on every start.
- **Stored passkeys:** `admin.passkeys` keeps the library's credential as JSON (public key, flags, counter), the credential id (unique) and the name. Every use saves the new counter and flags; a counter that goes backwards (a copied key) is refused.

| Route | Who | Does |
|---|---|---|
| `POST /v1/auth/passkey/sign-in/options` | anyone, rate limited | starts a sign in |
| `POST /v1/auth/passkey/sign-in` | anyone, rate limited | finishes it and opens the session |
| `GET /v1/auth/passkeys` | signed in | the person's passkeys |
| `POST /v1/auth/passkeys/options` | signed in, fresh confirmation | starts adding one |
| `POST /v1/auth/passkeys` | signed in | finishes adding it |
| `DELETE /v1/auth/passkeys/{id}` | signed in, fresh confirmation | removes one of the person's own |
| `POST /v1/auth/step-up/passkey/options` | signed in | starts a confirmation |
| `POST /v1/auth/step-up/passkey` | signed in | finishes it and opens the five minute window |

- **Screens:** `features/auth/lib/passkey.ts` turns the server's options into the browser call and back (base64url by hand, so no new package and older iPhones work). `useStepUp` takes `{ passkey: true }`, so the dialog, Connect and Approve need only the button.

## Tests

- Go, no database: the relying party from `PUBLIC_BASE_URL`, name cleaning.
- Go, database (`NORAVE_DB_TESTS=1`), through the real router with a software authenticator: add after step up (and refused without), list, sign in by passkey, step up by passkey, remove; refused: a challenge used twice, a wrong origin, no device check, someone else's passkey for step up, a removed passkey, a disabled member, an 11th passkey, a remove without a fresh confirmation, a passkey from before the owner's reset. Also: a sign in question and a confirmation open at once both work, and a saved passkey that cannot be read still lists and can be removed.
- Screens: Vitest for the base64url helpers, the device word and the new panel.
- Real browser: Chrome's virtual authenticator (Face ID stand in) on staging: add, sign out, sign in with it, confirm a step with it, remove; at 390 and 1280, light and dark.
