# Reviews

What the team does with buyers' reviews (Phase 8, built 10 Dec 2026). Plan, impact map and every role: `norave-workspace/08-strategy/tech/PHASE-8-REVIEWS-PLAN.md`. The buyer's side (who may review, the write sheet, the product page, the request email's channel): the store's `docs/REVIEWS.md`.

## The rules the screens follow

- Nothing a buyer writes shows on the store until it is approved here. A review is never edited by the team and never hidden for being negative.
- Hidden only for a reason from the fixed list (`HIDE_REASONS`): words the review rules do not allow, personal details, not about the piece, points to another shop or offer. The buyer reads the reason on their order. A photo that is not of the piece: **Approve without photos**.
- A piece that went back (its order is no longer delivered, or it is in a return not refused or called off) is never shown on the store, whatever the team said: the store's `commerce.line_went_back`, read here too.
- The average shows on the store only from 3 shown reviews.

## The Reviews page (8b), under Products

- Tabs Waiting (oldest first, the queue), Shown, Hidden, All. Each card: the piece, size and colour, stars, words, photos, the order and "Verified buyer, <first name>". Narrowed to a product, an order or a person when opened from one (`/reviews?tab=all&order=`, `product=`, `person=`).
- **Approve**, **Approve without photos**, **Hide** with a reason, **Show again** on a hidden one (words only if its photos were held back, and the card says so), and one **Reply** (save, change, remove).
- Each answer is a signed store call (`POST /internal/v1/reviews/{id}/{action}`) carrying the `updated_at` the card was read at. If the buyer changed the review since, the store refuses: "The buyer changed this review a moment ago…", the page reloads it and a reply being written is kept. A store that refuses for another reason says to check the store connection, never to try again.
- Audited with before and after; the Audit log reads them as sentences ("Approved the review of Classic Leather Belt, without its photos", "Hid the review of …: personal details", "Replied to the review of …").

## Who may do what

| Role | Sees | Does |
|---|---|---|
| Owner, admin | Reviews, the request journey | Approve, hide, reply; switch the journey on or off |
| Editor | Reviews, the request journey | Approve, hide, reply; the journey's words ("Only owners and admins switch journeys on or off.") |
| Operations, finance, viewer | Reviews, read only | Nothing ("Only owners, admins and editors answer reviews.") |

`catalog.view` reads, `reviews.manage` answers; both checked on the route and in the service.

## Where reviews show elsewhere

- **The order** lists its pieces' reviews and links to them; **the product** and **the person** link to theirs.
- **Demand** has a Reviews column (shown count and average) opening the piece's shown reviews (8c).
- **Journeys**: "Asks for a review" (8d), off until an owner or admin switches it on; 3 to 30 days after delivery, 10 by default; one email per delivered order with a kept piece not yet reviewed, never while a return is open, never for a test order.
- **Blinking Dot** `review_new` (quiet, `reviews.manage`): a review written or changed and waiting; clears when answered (`docs/BLINKING-DOT.md`).
- **Live**: "Wrote a review" with the piece and the stars.

## Search and connected apps (8e)

- **Search bar**: reviews by the piece's name (close spellings too), the buyer's first name, the words or the order's number, waiting first, each with its stars, where it stands, the order and the first name, opening Reviews on its order. The row never repeats the words, because it also reaches connected apps (`docs/SEARCH.md`).
- **Apps**: `get_reviews` reads a tab with its counts (the buyer's words and first name come as `outside_words`); `answer_review` approves, hides or replies after the person says yes, and always sends the `updated_at` it read (`docs/MCP.md`).

## The review rules page

The store's review rules and the Privacy page's reviews part are written in Site content as drafts (8e) and go live only when the owner says yes.

## How it fits (U5, 19 Dec 2026)

A buyer of a piece with sizes may say in their review how it fitted (store 00056). Each review card shows it ("Fit: true to size", "Fit: runs small", "Fit: runs large") and `get_reviews` carries it as `fit`. It is the buyer's own answer and nobody here changes it. Hiding or showing a review moves the store's "Most buyers say" line, as it moves the review count. Roles are unchanged: owners, admins and editors hide or show reviews.
