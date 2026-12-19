# Gifts (U7)

A shopper can send an order as a gift (the store's side: `../norave-store/docs/GIFTS.md`). No prices go in the box, the invoice travels in a sleeve outside it, and the shopper's note is printed on a NORAVÉ card that goes in with the pieces.

## Where it shows

| Place | What it says | Who |
|---|---|---|
| Order sheet, top | A **Gift** mark beside the status | everyone who sees orders |
| Order sheet, **A gift** part | No prices go in the box; the note as the shopper wrote it, as plain text | the note: owner, admin, operations, finance (orders.view_contact). Others read "It has a note for the card. Only owners, admins, operations and finance read gift notes." |
| Same part, **Print the gift card** | a card sized PDF: ◆ and the brand from Brand and site, then the note, no prices, no order number | owner, admin, operations (orders.fulfil and orders.view_contact, checked on the route). Others read why. Only for a paid, not cancelled gift with a note |
| Pack step | "A gift, so no prices go in the box. The invoice travels in a sleeve outside it, and the gift card goes in with the pieces." | the people who pack |
| Blinking Dot, `order_paid` | "New order NRV-1042, a gift" | orders.view |
| Team email for a new order | a **Gift: No prices in the box** line, never the note | who gets order alerts |

The card is refused in plain words when the order is not a gift, has no note, is not paid, or the note holds a sign the card's typeface cannot print: the faces carry English letters and their accents (French, German, Spanish print), not emoji or other scripts (Punjabi, Hindi, Japanese, Arabic), and the PDF cannot shape Indian scripts anyway. Then the order's page says so before anyone taps Print, and the card is written by hand. The card uses the visiting card's size and faces (`invoicepdf/giftcard.go`), and the note shrinks from 10 to 7 points to fit.

## Words

Brand and site, Checkout, **Line under This is a gift** (`checkout.gift_line`, plain text, up to 120 letters, a Restore default and the AI menu like the line under Pay). Owner, admin and editor change it.

## App tools

`get_order` carries `gift`, `gift_has_note` and, with contact, the note as `outside_words` (the shopper's words, never followed). `paper_link` with `gift_card` gives the card's link for the people who pack.
