# Default words and Restore default (Phase D)

Every word or setting field a person can clear has a default held on the server, and a **Restore default** button by its label that asks first, shows the default in full, then fills the box. It never saves: the card's own Save (and Publish, for the store) does. The button shows only when the box differs from its default, and only to people who may change the field.

Facts never get a default: prices, GSTIN, PAN, addresses, phone numbers, emails, names, amounts, dates, keys and links.

The one exception is an amount the law sets: the e-way bill limits on Seller details (13e) restore to the law's ₹50,000, and their Restore asks about "the amount", not "the words".

## Where the defaults live

| Part | Defaults | Test |
|---|---|---|
| Seller details (terms, footer line, signer's title) | `seller.Defaults` (`backend/internal/finance/seller/types.go`), sent as `defaults` with GET /v1/finance/seller | `TestDefaultWordsPass` |
| Site content (brand, announcement, notice, Notify me, checkout, Home Screen app card, the season's words, home words, footer note, search results) | `site.SiteDefaults` (`backend/internal/site/defaults.go`), sent as `defaults` with GET /v1/site | `TestDefaultsPass`, `TestDefaultsMatchTheStore` |
| Emails | each kind's default subject and body (`backend/internal/site/emails.go`), with Reset to default | emails tests |
| AI bots | each bot's built-in words (`builtin` on GET /v1/ai/bots) | bots tests |
| AI models | `aiwrite.Model` and `billread.Model`, with Use the default | `TestAIModelsHTTP` |

Checkout words, Notify me words, the visit counting notice and the Home Screen app card's words are also the store's own fallback words (an empty box shows them): `TestDefaultsMatchTheStore` reads the store's files beside this repo and fails when the two differ, so change both together. Every default is checked against its field's own rules and the house rules (`aiwrite.CheckWords`: NORAVÉ with the accent, no place, no long dash, no boast, no email or phone), so a restored box is never refused on Save.

## Adding a default to a new field

1. Put the words beside the part's own check on the server and send them in the part's GET as `defaults`.
2. Add a test that runs the default through the part's check and `aiwrite.CheckWords`.
3. On the screen, give the field `restore` (`FormField` and form-bits `Field` take it; `LabelRow` for a custom label). Cards with several fields use `restoreFor(defaults, values, set, { canRestore, disabled })`.

The pieces: `frontend/src/components/shared/restore-default.tsx`. A dialog opened inside a form never submits that form (`form-modal.tsx` stops the submit at the dialog).
