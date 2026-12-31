# Lookbook

## In plain words

A **look** is one photo of pieces worn together, with the products in it tagged by **pins**. A shopper sees the photo on the store, points at or taps a pin, sees the product's name and price, and taps again to open it. One look holds up to 8 products, and the lookbook holds up to 24 looks. A product can be tagged in as many looks as you like.

Each pin has a place on the photo, written as two numbers from 0 to 1. `x` runs from the left edge (0) to the right edge (1), and `y` runs from the top (0) to the bottom (1). So 0.5 and 0.5 is the middle of the photo. You never type these, they come from where you tap.

### Add a look

1. Open **Lookbook** under Catalog.
2. Choose **Add a look** and pick a photo from the media library, or upload one.
3. The new look is added at the end, hidden, with no products tagged yet.

**The photo.** Use a see-through PNG of the model on the locked look canvas: 1600 by 2400 pixels, the top of the hat at 4% from the top, the soles at 4% from the bottom, the body centred. Every look on the same canvas keeps the runway level on the store and puts the pins in about the same place each time (hat on the crown, belt on the buckle, boots on the shaft). The prompts and the script that locks the canvas are in the norave-post-maker skill (Lookbook look).

**A whole photo works too, for men and women.** A photograph with its background is added as a whole photo: it is told in that side's Lookbook (`/lookbook` or `/women/lookbook`) with its name, one line, its pins and up to four closer photos. On the men's side Mission Control first looks for a cut-out, and a photo that is not one is added as a whole photo by itself. A whole photo stays in the Lookbook it was added to and never joins the runway, so it cannot be set to both sides.

**Mission Control checks a cut-out when you add it**, and says plainly what is wrong:

| It refuses | Because |
|---|---|
| A solid background | the model was not cut out, so the photo is added as a whole photo instead (see above) |
| Not two wide by three tall | every look shares one shape, so the runway stays level |
| Too small (under 1200 pixels tall) | it would look soft on large screens |
| The model not full length in the middle | the figure must fill at least 80% of the height, stop short of the top and bottom edges, and stand within 12% of the middle |
| A photo uploaded before the check | its pixels were never read; upload it again |

**A cut-out that is off the frame is placed, not refused.** When the photo is a see-through cut-out but the model touches an edge (a shoe in a corner, as most background removers export), or the photo is not two wide by three tall, too small for the frame as it is, or the model is not in the middle, Mission Control opens **Place on the look frame** instead of an error. The model starts at the house place: 90% of the frame's height, in the middle, so head and feet sit on the same dashed lines as every other fitted look. Drag the model to move it (arrow keys too, Shift for bigger steps), change its size with the slider (82% to 98%, or less when the photo is small), or press **Reset**. **Add look** saves a new photo named "<original> on the look frame" in the media library and adds the look from it. Nothing is cropped: the frame grows round the photo with see-through space, so no part of the model is ever lost, and the original photo is kept as it is. Fitting the same photo to the same place again reuses the photo made the first time. A photo with a real solid background, a JPEG or WebP (their stored copy has no see-through), or a model too small or too wide for the tall frame is refused with plain words.

It reads the pixels once, when the photo is uploaded, and keeps the answer with the photo (`clear_corners` and `subject_box` on `catalog.media_assets`, migration `00028_media_cutout.sql`). It cannot tell who the model is (man or woman) or what they wear; that stays your eye. Looks added before the check are left as they are.

Product photos: the media library also keeps a 2560 pixel wide copy of any photo uploaded that large, for the store's loupe. Upscale small product photos with a free AI upscaler (Upscayl, Real-ESRGAN, 2x) before upload so the loupe has real leather detail.

### Tag the products

Open the look. Then:

- **Tap or click the photo** where a product is worn. Pick the product in the list that opens (search by name). A numbered pin drops at that spot.
- **Drag a pin** to move it.
- **Select a pin and use the arrow keys** to nudge it a little. Hold Shift for a bigger step.
- **Press Delete** on a selected pin to take it off.
- A product can be tagged once in one look. Pins save as you go, and the card beside the photo shows each product's name and price just as the store shows it.

