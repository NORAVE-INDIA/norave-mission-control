# Lookbook

## In plain words

A **look** is one photo of pieces worn together, with the products in it tagged by **pins**. A shopper sees the photo on the store, points at or taps a pin, sees the product's name and price, and taps again to open it. One look holds up to 8 products, and the lookbook holds up to 24 looks. A product can be tagged in as many looks as you like.

Each pin has a place on the photo, written as two numbers from 0 to 1. `x` runs from the left edge (0) to the right edge (1), and `y` runs from the top (0) to the bottom (1). So 0.5 and 0.5 is the middle of the photo. You never type these, they come from where you tap.

### Add a look

1. Open **Lookbook** under Catalog.
2. Choose **Add a look** and pick a photo from the media library, or upload one.
3. The new look is added at the end, hidden, with no products tagged yet.

**The photo.** Use a see-through PNG of the model on the locked look canvas: 1600 by 2400 pixels, the top of the hat at 4% from the top, the soles at 4% from the bottom, the body centred. Every look on the same canvas keeps the runway level on the store and puts the pins in about the same place each time (hat on the crown, belt on the buckle, boots on the shaft). The prompts and the script that locks the canvas are in the norave-post-maker skill (Lookbook look).

**Mission Control checks the photo when you add a look**, and says plainly what is wrong:

| It refuses | Because |
|---|---|
| A solid background | the four corners are not see-through, so the model was not cut out |
| Not two wide by three tall | every look shares one shape, so the runway stays level |
| Too small (under 1200 pixels tall) | it would look soft on large screens |
| The model not full length in the middle | the figure must fill at least 80% of the height, stop short of the top and bottom edges, and stand within 12% of the middle |
| A photo uploaded before the check | its pixels were never read; upload it again |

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

All writes happen in one transaction with the audit row and the store notice. A look is capped at 24 (`TOO_MANY_LOOKS`).

### Store notice and cache tags

Any change to a shown look (or one that was shown) queues the existing trending notice, which only clears tags on the store. Tags: `looks`, `products`, and `product:<id>` and `product:<slug>` for each product tagged (before and after a pin change, so a product taken off clears its own page). With too many products to list, only `looks` and `products` are sent.

### Page builder payload

`{ "type": "lookbook", "heading": "" }` and `products` gains `"layout": "grid" | "list"` (default grid, anything else is refused with "Choose grid or list."). Unknown section types are still dropped, never the whole page.

### Code

Backend: `backend/internal/catalog/looks.go`, `looks_pins.go`, `handler_looks.go`, site sections in `backend/internal/site/pages_*.go`. Frontend: `frontend/src/features/catalog/components/` (`looks-view`, `look-editor`, `look-canvas`, `look-pin-card`, `product-looks-section`) and `lib/look-pins.ts`. The nav entry is **Lookbook** at `/looks`.

### Not now

Suggesting pins from the photo automatically is possible later, with a vision model key kept in the Vault.
