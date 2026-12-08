# Campaigns

Phase 15. The plan is `norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md` (section 10). This page grows with each step; 15b is built.

## In plain words

A **campaign** is a sale, a launch or a season in one place: its title, one line on what it offers, a code, its first and last day, a wide picture and the pieces it is about. Later steps add who it goes to (15c), its emails (15d), a calendar (15e) and journeys (15f).

Open **Campaigns** under People. Each campaign is a card with its picture, title, days, state and how many pieces. Tap one to open its sheet; **New campaign** makes one.

### The sheet

| Field | What it does |
|---|---|
| Title | Up to 80 letters, one line. The team sees it; emails and posts use it later |
| Offer | One short Markdown line on what it gives shoppers, for the top of its emails. The AI menu by the label rewrites it (key `campaign.offer`) and never adds a price or promise that is not there |
| Code | Small letters, digits and dashes, up to 60. Left empty, it is made from the title (`Winter Barn` gives `winter-barn`); if that is taken, `-2`, `-3` and so on. A typed code already in use is refused on the field. It names the campaign in its links, so visits and sales from it can be counted |
| First day, Last day | IST days, both optional. A last day needs a first day and comes on or after it |
| Picture | Dropped onto the picture frame or found with **Browse** (it is uploaded into the media library, described as "Picture for the <title> campaign", which can be improved there), or chosen from the media library. Shown at 16:9. The crop is the image's own 16:9 crop, so the original stays whole; a picture of another shape opens the crop at once. It is recorded in the image's "Used in" list ("Campaign: <title>, thumbnail"), so it cannot be deleted while a campaign uses it |
| Pieces | Up to 12 products, in the order added. A product not on the store yet says so; a deleted product drops out |
| Photo prompt | Once the campaign is saved. See below |

Save sends the whole sheet over the version it read: if someone saved in between, it says so and keeps the person's words on screen. Delete asks first; it frees the code and the picture. Deleted campaigns are soft deleted (`deleted_at`).

### State

Worked out from the days in IST, never stored: no first day is **Draft**; before the first day, **Scheduled**; from the first to the last day, **Live**; after the last day, **Ended**. 15d adds emails to it.

### The photo prompt

**Write the image prompt** asks the built in **Campaign image** bot (AI bots page) to write a detailed prompt (about 140 to 230 words) for an ultra realistic 16:9 photo from the saved title, offer and pieces (name, sub brand, colours and details, never search words). The house rules: a close shot that fills the frame, a real camera, lens, aperture and shutter, the light and the shadows it makes, real textures (skin pores, leather grain, stitching), the pieces as they really are, a place described but never named, and no text, letters, logos or watermarks anywhere, so the title and offer can go on top later.

Every time it is written, the server picks a new shot (a close up of a piece, a face, hands, a detail, boots in step), light and place at random (`aiwrite.Direction`), so two prompts for the same campaign never look alike.

**Your own idea** (up to 300 letters, for example "a girl blowing out the candles on a cake, close up") makes the bot write the prompt for exactly that idea: the idea is the subject, the random shot is left out, and only a light and a place are suggested where the idea does not say. Campaign pieces are added only when the campaign has some and a person in the idea could wear or hold them. The idea is not saved; only the prompt is. The answer is checked (`aiwrite.CheckImagePrompt`): one retry, then anything still off is listed under the prompt as "Read it once before using it".

- It reads the saved campaign, so it waits while the sheet has unsaved changes.
- Writing it again over a prompt asks first.
- The prompt can be edited and saved by hand, and copied by anyone who sees the campaign.
- Saving the prompt moves the campaign's version on; the sheet keeps the new version, so a later Save campaign is not refused.
- The bot cannot be tried from the AI bots page (it needs a campaign); its panel links to Campaigns.

## Roles

| Role | Sees | Changes |
|---|---|---|
| Owner, admin, editor | Campaigns | Everything above (`campaigns.edit`) |
| Operations, viewer | Campaigns, the prompt to copy | Nothing; the sheet says "Only owners, admins and editors change campaigns." |
| Finance | Not shown | |

The server checks both permissions on the route and again in the service.

## Blinking Dot

`campaign_live`, quiet: "The campaign <title> went live", for everyone with `campaigns.view`, from the first day (IST) while it runs. The key holds the first day, so a campaign moved to a new first day is news again. Row: the campaign card.

## Audit

`campaign.created`, `campaign.updated`, `campaign.deleted` (title, code as `campaign_code`, days, picture and piece ids), `campaign.prompt_written` and `campaign.prompt_edited` (the title and the prompt).

## Pieces

- Server: `internal/campaigns` (service, save, handler), `db/queries/campaigns.sql`, migration `00095_campaigns.sql`, the bot in `internal/aiwrite/campaign.go`.
- Routes: `GET /v1/campaigns?q=`, `GET /v1/campaigns/{id}` (view); `POST /v1/campaigns`, `PUT /v1/campaigns/{id}`, `DELETE /v1/campaigns/{id}?version=N`, `POST /v1/campaigns/{id}/prompt` with `{version, idea}` and `PUT /v1/campaigns/{id}/prompt` (edit; the POST may take up to a minute).
- Screens: `features/campaigns/` (`campaigns-view`, `campaign-sheet`, `campaign-thumb`, `campaign-pieces`, `campaign-prompt`), page `app/(dashboard)/campaigns`.
- Search and MCP tools come in 15h.