### Title, show or hide, order, delete

- **Title** is optional, up to 80 characters. It names the look in Mission Control and on the store.
- **Show or hide** switches the look on the store. A look can only be shown when it has a ready photo and at least one tagged product. If it cannot be shown, the screen says why. To take off the last product of a look that is showing, hide the look first.
- **Order** is the runway order on the store. Drag the rows on the Lookbook screen. Deleting a look closes the gap.
- **Delete** removes the look from the store. Its photo stays in the media library.

A look that is shown but has no live product left (for example every tagged product was retired) is marked **Hidden by the store** and shoppers do not see it. It comes back by itself when a product is back on sale.

### In the product editor

The product editor has a section **Looks with this product**. It lists the looks the product is tagged in, each linking to its look. **Tag this product in a look** picks one of the other looks (that still has room) and adds the product to it. These changes are live at once, like stock.

### In the page builder

- **Lookbook** is a new section type. It has a heading (optional, up to 80 characters) and shows every visible look as the runway. Add it to any page.
- **Products** sections now have a **Grid or List** choice. Grid is today's cards. List is the numbered interactive list. A missing choice means Grid, so older pages do not change.
- The starter home order is: hero, trending (the hanging rail), featured, products, then the rest.

Sections change on the store when the page is published. Looks change at once.

### Who can do what

Everyone who can see the catalog can see looks. People with the **content.edit** permission can add, tag, show or hide, order and delete them.

### What is in the audit log

`look.created`, `look.updated` (title or show or hide), `look.reordered`, `look.pins_updated` and `look.deleted`. Each names the actor and the before and after.

### From the old lookbook

Earlier, each product had its own lookbook (looks it was worn in). The migration turned each of those into a look: shown when that product's lookbook switch was on, with the owner product tagged at 0.5 and 0.4 and the other pieces in a column at x 0.85, starting at y 0.2 and stepping down by 0.12. Check the pins on the Lookbook screen and move them to the right spots. Only live products were moved, and only the first 24 looks fit. The old table and view are left as they were and nothing reads them now.

## Technical

### Database (migration `00027_looks.sql`)

| Table or view | Holds |
|---|---|
| `catalog.looks` | `id`, `asset_id` (the photo, `media_assets`, restrict on delete), `title` (max 80), `position` (0 to 23), `visible` (default false), timestamps, `deleted_at` (soft delete) |
| `catalog.look_pieces` | `look_id` (cascade), `product_id` (restrict), `x`, `y` (numeric 5,4, each 0 to 1), `position` (0 to 7). Primary key `(look_id, product_id)` |
| `catalog_public.looks_v1` | What the store reads. Visible, not deleted looks with a ready photo, with pieces of active products only, a look with no live piece left is dropped. Keys only, no URLs. Granted to `store_api`, `mc_api` and `backup_reader` |

The down migration drops the view and the two tables only. The old `product_looks` table and its view are untouched.

### API routes (catalog, all under the catalog prefix)

| Route | Permission | Does |
|---|---|---|
| `GET /looks` | catalog.view | List looks with `max` (24) and `max_pins` (8) |
| `POST /looks` | content.edit | Create a hidden look from `asset_id` (a ready photo) and an optional title |
| `PUT /looks/order` | content.edit | Reorder by the full list of ids (409 `STALE_ORDER` if the list changed) |
| `GET /looks/{id}` | catalog.view | One look with its pins |
| `PATCH /looks/{id}` | content.edit | Title and `visible` (422 `LOOK_NOT_READY` with the reason when it cannot show) |
| `PUT /looks/{id}/pins` | content.edit | Replace all pins: `{"pins":[{product_id,x,y}]}`, max 8, each product once (`TOO_MANY_PINS`, `PIECE_NOT_FOUND`, `LOOK_NEEDS_PIECE`) |
| `DELETE /looks/{id}` | content.edit | Soft delete, closes the order gap, frees the photo usage |
| `GET /products/{id}/looks` | catalog.view | Looks a product is tagged in |

