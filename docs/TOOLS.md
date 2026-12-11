# Tools

## Navigation change, 12 Dec 2026

Tools opens a card directory. QR code and Visiting card each open their own page,
with an All tools link back. Barcode scanner opens the existing scanner. The
owner's local workspace links stay in an On this Mac section.
Google Maps scraper is also available from Tools and keeps its existing entry
under Leads. Both open the same search sheet and save into the same lead list.

## Impact map

| Area | Effect |
| --- | --- |
| Tools | Choose a maker before its form loads. Each maker has its own address and keeps its existing preview and download behaviour. |
| Navigation and search | Tools stays highlighted on its child pages. Search opens each maker directly. |
| Barcode scanner | An additional entry to the existing camera and barcode lookup. The top bar shortcut remains available. |
| Google Maps scraper | An additional entry to the Leads search sheet. Availability comes from the server; an unavailable tool explains why and links to Leads. Successful saves are announced with a link to the lead list. |
| Roles | Owner, admin, editor, operations, finance and viewer keep catalog.view access to both makers and the scanner. Only the owner in local development sees the workspace links. Existing server permissions remain in force. |
| Google Maps roles | Only people with leads.manage see its card: owners, admins and operations under the current permissions. Editors, finance and viewers have no entry. Search also respects this permission. |
| Connected apps | Visiting card instructions link to its new page. No API changes. |
| Store | Generated QR codes still point to the configured store. Visiting cards still use the brand and contact details from Mission Control. No shopper screen or publishing change. |
| Business data | No changes to stock, products, rails, orders, invoices, GST, money, makers, Amazon, analytics, people, emails, permissions or audit writes. |
| Blinking Dot | None: this changes how existing utilities open and creates no new team event. |

## Other features reviewed

- **Barcode scanner:** include in Tools because it is a standalone lookup utility.
- **Instagram downloader and Workspace documents:** already available below the
  makers; keep as visible local cards with their existing owner restriction.
- **Barcodes and label printing:** keep with the catalog. The barcode screen
  manages assignments, imports and replacements; printing needs selected sizes.
- **Bill scanning:** keep with Expenses, where the scanned bill becomes an expense.
- **Image cropping and descriptions:** keep with Media and the selected image.
- **Google Maps scraper:** keep under Leads and also include in Tools, as requested.
  Google Places search and CSV import remain with Leads.
- **Share links:** keep with Store because these manage published collections and
  lookbooks, expiry and access, rather than making a disposable file.
- **AI bots, exports and operational scanners:** keep with their settings or
  relevant business records. No additional standalone maker was found.

Main regression risks are
navigation, search destinations and role visibility; the maker components and
their server endpoints are reused.

## Review and verification

## Visiting card shared defaults, 12 Dec 2026

Save updates shared defaults for the team, excluding the name. Name always starts
from the signed-in account and can still be changed for an individual print.
Reset refills the form from the brand, production shop address and signed-in
account; Save is required to make that reset the shared default.

Impact map: the Tools API gains a versioned shared template, stored in the
content schema, with each save and its audit entry committed in one transaction.
Owners, admins and editors (content.edit) can save. Operations, finance and viewers
can read, reset their form, preview and download, but cannot change team defaults.
The production shop address defaults to norave.in without a scheme, independent
of local preview URLs; every printable field has a source in the initial defaults.
The phone falls back to the existing visiting-card number, +91 78885 97199,
approved by the owner for this purpose. Audit records old and new template
fields and the actor; existing audit.view permissions still govern history.
Connected-app instructions cover the new route. Blinking Dot: none, because this
changes a shared print template without creating an operational event. Store
content, publishing, stock, orders, finance, emails and the print design are not
changed. An outdated tab is refused instead of overwriting another person's save.

Verification: production build, frontend type checking and lint passed. Frontend
tests cover shared save without the name, Reset, viewer access, stale saves,
previews, validation and the audit sentence. Backend race tests cover the tools,
config, site, audit and MCP packages. A development database test verifies saving,
personal names, before/after audit data, stale versions, no-op saves and rollback
when audit recording fails; all its mutations are rolled back. Route tests refuse
restricted roles, missing versions and shared names. MCP route coverage passed.
The new migration was applied to development. No browser test was run for this
change, as requested. The visiting-card work remains uncommitted.

## Directory verification

Code review and Ponytail review covered routes, role checks, search, the shared
scraper and its query lifecycle, external links and UI states for the private
team's normal use. The review found and fixed three issues in the new Maps entry:

- A failed background availability check could close the scraper and lose its
  inputs. The sheet now keeps the last known availability; a regression test
  verifies its input survives the failure.
- Its search anchor was absent while loading. The anchor now exists in every state.
- Unavailable copy promised a Places search even without a Places connection.
  The fallback now points to managing leads without that promise.

No remaining blocking findings after rechecking these fixes. Production build,
type checking, changed-file lint, 28 focused frontend tests and the MCP how-to
tests passed. The full frontend run passed 1,802 tests; its one redirect-editor
timeout passed in an isolated rerun. Full lint had two existing warnings in
unrelated local browser scripts.

Headless browser checks passed the maker previews and downloads, search,
keyboard opening and closing, layout widths in both themes, and the Maps entry
from both Tools and Leads. The original six-role and signed-out checks passed
before Maps was added. The final role rerun was stopped at the owner's request
after the owner confirmed the UI works. No live Maps scrape or new lead save was
performed for this navigation change.

Skills used: impeccable, emil-design-eng, ECC react-patterns, browser-qa,
verification-loop, React review, code review and ponytail-review.
