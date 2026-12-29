# Search and Google Shopping

What Mission Control asks of a product so Google can show it. The plan behind it: `norave-workspace/08-strategy/tech/REACH-PLAN.md` (R1 to R8). What the store does with it: `norave-store/docs/SEO.md`.

## Made for (R4)

- **Where (H9, 29 Dec 2026):** a new product asks it as step 2 of 4, with nothing chosen beforehand. After that it is at the top of the product page, in "Where it shows", with a line for each store: shown or not, its trending rail, and See this store. Men, Women or Everyone, never empty. A product made without it (an agent that leaves it out) starts as Men.
- **Different sizes for men and women:** "Make a women's version" (or men's) on the same card makes a new draft for that store with the photos, words, colours and categories, and none of the sizes, size chart, fit note, picks or search words. The same sizes for both is one piece for Everyone, with one price and one stock.
- **How it is kept:** `catalog.products.made_for` (migration `00116_made_for.sql`), on the product row like the fit note, so a working copy, a publish, the history ("Made for"), a restore and a duplicate carry it. A version from before R4 has no Made for; restoring it keeps today's choice.
- **Who:** `catalog.manage` (owners, admins, editors). The others see the choice switched off, under the editor's "Your role can look at products but not change them."
- **MCP:** `create_product` starts as Men and tells the agent to ask, `update_product` takes `made_for`; `duplicate_product` with `for_side` makes the other store's version.
- **The store reads** `catalog_public.product_audience_v1`. **Release Mission Control first:** the store's product page asks for that view and fails without it.

## The small photo reminder (R4)

Readiness says "The first photo is too small for Google Shopping. Choose a larger one." It is a reminder and never stops a publish. Google takes 500 by 500 or more for every kind of product, enforced from 31 Jan 2027 (`googleMinSide` in `internal/catalog/readiness.go`).

What is measured is the copy the store sends, its widest 4 by 5 cut (else the widest uncropped one), not the original: copies are made 320, 640, 960 wide and up and never larger than the photo, so a photo 600 wide reaches Google 320 wide.

## Material

The store reads the material from the product's Details: the first row named Material or Leather, in any letter case. The help line above the Details says so.

## The Journal (R5)

- **Where:** the page editor, the Journal card: a switch, the cover, the date and an excerpt of up to 200 letters. In Pages the stories have their own group, Journal, newest first with their day.
- **How it is kept:** `story` on the page inside the site document (`internal/site/pages_story.go`), so there is no migration, and drafts, history, copies and a restore carry it. A page that never was a story stores nothing new. Switched off, the words are kept.
- **The date:** left empty, the first publish sets that day (IST). A day to come is refused.
- **Before publishing:** a story shown on the store needs a cover and its description (`STORY_COVER_MISSING`, `STORY_COVER_ALT_MISSING`). The excerpt is optional; the store then shows the search description.
- **Changing the photo** (24 Dec 2026): a newly chosen photo brings its own description from Media, or an empty box when it has none, never the last photo's words. Moving only the focus point keeps the words. This is the same for every photo section and the home photo.
- **The cover is a photo section**, so the media library counts it as in use and publishing refreshes its address.
- **Links:** `/journal` is accepted and offered in the page picker only while a story is on the store. "journal" cannot be a page's own address.
- **The line under its title** (26 Dec 2026): Site, Words, New store words, Journal: `frame.journal_intro`, up to 160 letters, with a default, Restore and the AI menu. Pages links to it. `update_site` takes it over MCP.
- **Photo previews** (26 Dec 2026): under a chosen photo the editor shows, small, how the store cuts it (a photo on a phone and on a computer, a portrait, a story's cover) and follows the focus point. A photo inside a story says it is shown whole. The shapes are kept in `section-image-field.tsx`; change them there when the store's shapes change.
- **Page rows are links** (26 Dec 2026): the row itself is the link. A button's link stretched over a row loses taps, because pressing the button moves its tap area.
- **Who:** `content.edit` (owners, admins, editors). The others read it.
- **MCP:** `save_page` takes `story`, `story_date`, `excerpt`, `cover_id` and `cover_alt`. A new `cover_id` drops the old photo's description, so a new one must be given.

## Where visitors come from (R8a, 24 Dec 2026)

The store names the source of each visit (the rules are in the store's `docs/SEO.md`). Mission Control's words for them are `SourceLabel` in `backend/internal/analytics/sentences.go`, used by Live, Visitors, Demand, Bags left and People, and `SOURCES` in `frontend/src/features/visits/lib/visits.ts` for the filters, with an icon each in `visit-parts.tsx`. A new source needs all three. Bing, DuckDuckGo, Yahoo and Pinterest visits from before this change stay under Another site.

## Google search (R8b, 25 Dec 2026)

The Google search page (`/google-search`, under Visits, `analytics.view`, every role) shows what Google Search Console says about the store: times shown, clicks, average place, the searches people typed and the pages Google showed.

- **The key:** a Google service account's key file, pasted by the owner in Integrations, Google Search Console (setup steps: `norave-workspace/08-strategy/tech/ACCOUNTS-SETUP.md`). It is checked on save and locked in the Vault. Only Google's own address is ever asked for a pass, never the one written in the file, and no error repeats the key.
- **When it reads:** the `google_search` job is asked on every worker run and reads only when due: 20 hours after a good read, 2 hours after a failed one, at once after a new key. On localhost run it by hand: `go run ./cmd/worker google_search`.
- **What it reads:** only days Google calls final. The first read goes back 120 days, and every later one reads the last 7 days again (`internal/googlesearch`). Tables: `ops.google_search_days`, `ops.google_search_rows`, `ops.google_search_sync`.
- **Days:** they are Google's own (Pacific time) and come 2 to 3 days late. Days before the first one Google sent, and after the last settled one, are left out, never drawn as zero.
- **The three kinds of search:** with the brand's name, without it, and those Google keeps private because few people typed them. So the list never adds up to the total.
- **AI answers:** Google reports how often the store showed inside its AI answers. The line is drawn only when Google sends it. If Google refuses that one question, the rest is still read.
- **A problem** is said at the top of the page in plain words with the step that is missing, and the last good numbers stay.
- **MCP:** the `google_search` view of the `analytics` tool. The searches come as `outside_words`, since anyone can type anything into Google.
