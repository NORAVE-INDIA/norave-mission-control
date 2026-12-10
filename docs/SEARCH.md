# Search

Mission Control's search bar (Phase 1, built 3 Dec 2026). Ask for it by name: "add it to search".

## What a team member sees

- **Open it** with Ctrl K (⌘ K on a Mac), the Search box in the top bar, or a handheld scanner. Scan in the top bar opens the camera straight away.
- **Type** a name, an order number or its tracking number (Phase 5a5), an invoice number, a SKU, an email, a phone or a barcode. Close spellings are found too ("chelsae", "anouncement").
- **Results** come in groups: Pages, then each kind of record. A row can have rows nested under it on a thin line: a product with the sizes that matched its SKU or barcode, a page with the cards inside it.
- **Keyboard:** up and down move, Enter opens, Esc closes. On a phone each row is a full finger wide.
- **Roles:** a person sees only the kinds and pages their role may open. The server checks each kind's permission before it searches; order shoppers' names and emails only for roles with `orders.view_contact`.
- **A handheld scanner** works on every page. With a scanner open (Stock in, Stock count, Count arrival, packing an order, Find by barcode, Scan sizes in order) the scan goes there; otherwise search opens on that product. Scanning the barcode printed on an invoice (its number, Phase 3) opens search on that invoice. A scan that is not a barcode Mission Control reads says so.
- **Slow lists** never pretend: when a list could not be read in time the bar says "this may not be everything".

## What is found automatically, and what needs one line

| You add | Found by search | What to do |
|---|---|---|
| A new page in the menu (`src/components/shell/nav.ts`) | Yes, by its title | Nothing. Add `keywords` if people call it something else |
| A new card on the page that is open | Yes, read from the page | Give the card `<section id="x" aria-labelledby="x-title">` with its heading `id="x-title"`, as Site content does |
| A new card on another page, to jump straight to it | One line | Add `{ title, id, keywords }` to that page's `parts` in `nav.ts`. Site content has a test (`site-parts.test.ts`) that fails when a card is missing. A tab rather than a #part gives its own `href` (Campaigns' Calendar and Journeys: `/campaigns?tab=calendar`) |
| A new kind of record (expenses, codes, vendors, reviews) | One source | See below |

## Adding a new kind of record

1. **Query:** one `-- name: SearchX :many` in `backend/db/queries/search.sql`, then `sqlc generate`. Match with `word_similarity(q, name) >= 0.45` for close spellings and `ILIKE '%' || pattern || '%' ESCAPE '\'` for codes and emails; `pattern` is already escaped. Never return a field the role may not see.
2. **Source:** one entry in `Sources()` in `backend/internal/search/sources.go`: kind, label, the permission that opens that screen, and a `Find` that turns rows into `Hit`s (title, a short subtitle in plain words, the address it opens, nested children if parts of it matched).
3. **Icon (optional):** add the kind to `KIND_ICON` in `frontend/src/features/search/lib/icons.ts`. Without it the row shows the search icon; nothing else on the screen changes.
4. **Test:** a case in `backend/db/search_test.go` that finds the new kind by a misspelt name and never finds a deleted one, and the permission row in the role table test if the permission is new.

Kinds today: products (with their sizes), orders, people, invoices (by number, reference or buyer; `invoices.view`, Phase 3 step 3c1), size charts (by name; `catalog.view`, Phase 4 step 4a), redeem codes (by the code, opening it on Discounts) and creators (by name, close spellings too, opening Creators on them; both `catalog.view`, Phase 7 step 7e1). Expenses: by vendor (close spellings too), bill number or exact amount, recorded ones only, opening Expenses on them; `expenses.view`, which every partner also has (Phase 9 step 9b), so the search checks the partner flag as well as the role. Vendors: by name (close spellings too), GSTIN or what they make, switched off ones last, opening Vendors on them; `vendors.view` (owners, admins, finance, operations, and every partner; Phase 11 step 11a). Purchase orders: by number (PO-0007, PO 7), vendor (close spellings too) or the batch's product, newest first, with no amounts in the row, opening the PO; `purchases.view` (owners, admins, finance, operations; Phase 12 step 12a). Board cards: by what or the note (close spellings too), To do and Doing first, opening the board on the card; `board.view` (every role; Phase 12 step 12e). Share links: by name (close spellings too), switched on first, with what each shares and whether it is live, switched off or ended, opening the link; `catalog.view` (Phase 17 step 17a). Campaigns: by title (close spellings too) or code, with their state and days, opening the campaign's page; `campaigns.view` (Phase 15 step 15h). Returns: by their number (R-1026), the order's number or a piece's name (close spellings too), by the shopper's name or email only with `orders.view_contact`, the number typed exactly first, then open ones, each with its step, opening its order; `orders.view` (Phase 5b step 5b6). Their test is in `internal/app/returns_http_test.go`, as the database tests cannot write store orders; requests are never deleted. Reviews: by the piece's name (close spellings too), the buyer's first name (only the first name, as the Reviews page shows it), the words or the order's number, waiting ones first, each with its stars and where it stands, opening the Reviews page on its order; `catalog.view`, every role (Phase 8 step 8e). Orders and people open their sheet on Orders and People (`/orders?open=`, `/people?open=`; fixed in 5b6, they opened a missing page before).

Planned kinds, each added in its own phase (`norave-workspace/08-strategy/tech/ROADMAP-REVISED.md`):

| Phase | Kind | Found by | Permission |
|---|---|---|---|
| 8 | Reviews | the product, the reviewer's first name | catalog.view |
| 9 | Expenses | what it was for, who paid, the amount | money.view |
| 16 | Social posts | caption words | the social permission |
| 17 | Share links | what was shared | content.view |
| Existing, not yet in search | Credit notes (number, buyer), collections, batches (number), complaints (ticket, order) | invoices.view, catalog.view, batches.view, support.view |

## Later

- **Bigger lists:** the queries scan their tables (`shortcut:` note in `search.sql`). Add GIN trigram indexes when a table passes about 50,000 rows.
- **Search by meaning** ("something for a winter wedding"): only if the catalogue grows to thousands of products; then look at a search engine such as MeiliSearch.
- **MCP (Phase 18):** the same `Find` becomes a tool, with the same role checks.
