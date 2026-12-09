# Discounts

Redeem codes (Phase 7): a percent or an amount off the pieces they cover, live when saved, switched off at once, never deleted. Owners and admins make and change them (`price.change`); everyone else reads. The store's side (the bag, the arrival line, Your codes) is in the store's `docs/CODES.md`.

## Kept for one shopper (9 Dec 2026)

A single code can be kept for one shopper with an account. **Only for one shopper** in New code (or on a made code) searches People by name, email, phone or an address they had an order sent to, and the chosen person is the only one who can use it, signed in. Only owners, admins and operations see who; other roles see "Kept for one shopper".

- **Refused:** a batch, a code a campaign carries (it goes to many people), and a shopper no longer in People. A shopper later forgotten leaves the code working for no one, and the screen says so.
- **Editing:** a save that leaves the field out (an older screen, an app) keeps the shopper; an empty value gives the code to everyone.
- **On the store:** the code waits in the shopper's account (Orders, Kept for you; and Saved), with its start date when it starts later, until it is used up or ends.

## The email to the shopper

The first time a switched on code is kept for someone, Mission Control emails them right after the save: the code, what it takes off (with the smallest bag and first order only when set), its dates, and a link to their account. Saving it again for the same person sends nothing; keeping it for someone else emails the new person.

- **Wording:** Site content, Emails, **Code kept for a shopper email** (`code_kept` in `backend/internal/site/emails.go`), with Restore default. Details: `{customer_name}` (first name), `{code}` (required), `{offer}`, `{dates_line}` (empty when the code has no dates) and `{brand}`. The brand and the care email come from the published site.
- **Sent** the way invoices go (Gmail, else Resend, from Integrations), by `catalog.mailKeptCode` after the save commits, so a slow or failed email never undoes the code.
- **What the team sees:** a note on the Discounts page, "HARPREET10 is emailed to Harpreet Kaur at h***@gmail.com", or "HARPREET10 is saved, but the email to Harpreet Kaur did not go. Let them know yourself." It stays until closed. The save answer carries `emailed_to` (masked) or `email_problem`; MCP's `save_discount` passes them on.
- **Records:** a sent email is in the audit log as `discount_code.emailed` with the masked address; the log line never holds the full address.
- **On this computer:** the email goes through the development Vault's Gmail or Resend. If those keys were saved under another master key, it does not go and the note says so; save the Gmail app password again in Integrations to fix it.

## Who it is for, first (9 Dec 2026)

New code asks **Who is it for?** before anything else: Anyone, One shopper (found in People) or Many people, one code each (a batch). The questions after it follow that answer, so a code for one shopper never asks for a limit in all or a shopper again, and its story starts as "A code for {first name}".

## Code by product (9 Dec 2026)

Discounts, **Code by product** (`/discounts/by-product`, owners and admins) shows every product as a card. A tap puts it on the code with its own saving, a percent off or rupees off each piece (owner: per piece), and one code carries them all, for example 10% off a hat and ₹300 off each belt. The panel beside it holds who it is for, the code, each product's new price and what one of each saves.

- **Stored as** `applies_to = 'each'`, each row of `catalog.discount_code_targets` with its own `kind` and `value` (basis points or paise, migration 00104). The code's own kind and value are the first product's, so an older reader still sees a valid code.
- **Opening a made one:** the code's sheet lists each product's saving and links to **Change on the product board** (`?code=`), where the savings are changed.
- **Rules:** every product needs a saving; a product (or size) is on the code once; a piece never costs less than ₹1 on the store. MCP's `save_discount` takes `applies_to: each` with a kind and value on every target.
- **Release order:** the store goes first. An older store reads only the code's own saving and would give the first product's saving to all of them.
