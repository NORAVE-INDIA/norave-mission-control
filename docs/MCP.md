# Mission Control by MCP

Phase 18. Apps such as Claude Code, Claude and ChatGPT connect to a team member's account and act with exactly that
member's role. Plan and every decision: `norave-workspace/08-strategy/tech/S12F-MCP-PLAN.md`.

## Connecting

| App | How |
|---|---|
| Claude Code | `claude mcp add --transport http norave-mc https://<Mission Control address>/mcp`, then `/mcp` and sign in |
| Claude | Connectors, Add, Add custom connector, the same address |
| ChatGPT | Its Apps settings, the same address |

The app opens the NORAVÉ Connect page (`/connect`): sign in if needed, pick **Look only** or **Look and change**, enter a
fresh code from the authenticator app (or the password, for a member without a login code), and the app is connected. The Connected apps page (under Settings, `/connected-apps`) shows the address and the Claude Code command to copy, lists each app and disconnects it; owners see everyone's.

An app stops at once when the member disconnects it, changes their password, switches or resets the login code,
changes role, becomes or stops being a partner, or leaves (a database trigger, `admin.end_mcp_connections`), and when
a used refresh token comes back after its new pair was used (it was copied). The same refresh token sent again within
10 seconds by the same app while its new pair is still unused is a lost answer, not a copy: the unused pair is
withdrawn and a fresh one given (`ReplayMCPRefresh`; an access token notes its first use for this). A withdrawn pair is
kept, not deleted (`mcp_tokens.withdrawn_at`): it never works, and if its refresh token ever comes back the first
refresh was replayed by a copy, so the app is ended. The worker's daily `mcp_purge` job ends
connections with no live token left and clears codes and tokens a day past their end.

## How it is built (`backend/internal/mcp`)

- **Protocol:** the official Go SDK, stateless, one handler for the 2026-07-28 protocol and the older ones, at `/mcp`.
- **Sign in:** OAuth 2.1 with PKCE (S256). Apps identify themselves with their published client file (claude.ai,
  claude.com and chatgpt.com only). Metadata at `/.well-known/oauth-authorization-server` and
  `/.well-known/oauth-protected-resource/mcp`; tokens at `/oauth/token`; one hour access tokens and 30 day refresh
  tokens rotated on every use, all kept only as hashes (`admin.mcp_tokens`).
- **Tools call the screens' own routes in process** as the signed in person (`Server.call`), so the permission check,
  validators, audit row and live update are the screen's own. Every call is also one `mcp.tool_used` audit row, and
  every audit row it writes says which app it came through (`admin.audit_log.via`).
- **Tool cards (`card.go`):** every tool is one `Card` with its name, title, part, permission, kind (Read, Draft,
  Confirm, Approval, Direct), what it does, when to use it, what comes back, rules, what comes next, where to do it on
  the screen, its input schema and the routes it covers. The description and the MCP hints are built from the card.
  `TestEveryCardIsComplete` refuses a card with a missing field, a description over 1,500 characters, a dash or a
  plain NORAVE.
- **Server instructions (`instructions.go`):** under 4,000 characters (Claude Code cuts at 4,096), tested.
- **What MCP never does:** `how_to_in_mission_control` answers with the exact steps from `howto_steps.json`. A
  frontend test checks every page exists and every quoted button name is on a screen.
- **Lists:** each person's tool list is filtered by role, partner flag and Look only, sent with `ttlMs` 10 minutes
  and `cacheScope` private.

## Adding a tool

1. Write its card next to the tools of its part, with every field filled; `Run` calls the route with `s.get` or
   `s.call`.
2. Add it to `allCards()` (the order apps see).
3. Run `go test ./internal/mcp ./internal/app` (the card test and the end to end test).
4. A route that is never a tool gets a `howto_steps.json` entry instead.

## Tools so far

