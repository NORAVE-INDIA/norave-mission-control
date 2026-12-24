# Search and Google Shopping

What Mission Control asks of a product so Google can show it. The plan behind it: `norave-workspace/08-strategy/tech/REACH-PLAN.md` (R1 to R8). What the store does with it: `norave-store/docs/SEO.md`.

## Made for (R4)

- **Where:** the product editor, Basics: Men, Women or Everyone. Every product starts as Men (the owner's decision 5). It is never empty.
- **How it is kept:** `catalog.products.made_for` (migration `00116_made_for.sql`), on the product row like the fit note, so a working copy, a publish, the history ("Made for"), a restore and a duplicate carry it. A version from before R4 has no Made for; restoring it keeps today's choice.
- **Who:** `catalog.manage` (owners, admins, editors). The others see the choice switched off, under the editor's "Your role can look at products but not change them."
- **MCP:** `update_product` takes `made_for`.
- **The store reads** `catalog_public.product_audience_v1`. **Release Mission Control first:** the store's product page asks for that view and fails without it.

## The small photo reminder (R4)

Readiness says "The first photo is too small for Google Shopping. Choose a larger one." It is a reminder and never stops a publish. Google takes 500 by 500 or more for every kind of product, enforced from 31 Jan 2027 (`googleMinSide` in `internal/catalog/readiness.go`).

What is measured is the copy the store sends, its widest 4 by 5 cut (else the widest uncropped one), not the original: copies are made 320, 640, 960 wide and up and never larger than the photo, so a photo 600 wide reaches Google 320 wide.

## Material

The store reads the material from the product's Details: the first row named Material or Leather, in any letter case. The help line above the Details says so.

## The Journal (R5)

- **Where:** the page editor, the Journal card: a switch, the cover, the date and an excerpt of up to 200 letters. The Pages list marks a story "Journal".
- **How it is kept:** `story` on the page inside the site document (`internal/site/pages_story.go`), so there is no migration, and drafts, history, copies and a restore carry it. A page that never was a story stores nothing new. Switched off, the words are kept.
- **The date:** left empty, the first publish sets that day (IST). A day to come is refused.
- **Before publishing:** a story shown on the store needs a cover and its description (`STORY_COVER_MISSING`, `STORY_COVER_ALT_MISSING`). The excerpt is optional; the store then shows the search description.
- **Changing the photo** (24 Dec 2026): a newly chosen photo brings its own description from Media, or an empty box when it has none, never the last photo's words. Moving only the focus point keeps the words. This is the same for every photo section and the home photo.
- **The cover is a photo section**, so the media library counts it as in use and publishing refreshes its address.
- **Links:** `/journal` is accepted and offered in the page picker only while a story is on the store. "journal" cannot be a page's own address.
- **Who:** `content.edit` (owners, admins, editors). The others read it.
- **MCP:** `save_page` takes `story`, `story_date`, `excerpt`, `cover_id` and `cover_alt`. A new `cover_id` drops the old photo's description, so a new one must be given.

## Where visitors come from (R8a, 24 Dec 2026)

The store names the source of each visit (the rules are in the store's `docs/SEO.md`). Mission Control's words for them are `SourceLabel` in `backend/internal/analytics/sentences.go`, used by Live, Visitors, Demand, Bags left and People, and `SOURCES` in `frontend/src/features/visits/lib/visits.ts` for the filters, with an icon each in `visit-parts.tsx`. A new source needs all three. Bing, DuckDuckGo, Yahoo and Pinterest visits from before this change stay under Another site.