The look frame lives with the media library (`backend/internal/media/lookfit.go`, geometry in `media/process/lookfit.go`):

| Route | Permission | Does |
|---|---|---|
| `GET /media/{id}/look-fit` | media.manage | The see-through copy to place, the photo size, the model's box `[left, top, right, bottom]`, the size range and gaps, and the house `place` `{height, x, y}`. 422 `LOOK_FIT_NOT_CUT_OUT`, `LOOK_FIT_TOO_SMALL`, `LOOK_FIT_TOO_WIDE` |
| `POST /media/{id}/look-fit` | media.manage | `{"place":{height,x,y}}`: reads the stored copy, puts the model on a 2:3 see-through canvas (never enlarged, scaled down only past 2880 tall), and runs it through the normal upload path (checks, variants, audit). Returns the new photo, or the existing one with the same pixels. 422 `LOOK_FIT_PLACE` when the place would cut off the model |

`POST /looks` answers `LOOK_PHOTO_EDGE` (a cut-out whose model reaches a corner), `LOOK_PHOTO_SHAPE`, `LOOK_PHOTO_SMALL` or `LOOK_PHOTO_FRAMING`; the screen opens the look frame for these four. The fit keeps a little inside the look check (size 82% to 98%, 1% above and below, 2.5% at the sides, 10% off the middle), and the browser runs the same sums (`frontend/src/features/catalog/lib/look-fit.ts`), so the frame never offers a place the server refuses. Owners, admins and editors can fit and add; operations, finance and viewers never see Add a look and the server refuses them.

All writes happen in one transaction with the audit row and the store notice. A look is capped at 24 (`TOO_MANY_LOOKS`).

### Store notice and cache tags

Any change to a shown look (or one that was shown) queues the existing trending notice, which only clears tags on the store. Tags: `looks`, `products`, and `product:<id>` and `product:<slug>` for each product tagged (before and after a pin change, so a product taken off clears its own page). With too many products to list, only `looks` and `products` are sent.

### Page builder payload

`{ "type": "lookbook", "heading": "" }` and `products` gains `"layout": "grid" | "list"` (default grid, anything else is refused with "Choose grid or list."). Unknown section types are still dropped, never the whole page.

### Code

Backend: `backend/internal/catalog/looks.go`, `looks_pins.go`, `handler_looks.go`, site sections in `backend/internal/site/pages_*.go`. Frontend: `frontend/src/features/catalog/components/` (`looks-view`, `look-editor`, `look-canvas`, `look-pin-card`, `product-looks-section`, `look-fit-dialog`, `look-fit-frame`) and `lib/look-pins.ts`, `lib/look-fit.ts`. The nav entry is **Lookbook** at `/looks`.

### Find pieces and Wear it with (U4, 19 Dec 2026)

**Find pieces** in a look reads the photo with the bill reading model and suggests which live products are worn in it and where. Each idea is added with a tap: its pin lands where the piece is worn, saves at once and is selected so it can be dragged. Nothing is pinned without a tap. Needs `content.edit`.

**Wear it with** is a part of every product (Products, open one): up to four pieces shown under it on the new store, in order, between the looks and More from. Add them with **Add pieces** or **Suggest with AI** (ideas from the live pieces, one tap each), drag to order, then save and publish like any product field; the history names the picks. A pick that is a draft or archived stays in the list marked "Not on the store now" and the store leaves it out; a deleted pick is dropped. Needs `catalog.manage` (owners, admins, editors); others see the picks and why they cannot change them.

Data: `catalog.products.pairs` (a uuid list, at most four, never the product itself, no repeats; checked in Go and by `products_pairs_shape`, whose helper `catalog.no_repeats` mc_api must be granted, 00115), read by the store through `catalog_public.product_pairs_v1` (live to live, with position). The AI side is in `docs/AI.md`. A product page with picks on the store also clears on the `products` tag, so a pick's new price or stock shows at once.