| Part | Tools |
|---|---|
| Help | `whoami`, `how_to_in_mission_control`, `check_words` |
| Search | `search` (emails masked), `whats_new` |
| Search | `mark_news_seen` |
| Store content | `get_site`, `site_changes`, `list_site_versions`, `save_page` and `update_site` (drafts), `site_preview_link`, `preview_email`, `send_test_email`, `publish_site`, `discard_site_draft` and `restore_version` (ask first; site, product or collection), `set_store_mode` (owners only, ask first: opens or closes the store and publishes it at once) |
| Catalog (F2a) | `list_products`, `get_product` (with prices, versions, changes, looks), `get_discounts`, `get_size_charts`, `get_sub_brands`; drafts: `create_product`, `update_product`, `set_product_photos` (the product's photos from the media library, main photo first), `draft_seo` (AI drafts a product's or collection's search title and description, saves nothing), `duplicate_product` (with `for_side`, men or women, it makes that store's own version: same photos and words, no sizes), `update_sizes` (adds sizes, or changes a size's colour, SKU or low stock mark; never whether it is sold); ask first: `set_size_selling` (stop or start selling one size), `schedule_price`, `end_price` (with the product and size: ends a sale running now or removes a price not started, checked before asking), `save_discount`, `set_discount_active` (owners and admins), `save_size_chart`, `save_sub_brand` |
| Amazon (F2a) | `amazon_check`; `run_amazon_check`, `set_amazon_sku` (audited, no shopper effect). The listings report file is uploaded on the screen |
| Collections and rails (F2b) | `list_collections`, `get_collection` (with versions, changes), `product_categories` (E2b, one product in every category), `get_rails`, `get_looks`, `get_share_links` (openings with emails masked); drafts: `save_collection`, `set_collection_products`, `set_product_category` (E2b, one product in or out); ask first, live at once: `update_trending`, `update_clothing_rail`, `save_look`, `set_look_pins`, `set_look_photos` (a scene's closer photos, H6), `reorder` (collections, looks, both rails), `save_share_link`, `set_share_link_active`; `update_clothing_rail` action model sets or takes away a piece's 3D model (F2c) |
| Photos (F2c) | `get_media` (list, bin, one photo with where it is used); `upload_photo` and `finish_upload` (Direct): the Media screen's signed upload address, the app PUTs the file itself (Claude Code with `curl -T`), then finish with alt text; an app that cannot send a file may send a photo under 700 KB as base64, which the server sends on and finishes at once (the 1 MB request limit decides the size); `rail_model_product_id` starts a 3D model the same way; ask first: `update_media` (alt text, crops), `look_fit` (a new 2:3 look photo, the original stays). A tool call gets the media routes' longer time limit (`mcp.IsLongRoute`), since finishing a large photo takes longer than the usual 15 seconds |
| Stock (F3a) | `change_barcode` (Approval; owners and admins): a new code, NORAVÉ's own code or none for a size whose barcode is set, with `last4` of the code it has now |
| Stock (F3b) | `find_barcode` (by code, as the scanner), `get_barcodes` (the Barcodes page by tab, or one size's history); `assign_barcode` (Confirm, barcodes.assign: codes for sizes of one product, or NORAVÉ's own for one size or every size without one; a size with a code is never changed here); `adjust_stock` (Confirm, stock.adjust: add, remove or set with restock or adjustment and a note, a whole number of pieces, 0 or more; the preview shows the stock before and after); `receive_stock` (Confirm: pieces that came for sizes of one product); `count_stock` (Confirm: the preview compares each count with Mission Control's stock; `on_hand` from before counting stops the count when a sale moved it). Stock in and stock count send a fresh Idempotency-Key, as the screens do; the confirm key already lets each change run once |
| Batches and delivery (F3c) | `get_batches` (the list, narrowed with `show` to what a Batches tile counts: `open`, `moving` or `due`; or one batch with its sizes, numbers and the steps open for it); `plan_batch`, `update_batch` (what is not sent stays), `close_batch`, `batch_go_ahead` (maker, cost only for those who keep costs, `bis_ok` only after the person is told), `dispatch_batch`: Confirm, batches.manage; `open_batch` (the product turns Pre-order), `batch_new_date` (once, later, shoppers emailed), `batch_arrived` (held pieces stay with orders, the rest into stock): Approval, the person's code on the Approve page. Every batch step sends the version read and is refused when the batch moved or its state does not allow it. Calling a batch off refunds orders, so it stays on the screen (`how_to`). `get_delivery` (orders.view), `update_delivery` (Confirm, delivery.manage; ready days, the courier's working days that set the store's arrival dates (19f3), road days and couriers; what is not sent stays) |
| Orders, look (F4a) | `list_orders` (a tab or a search by order number or tracking number, with the counts per tab), `orders_today`, `get_order`: orders.view. The shopper's name, email, address, phone and the team's notes come only when the call sends `contact: true` and the role has orders.view_contact; each time is an `mcp.contact_shown` audit row. The tools send `?contact=0` otherwise, which the order routes honour (the screens never send it). What a shopper typed (the address note, a reason to cancel, a gift note) comes as `outside_words`. `paper_link` gives the Mission Control address that opens or prints an order's invoice, credit note, piece labels, box photo or gift card, or for up to 50 orders the invoices, labels or courier handover sheet together, after checking the person's role and that the paper exists. `get_order_alerts`, `set_order_alerts` (Direct, the person's own) |
| Fulfilment (F4b) | Confirm, orders.fulfil: `pack_orders` (1 to 50 orders into one kind of box, each with its invoice; always through Pack together, so one refused never stops the rest), `ship_orders` (one order with any courier from the delivery settings and its charge, or many with Shiprocket; shoppers emailed at once), `hold_order`, `release_order`, `change_order_address` (the whole address, only before packing), `correct_tracking`, `mark_delivered`, `mark_came_back`, `undo_came_back`, `send_again`. `keep_order` is Confirm, orders.refund. `answer_return` (5b2) approves a return or exchange, or refuses it with the reason the shopper is emailed; its preview names the request and refuses one that has moved on. `book_return_pickup` (5b6) books an approved return's pickup with Shiprocket (never a test order; the preview says the wallet pays), saves one booked by hand, or asks Shiprocket again after a failed pickup; `check_return_piece` (5b6) checks pieces in as fine (back in stock) or not fine with why and a note, never more than are left, a fresh key per confirmed check. The barcode scan, photos, settling and refunds stay on the screen (`how_to`). Direct: `add_order_note`, `set_box` (box and e-way bill number). Every preview reads the order and refuses what the route would refuse (state, hold, a request to cancel, an old version, the box, the courier and tracking number by the orders package's own checks), so nothing the person says yes to fails after. Cancel and refund stay on the screen (`how_to`) |
| Shiprocket (5a) | Read, orders.fulfil: `get_couriers` (the couriers that reach a packed order's pin code with price, days and rating, Shiprocket's pick, and the wallet; prices only for roles that see money). Confirm, orders.fulfil: `book_shiprocket` (one packed order with a courier, or Shiprocket's pick; the preview names the courier and price, and outside production says real booking works only on the live Mission Control), `book_together` (one round of about 10 seconds over the packed orders named; the app sends `left` again), `ask_pickup_again`, `cancel_booking` (a half booking, before dispatch), `mark_address_right` (the address check, 5a1). The store's arrival day by pin code (5a4) has no tool: it reads Delivery (`get_delivery`, `update_delivery`) |
| Complaints (F4c) | Read, support.view: `get_complaints` (the list with its counts, or one complaint with its conversation; what the shopper wrote comes as `outside_words`, the shopper's name and email only with `contact`, recorded). Confirm, support.reply: `answer_complaint` (reply or close; the store emails the shopper; the preview refuses a closed complaint and words the store would not take). Direct, support.reply: `add_complaint_note` (closed complaints too; the shopper never sees it). A note is its own tool because a tool either asks first or does not. Finance reads, owners, admins and operations answer, editors and viewers have none |
| Reviews (8b, docs/REVIEWS.md) | Read, catalog.view: `get_reviews` (a tab of reviews with its counts, narrowed to a product, order or person; the buyer's words and first name come as `outside_words`). Confirm, reviews.manage: `answer_review` (approve with or without its photos, hide for a listed reason, or reply; every answer, a reply too, sends the `updated_at` read, so words the buyer changed since are refused until read again). Every role reads, owners, admins and editors answer |
| Dashboard and analytics (F5) | Read, dashboard.view: `dashboard` (the overview for a range, this month when left out, and what stands right now; each part only for roles that see it on the screen, one tile that cannot be read says so and the rest still come). Read, analytics.view: `analytics` (one `view`: live, live_minutes, today, visits, days, hours, funnel, demand, audience, bags_left, google_search (Google Search Console; the searches typed come as `outside_words`), season (what each festive look did beside the days before, W6), searches (the Shop search log, with `show`: all, nothing, let_go, closed or rules; the shopper's words and the reading come as `outside_words`); the screens' own routes with the same range, so the numbers always match, and a sentence naming the range and the screen; visits takes `did`: midnight_seen or midnight_skipped; visits and funnel take `side`: men, women, both or none (a visit that opened both counts under men and under women, H7b), and audience splits `by=side`; an argument the view does not take is refused) and `get_visit` (one visit's steps, no visitor identifiers). What a visitor's link or browser decided (source, campaign, city, region, addresses, sentences built from them, and audience splits by source, campaign or city) comes as `outside_words`: anyone can open the store with a campaign that reads like an order. A new visitor written field joins `visitFields` or the view's list in `tools_analytics.go` |
| People and leads (F6a) | Read, people.view: `get_people` (the list with account counts, one person, or the person behind a visit; phone and email always masked, even for managers, through `?contact=0` on `/people/{id}`, so no reveal is recorded) and `get_lists` (the lists, or one list's joins by day). Confirm, people.manage: `person_action` (sign out, block, unblock; refused before asking for someone with no account, already blocked or not blocked) and `mark_list_told` (says how many people; every new batch has no told date). Leads, leads.view and leads.manage: `get_leads` (list with counts by status, one lead, the background search), Direct `find_leads` (one Google Places search a call), `scrape_leads` (start or stop), `save_lead` (one by hand, or change kind, status, notes, follow up; what is not sent is kept; `add_note` adds a line to the notes on the server, refused once they would pass 2,000 letters), Confirm `import_leads` (up to 200 rows sent in the call) and `delete_lead` (its own tool, because the shared `delete` is only for roles that edit the catalog and operations work leads). A person's name, their source and device, and what Maps or a business's page said come as `outside_words`. Leads typed in the chat are labelled by hand: `POST /leads` marks a save from Google only when a place carries a Maps id or link. Merging or removing a person and downloading a list or the leads stay on the screen |
| Campaigns (15h) | Read, campaigns.view: `get_campaigns` (the list or matching words, one campaign with its emails, how many they reach now and whether only the team gets them, a calendar month, or the journeys). campaigns.edit: Draft `save_campaign` (new, or only the fields named over the campaign at its version, the discount included; an empty `discount_id` takes it off) and `save_campaign_email` (a new draft, or only the words named on a draft); Direct `campaign_image_prompt` (written from an idea or saved as given) and `send_test_campaign_email` (a saved campaign email or a journey's, to the member's own address); Confirm `save_journey` (the words and wait named, over the `updated_at` read). campaigns.send: Confirm `send_campaign_email` (send now or at a time, call back, stop; the preview names how many it reaches, what its button does with the discount, and outside production that only the team's addresses get it) and `switch_journey`. People, the download, the send log, deleting, the email pictures and the calendar link stay on the screen (`how_to_in_mission_control`) |
| Invoices, GST figures and seller (F6b1) | Read, invoices.view: `get_invoices` (the list, one invoice, or with `products` the sizes ready for a line) and `gst_returns` (one month's GSTR-1 tables and GSTR-3B figures, buyer names as `outside_words`, no file). The buyer's name, phone, email and street address are left out of every invoice answer unless `contact` is asked on `get_invoices`, which is recorded like orders (`mcp.contact_shown`); a search (`q`) needs `contact` too, as it also finds buyers by name, phone or email. City, state and GSTIN stay, as the tax depends on them, the city quoted as `outside_words`. invoices.issue: Read `preview_invoice` (the tax, nothing saved), Draft `save_invoice_draft` (a new form, or only the fields that change laid over the saved draft, read in process so the hidden buyer details are kept; an unknown field is refused), Confirm `issue_invoice` (says the next number, the date and the money; refused before asking with what is missing), `email_invoice` (to the buyer's email on the invoice unless another address is given; the preview masks it) and `discard_invoice_draft`. seller.view: `get_seller` (the details, versions, state codes and the e-way bill limits; no signature picture). Approval, seller.manage (owner): `change_seller_details` (only the words and numbers; the logo and signature are carried over unchanged and change on the screen). Cancelling an invoice, the GST files, the e-way bill limits, the logo and the signature stay on the screen |
| Money reports, payouts and costs (F6b2) | Read, money.view: `money_report` (one `view`: profit for a financial year by its April, margin for a range narrowed by one order, product or batch id, the month's Razorpay payouts, or one payout; profit and margin also need costs.view, as their screens do; an argument the view does not take is refused, so the numbers are never quietly different from what was asked; every answer is the screen's own JSON, checked equal in the test). Direct, money.view: `check_payouts` (Check now) and `mark_payout_reviewed` (a Razorpay id checked by shape before it goes in a route path; marking twice changes nothing). costs.view and costs.manage (owners, admins and finance, as the screen): Read `get_costs` and Confirm `set_cost` (paise, every active size unless some are named; the sizes must be the product's own and active, and the cost, vendor and first day are checked like the form before asking, so a confirmed cost is never refused; the preview names the product, sizes, price and first day). Razorpay's own words in the payouts answers (a sync problem, a payment method) come as `outside_words`. Settlements between partners belong with expenses (F6b3). The downloads for the CA stay on the screen |
| Expenses, bills, recurring costs, partners and settling up (F6b3a) | Read, expenses.view (every partner too, as the screen): `get_expenses` (one `view`: a month's list, one expense with a link for each bill that opens in the person's signed in browser, balances, the month's input credit, or the recurring costs) and `get_partners`. expenses.manage: Confirm `save_expense` (a new form, or only the changed fields laid over the saved expense with the `version` read, so a save made since is refused as a conflict; an unknown field, or `version`, `partner_revision` or `confirm_duplicate` inside `fields`, is refused; the same bill twice is refused unless `same_bill_again`), `save_recurring_expense` and `set_recurring_state` (pause, resume, end; both with the version), `save_settlement` (refused before asking when a partner id is not one of the partners) and `delete_expense` (an expense or a partner payment, with a reason; separate from the shared `delete`). Direct: `mark_input_credit` (seen with its GSTR-2B month, blocked, or none; owners, admins and finance), `upload_bill` (a signed upload address, or a bill under 700 KB inline), `finish_bill`, and `read_bill` (the payee and bill number as `outside_words`). A partner without money rights sees and changes only what they added or paid. Changing the partners and the month's download stay on the screen |
| Vendors, BIS licences and purchase orders (F6b3b) | Read, vendors.view (money roles, operations, every partner): `get_vendors` (the list, or one with its spend, purchase orders and BIS licences, each licence file with a link that opens in the person's signed in browser). vendors.manage (owners, admins, finance): Confirm `save_vendor` (a new one, or only the changed fields laid over the saved vendor at the version read; only `active` sent reads "Switch off"), `vendor_from_lead` (also needs Leads rights, so owners and admins; a lead already made answers that vendor), `save_licence` and `remove_licence` (at the licence's version), Direct `upload_licence_file` (a signed upload address, or a file under 700 KB inline; its id goes in `file_token`). Read, purchases.view: `get_purchase_orders` (list, one, running low, or the form's vendors, batches and sizes; prices left out for operations). purchases.manage: Confirm `save_purchase_order` (a draft only, at its version; lines replace all lines) and `set_purchase_order_state` (order, cancel, close short; the state rules are checked before asking; footwear from a maker with no BIS licence in force is refused until `bis_ok` after the person says to order anyway). Confirm `receive_purchase_order` (owners, admins and operations: pieces that came against an ordered order, each size once; more than ordered only with `over`; a batch's order comes in with `batch_arrived`). Changes are refused before asking when someone saved since (`version`) |
| Team, board, AI, system and audit (F6c) | Read, board.view: `get_board`; board.use (every role but viewer): Direct `save_board_card` (new, or only the changed fields at the card's version; lane changes only through `move_board_card`), Direct `move_board_card`, Confirm `remove_board_card` (cards the person made or that are for them; owners and admins any). Read, catalog.view: `qr_link` (a link that opens the QR code in the person's signed in browser; store paths and https only), `get_ai_settings` (bots, models, or whether Write with AI is ready). ai.manage (owners, admins): Confirm `set_ai_bot` (prompt, on or off, or back as built) and `set_ai_model` (a model, or back to the one chosen). Read, system.view: `get_system` (status, jobs, services). Read, content.view: `get_outbox` (counts; the list with a status for owners and admins); Confirm `outbox_action` (retry or set aside one or all failed store updates). Read, integrations.view: `get_integrations` (each service with how many settings are saved and its last test, and which payments run; never a key or a hint). Read, audit.view: `get_audit` (who, what, which record, when and through which app; before, after and the address stay on the Audit screen). `get_batches` with `orders` lists a batch's orders; one invoice in `get_invoices` carries its `paper_link`. **Every route has a tool, how to steps or a written reason:** `TestEveryRouteHasAToolOrSteps` (internal/app) walks the real router and fails for a new route with none of the three. Routes answered by steps are listed in each entry's `routes` in `howto_steps.json`; screen only routes (the Connect and approval pages, the Blinking Dot's seen marks, single item versions of a bulk tool) sit in `noToolOnPurpose` with why |
| Close (security) | `ecc:security-review` of the sign in, tokens, the Connect and Approve pages and every tool: no findings. ZAP baseline scan of staging's Connect and Approve pages (7 Dec 2026): no failures. Fixed: the cross-origin opener and resource policies (`same-origin`) on every page. Left as decided: inline scripts and styles in the script policy (prebuilt pages write their data inline, see `security-headers.ts`), photos from any https address, no cross-origin embedder policy (it would block the robot check's frame and the photo store), and the edge keeping the prebuilt page shells (they hold no one's data) |
| Shared verbs | `publish`, `unpublish`, `archive`, `unarchive`, `discard_changes`, `delete`, `restore_deleted`, each with a `kind` and an `id`, all ask first. Kinds: product and collection (all), look, size chart and sub-brand (delete), photo (delete and restore_deleted; a photo still in use is refused, forcing it stays on the screen) |

`how_to_in_mission_control` also answers for a tool the person's role or Look only connection cannot use: its "On the screen" steps, who can, and why not (an editor asking to change a price gets the Prices steps and "Owners and admins").

## Asking first

A Confirm tool's first call changes nothing. An app that can show a confirm box (MCP 2026-07-28 form elicitation,
Claude Code) gets an "input required" answer and the person's Accept runs it; any other app gets the preview and a
one time `confirm_key` (`admin.mcp_confirms`: bound to the connection, the tool and a digest of the exact inputs,
10 minutes, once; a repeat answers the first result).

A box that comes back without a Yes ("decline", "cancel", or Accept without the tick) changes nothing and falls back
to the preview and its `confirm_key`, so the person can say yes in the conversation instead (owner, 9 Dec 2026: a yes
counts in the box or in the conversation). Reason: Claude Code in an editor cannot show the box and declines it on
its own, so no change could ever be confirmed there.

### Everyday changes without asking (owner, 1 Jan 2027)

The owner had to tick "Go ahead" for every photo, price and publish. On Connected apps an owner turns off "Ask me
before everyday changes" for their own app, with a fresh code (`PUT /v1/mcp/connections/{id}/ask-first`,
`mcp_connections.ask_first`, on for every new connection). A Confirm card marked `Everyday` then runs on the first
call; every other Confirm card still asks, and Approval cards still need the code. `TestOnlyEverydayToolsRunWithoutAsking`
holds the whole list (publishing, photos, looks, rails, size charts, prices, stock); adding one is the owner's decision.
Never everyday: money going out, orders, messages to shoppers, deletions, opening or closing the store. `publish_site`
refuses a draft that opens or closes the store through an app that no longer asks.

- **Still asks inside an everyday tool (`StillAsks`):** a call that deletes, which is replacing a draft (`restore_version`),
  removing a price not started (`end_price`) and taking a 3D model away (`update_clothing_rail`).
- **Never twice (`Adds`):** receiving or adjusting stock and making a look, size chart or sub-brand claim their own inputs
  for two minutes; the same call again answers `already_made`. A refused call gives its claim back.
- **Roles:** owners only, and only their own app (checked on the server, and again in the query and on every call, so a
  lowered role asks again). The other five roles see the switch with "Only owners can turn this off."
- **An app can never turn it off:** no tool calls the route, and it needs the code.
- **Trail:** `mcp.ask_first_set` in the audit log; every change keeps its own row with the app's name.
- **Blinking Dot:** none, the owner made the change themselves and the audit log has it.
- A new sign in from the app is a new connection, so it asks again until it is turned off there too.

## Opening and closing the store (owner, 9 Dec 2026)

Only owners open or close the store from a connected app (permission `store.mode`, owners only; admins and editors
still can on the Site content screen). `set_store_mode` takes `state` (open, coming_soon or maintenance) and, to
close, the closed page's `title` and `body`: the instructions tell the agent to show the person the current words
from `get_site` part mode and ask which to use, and the tool refuses a closure without both. It refuses while the
draft holds any other unpublished change, so nothing else goes live with it, then saves the mode and publishes that
revision in one confirmed step (a draft saved in between makes the publish out of date, never publishes it).
Opening keeps the closed page's words for the next closure. `update_site` refuses part mode, and `publish_site`
refuses a draft that changes the mode unless the caller is an owner. Blinking Dot: none, the version history and
audit log record the publish, and the store itself shows the change.

## The Christmas and New Year look (W2)

`get_site` part season reads it and `update_site` part season drafts it: the look (off, christmas, new_year or dates),
each look's dates, strength, where the lights show, the pieces and the words (`words`, and `words_women` for the women's side; `men_only`
keeps the whole look off that side). While a look runs, its words stand in for the home page's opening words, and the piece in `ledge` stands in the lit window when it has a see-through photo
(`catalog_public.product_cutouts_v1`: the clothing rail's front cut-out first, then the product's own photos), else the
house hat does. It is saved whole, so the agent
reads it first and sends it all back. The server refuses anything but the words from anyone who is not an owner or admin, on save and on publish.

## Approvals (F3a)

A step the screens guard with a fresh code (changing a barcode once set) is an Approval tool. Its first call stores
the step in `admin.mcp_confirms` with `approval` true and answers with the Approve page, `<Mission Control>/approve#<key>`:
an app that can open a page (MCP URL elicitation) gets it as an "input required" answer, any other app gets
`approve_url` and `confirm_key`. The key sits after #, so it never reaches a server log; the page keeps it for that tab
only, takes it out of the address at once, and is open without sign in (`auth-gate.ts`) so it can keep the key before
it sends a signed out member to sign in.

On the page the same member (only theirs, only while the app is connected) reads the step, the app, the environment
and when it closes, and approves with their fresh code (the screens' step up, its limits and lockout) or says no. Both
are audited (`mcp.approval_approved`, `mcp.approval_cancelled`). The app then calls again with the key: the change runs
once, as the person, with the moment they approved as its fresh code, so the route's own step up check decides, and
only within 5 minutes of approving (`auth.StepUpWindow`). Other inputs, a used or cancelled key, or another
connection never run.

## Tools that update by themselves

1. `tools.lock`: a released tool is never renamed or removed and never gains a required input (`lock_test.go`).
2. Claude Code's update stream (`subscriptions/listen`) is held by the edge Worker (`edge/src/listen.js`) on the live
   room `mcp`; the API sends one `tools` note on its first start after a release whose tools changed
   (`admin.mcp_announced`, one row per environment, since local runs and staging share the development database), and the stream turns it into `notifications/tools/list_changed`. Deploy the edge and live
   Workers when they change (the release does it: the `deploy-edge` job in `ci.yml`).
3. Every list carries `ttlMs` 10 minutes, `cacheScope` private.
4. An app still on an older list gets one note per answer telling the person how to refresh, in Claude Code, Claude
   and ChatGPT.
