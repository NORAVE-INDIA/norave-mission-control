# Campaigns

Phase 15. The plan is `norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md` (section 10). Steps 15b to 15h are built.

## In plain words

A **campaign** is a sale, a launch or a season in one place: its title, one line on what it offers, a code, its first and last day, a wide picture and the pieces it is about. Later steps add who it goes to (15c), its emails (15d), a calendar (15e) and journeys (15f).

Open **Campaigns** under People. Each campaign is a card with its picture, title, days, state and how many pieces. Tap one to open its own page (`/campaigns/<id>`). **New campaign** opens a short sheet; **Make campaign** saves it and opens its page. Old links with `?campaign=` go to the page.

### The campaign page

The page has a way back to the list, the title with its state and days, and **Delete**. Left: **Details** (the thumbnail first, kept small, then the words, days and pieces) and **Photo** (the prompt). Right: **People**, **Emails** and **Links**. Changes are saved from the save bar at the bottom, which also asks before leaving with unsaved changes.

| Field | What it does |
|---|---|
| Title | Up to 80 letters, one line. The team sees it; emails and posts use it later |
| Offer | One short Markdown line on what it gives shoppers, for the top of its emails. The AI menu by the label rewrites it (key `campaign.offer`) and never adds a price or promise that is not there |
| Code | Small letters, digits and dashes, up to 60. Left empty, it is made from the title (`Winter Barn` gives `winter-barn`); if that is taken, `-2`, `-3` and so on. A typed code already in use is refused on the field. It names the campaign in its links, so visits and sales from it can be counted |
| First day, Last day | IST days, both optional. A last day needs a first day and comes on or after it |
| Thumbnail | Dropped onto the picture frame or found with **Browse** (it is uploaded into the media library, described as "Picture for the <title> campaign", which can be improved there), or chosen from the media library. Shown at 16:9. The crop is the image's own 16:9 crop, so the original stays whole; a picture of another shape opens the crop at once. It is recorded in the image's "Used in" list ("Campaign: <title>, thumbnail"), so it cannot be deleted while a campaign uses it |
| Pieces | Up to 12 products, in the order added. A product not on the store yet says so; a deleted product drops out |
| Discount | One redeem code from Discounts that everyone can use (never made here), or none. See Discount (15h) below |
| Photo prompt | Once the campaign is saved. See below |

Save sends the whole campaign over the version it read: if someone saved in between, it says so and keeps the person's words on screen. Delete asks first; it frees the code and the picture. Deleted campaigns are soft deleted (`deleted_at`).

### State

Worked out from the days in IST, never stored: no first day is **Draft**; before the first day, **Scheduled**; from the first to the last day, **Live**; after the last day, **Ended**. 15d adds emails to it.

### The photo prompt

**Write the image prompt** asks the built in **Campaign image** bot (AI bots page) to write a detailed prompt (about 140 to 230 words) for an ultra realistic 16:9 photo from the saved title, offer and pieces (name, sub brand, colours and details, never search words). The house rules: a close shot that fills the frame, a real camera, lens, aperture and shutter, the light and the shadows it makes, real textures (skin pores, leather grain, stitching), the pieces as they really are, a place described but never named, and no text, letters, logos or watermarks anywhere, so the title and offer can go on top later.

Every time it is written, the server picks a new shot (a close up of a piece, a face, hands, a detail, boots in step), light and place at random (`aiwrite.Direction`), so two prompts for the same campaign never look alike.

**Your own idea** (up to 300 letters, for example "a girl blowing out the candles on a cake, close up") makes the bot write the prompt for exactly that idea: the idea is the subject, the random shot is left out, and only a light and a place are suggested where the idea does not say. Campaign pieces are added only when the campaign has some and a person in the idea could wear or hold them. The idea is not saved; only the prompt is. The answer is checked (`aiwrite.CheckImagePrompt`): one retry, then anything still off is listed under the prompt as "Read it once before using it".

- It reads the saved campaign, so it waits while the page has unsaved changes.
- Writing it again over a prompt asks first.
- The prompt can be edited and saved by hand, and copied by anyone who sees the campaign.
- Saving the prompt moves the campaign's version on; the page keeps the new version, so a later Save is not refused.
- The bot cannot be tried from the AI bots page (it needs a campaign); its panel links to Campaigns.

### People (15c)

A campaign's page has a **People** part: how many it is for (with an email, with a number only, and how many shop with NORAVÉ), by group, each group with the day it was added.

- **Add from our lists:** Every new batch, Said yes to offers, Past buyers (a paid order, not a test, not cancelled or refunded), each product's or collection's Notify me list (only the people who said yes to being told), or another campaign's people. Each list shows how many are on it now.
- **Add from a file:** a sheet saved as CSV or TSV, a text or Markdown file, contacts saved from a phone (VCF) or JSON, up to 5,000 rows and just under 1 MB (the request limit is 1 MB; the plan's 2 MB does not fit). Read by plain code (`campaigns.ReadPeople`), no AI. Emails are lowercased; Indian mobiles become +91 and 10 digits; other numbers starting with + keep 8 to 15 digits. Names come from a name column (or first and last), a contact's FN line, or the one to four words left on a plain line. The same email or number seen twice is one person. An Excel file is asked to be saved as CSV first. **Read the file** shows what it holds: people found, new to the campaign, already on it, joined lines, NORAVÉ shoppers, and every line it could not read with its line number (the first 200). Nothing is saved until **Import**; the server reads the file again then. In a sheet, a filled row with no email or number is listed as unread.
- **See who is on it:** 20 a page, newest first, searchable by name, email or three or more digits of a number. Emails and numbers are partly hidden (People shows them in full, audited). **Remove** takes one person or a whole group off this campaign only.
- Up to 20,000 people a campaign; an addition that would pass it is refused whole.

**How people are kept** (`content.campaign_people`): a NORAVÉ shopper (from our lists, or a file line whose email or number is already theirs) is kept only as a link to them, never a copy of their details, so the list always shows what the store has now and a shopper who is forgotten (anonymised) or removed from People drops out of every campaign. Anyone else from a file keeps the email, number and name the file gave. Once such a person shops with NORAVÉ, their row becomes a link to them: each time people are added to that campaign, and for every campaign in the daily worker job `campaign_people_link` (System, "Link campaign people who now shop"). So forgetting a shopper also reaches people a file brought in before they shopped. One row a person a campaign: an email, number or shopper already there is skipped. Deleting a campaign removes its people; merging two people in People moves their campaign links to the account kept.

Emails go only to people with a recorded yes (15d). Numbers are for WhatsApp, sent by hand: **Download** (owners and admins, after a fresh code) gives the campaign's people as a PDF, spreadsheet or Markdown file with their mobile number, email, name and where they came from, audited as `campaign.people_exported` with only the count.

### Emails (15d)

A saved campaign's sheet has an **Emails** part: who its emails reach now (its NORAVÉ shoppers who said yes to offers, with an email that can get mail), how many shoppers it leaves out, the visits and paid orders that came through its links, and its emails (up to 20) with where each is.

- **Write:** **New email** starts from the campaign's own words (subject: the title; the offer under `{first_name},`; a button to its one piece, or to the shop). Subject (150), the email in Markdown (5,000), one button (words up to 40) to a store page starting with one `/`. Only `{first_name}` is filled in; it cannot sit inside a link address. Every field has Restore default; subject and email have the AI menu (`campaign.email.subject`, `campaign.email.body`, told to keep `{first_name}`). **Save email** keeps a draft; drafts can be changed and deleted.
- **Preview:** beside the words, the email as shoppers get it, drawn by the store itself (`POST /internal/v1/messages/preview`), with a sample first name and the unsubscribe line. **Send me a test** sends it to the member's own address only (never one from the request), five an hour, as "Test: subject", through Mission Control's own email key.
- **Send:** now, or at a time from a minute to 90 days ahead. When the time comes (at once for now, else the worker job `campaign_emails_due`, every tick before the store's own send run) Mission Control hands the email and its people to the store (`POST /internal/v1/messages/email`, signed), holding the email's row lock through the call. The store then sends under its 15a rules: the yes checked again at the moment of sending, one email a person a day, never between 9 PM and 9 AM, at most 60 a day. Outside production only the team's addresses get mail.
- **Call back:** an email set for a time goes back to a draft, until its time comes.
- **Stop sending:** the store calls off everything not sent yet (`call_off`); what went stays sent. If the store cannot be reached, the worker tells it on its next run.
- **See who got it** (owners and admins): each person, their email partly hidden, and what happened (sent, waiting, said no since, stopped, no address, refused by the mail service, unsubscribed), 20 a page, with a link to them in People.
- A campaign with an email waiting for its time or still going out cannot be deleted.
- Not in 15d: a picture inside the email (15g, it needs the store's table to hold one) and a discount code (15h).

### Calendar and Google Calendar (15e)

Campaigns has three tabs: **Campaigns** (the cards), **Calendar** (below) and **Journeys** (15f). The Calendar opens at `/campaigns?tab=calendar&month=2026-12`, this month when no month is given.

- **The month:** weeks start on Monday. Every day a campaign runs carries its title (solid when it is live, outlined otherwise); a campaign with no last day shows on its first day only. Every email that waits for its time, went out or was stopped shows at its time (IST) with its subject; a stopped one is struck through; drafts are left out. Every entry opens its campaign page, and Back returns to the same month. The arrows step any month back or forward; "This month" comes back. On a phone it is a list of only the days that have something, each entry a full finger high. An empty month says so under the grid, so nothing moves.
- **Google Calendar:** each member who sees campaigns may make their own private link (`/v1/calendar/<secret>.ics` on Mission Control's own address). It is shown only once, when it is made (only its fingerprint is kept), with a Copy button and the three steps in Google Calendar (Other calendars, the plus, From URL). The card then says when it was made and when a calendar last read it (noted at most once an hour). **Make a new link** (asked first) stops the old one at once; **Turn off** (asked first) stops it for good.
- **What the link gives:** a calendar file (RFC 5545) of every campaign's days as whole-day entries, and every email as a half hour at its time, from a year back to a year ahead, named "<brand> campaigns" from Brand and site. Each entry links to its campaign page. Calendars that ask again with the ETag they hold get "not changed".
- **When it stops on its own:** the link ends for good when the member's role or status changes, or they set a new password or change their login code, as connected apps do (a trigger on `admin.staff_users`). Every read also checks that the member is active and their role still sees campaigns. A stopped, unknown or badly formed link answers 404, never which of these it was.
- **Logs:** the secret in the address is hidden in the request log and in any error text (`logging.safePath` and `Scrub`). The hosting's own request log (Cloud Run, Cloudflare) may still keep full addresses, as it does for invite links.
- **For the owner, on staging:** Google fetches the link from its own servers, so nothing in front of Mission Control (for example Cloudflare Access) may ask for a sign in on `/v1/calendar/`.

### Journeys (15f)

A third tab, **Journeys** (`/campaigns?tab=journeys`), holds the emails that go on their own. Each card is a short flow (When, Wait, Only to, Email), whether it is on, and what it sent in the last 30 days (sent, waiting, unsubscribed).

- **Batch opening** (on from the start): when a product's batch opens, its email goes to the Every new batch list (`new_batches`), only for batches opened after it was switched on. Its words may use `{product}` and `{batch}` ("Batch 02"), filled by Mission Control; its button opens the product's page.
- **Back for your size** (off): when a product's batch opens, its email goes to that product's Notify me list (`list`) and to whoever waits for one of its sizes (`variant`, one email a size), who are then marked told. Someone on several of these lists gets only one.
- **Back in stock** (on from the start, G3): a sold out size, or a sold out piece, can be bought again. Its email goes to whoever waits for it, once, and marks them told on every list of that piece it covers. Someone who joined before it was switched on is told only by stock that comes in after. Its words may use `{product}`, which reads "The Ranger in Tan, size M" for a size; the button opens the piece's page. Asking again after being told is a new wait. People who left only a number are not marked told: the team tells them by hand.
- **A saved piece costs less** (on from the start, G3): the lowest price of a saved piece, over the sizes that can be bought, came down in the last two days. Only to people who said yes to offers and saved it before the price changed, never to who already bought it, at most one a person a week. The email never says the price, because it can change again before it is read.
- **Welcome** (on from the start, G5): someone makes an account. One email an hour later (1 to 72 hours), once a person ever, only to people who said yes to offers, and only for accounts made after it was switched on. No code is named in it; the store shows the first order code by itself.
- **Birthday note** (on from the start, G3): a short note on the day, IST, with no code in it. Only to people who gave their birthday, which is the yes for this note (channel `birthday`). Its unsubscribe link takes the birthday off the account and keeps the no in their choice record. A note that cannot go on the day is dropped, never sent late. Once a year; 29 February is kept on the 28th in other years.
- **Checkout left behind** (off, wait 3 hours, 1 to 72): an order left unpaid gets one reminder, only to someone who said yes to offers, never a test order, never if they paid another order since, at most one a person a week. Paid before it goes, the email is called off.
- **Win back** (off, wait 90 days, 30 to 365): a buyer whose last paid order was that long ago (within the 30 days after) gets one email. Switching it on reaches buyers already away that long too.
- **Asks for a review** (off, wait 10 days, 3 to 30; Phase 8d): an order delivered that long ago (within the two days after) that has a piece left to review (kept, never in a return that was not refused or called off, no review yet) gets one email to its buyer, never while a return on the order is open and never for a test order. It goes on the store's channel `reviews`: the buyer's "Review requests" yes, on until they say no in Message choices or by the email's unsubscribe link (each kept in their choice record, shown on the person). The words may use `{product}` (the first piece left to review); the button opens the buyer's order, where they write the review. Query `JourneyReviewsDue`; journey email id from the order, so one per order.
- The worker job `campaign_journeys` (every tick, before `campaign_emails_due`) finds who is due and hands each email to the store with a fixed id per journey and batch, order or buyer (`content.journey_emails`, unique per kind and ref), so a repeat call never sends twice. The store sends under the same rules as campaign emails (the daily share, one a person a day, quiet hours, the yes checked again).
- **Change the email** opens the same editor as campaign emails (Restore default, the AI menu as `campaign.journey.subject` and `.body`, a test to the member's own address, the preview). Words equal to the defaults are saved as no words, so a later change of the defaults reaches them. The wait is picked on the card and saves at once.
- **Turn on** and **Turn off** ask first. Off stops new emails; those already handed to the store still go.

### Discount (15h)

A campaign may name one redeem code, picked under **Discount** on its sheet or page. The list offers codes that are on, not ended and not a batch of one-off codes (a batch's offer is never a code a shopper can type); codes are made in Discounts. While the code works, every email of the campaign carries it on its button (`?code=` added to the button's page, read when each email is handed to the store, the preview and the test the same) and so do its links, so a tap puts it in the shopper's bag; the store says in the bag whether it still applies. A code switched off, ended or not started yet stays named on the campaign with why ("WINTER10 is switched off in Discounts, so emails and links go without it.") and its emails and links go without it. Saving the campaign keeps such a code; picking a new one checks it again. Journeys carry no code.

### Links (15h)

**Links** on a saved campaign makes a store link to share: pick the page (the shop, one of its pieces, or another page typed as a path like `/collections/boots`) and where it is shared (Instagram, WhatsApp, an email sent by hand, anywhere else), then **Copy link**. The link is the store's address (`NEXT_PUBLIC_STORE_URL`) with `utm_source`, `utm_medium` (social, chat, email or link) and `utm_campaign` set to the campaign's code, plus `code` while its discount works. Visits from it count on the campaign by its code (its emails' results line), and the Visitors screen names the source. A typed address that is not a page of the store is refused on the field. Nothing is saved, so every role that sees campaigns may make links.

## Roles

| Role | Sees | Changes |
|---|---|---|
| Owner, admin, editor | Campaigns | Everything above (`campaigns.edit`) |
| Operations, viewer | Campaigns, the prompt to copy | Nothing; the sheet says "Only owners, admins and editors change campaigns." |
| Finance | Not shown | |

A campaign's emails: everyone who sees campaigns reads them and their preview; owners, admins and editors write, delete drafts and send themselves a test (`campaigns.edit`); only owners and admins send, call back and stop (`campaigns.send`) and see who got it (`people.manage`). The others read "Only owners and admins send emails to shoppers."

A campaign's people: everyone who sees campaigns sees the counts; only owners and admins (`people.manage`) add people, see who they are and take them off. Everyone else reads "Only owners and admins add people and see who they are."

The calendar and the Google Calendar link: everyone who sees campaigns (owner, admin, editor, operations, viewer), each with only their own link. Finance does not see campaigns, so has neither.

Journeys: everyone who sees campaigns reads them; owners, admins and editors change the words and the wait and send themselves a test (`campaigns.edit`); only owners and admins turn them on or off (`campaigns.send`). The others read "Only owners, admins and editors change journeys." and "Only owners and admins switch journeys on or off."

The discount: owners, admins and editors pick or clear it (`campaigns.edit`, with the rest of the campaign); everyone else sees it. Links: everyone who sees campaigns.

The server checks both permissions on the route and again in the service.

## Blinking Dot

`campaign_live`, quiet: "The campaign <title> went live", for everyone with `campaigns.view`, from the first day (IST) while it runs. The key holds the first day, so a campaign moved to a new first day is news again. Row: the campaign card.

## Audit

`campaign.created`, `campaign.updated`, `campaign.deleted` (title, code as `campaign_code`, days, picture and piece ids, and the discount's code as `discount_code` since 15h), `campaign.prompt_written` and `campaign.prompt_edited` (the title and the prompt). `campaign.people_added` (the list or file name and how many; for a file also its rows and unread lines) and `campaign.people_removed` (the group and how many). `campaign.email_saved`, `campaign.email_deleted`, `campaign.email_test_sent` (the address partly hidden), `campaign.email_scheduled` (now or the time, and how many it reached), `campaign.email_called_back`, `campaign.email_stopped`, `campaign.people_exported` (how many, the format). `campaign.calendar_link_made` (whether an old link was replaced) and `campaign.calendar_link_removed`, on the member's own row. `campaign.journey_switched` (on or off) and `campaign.journey_saved` (the words and the wait, before and after), on the journey; a journey's test is `campaign.email_test_sent` on the journey. Never an email or number in full, never a calendar link.

`campaign_email_sent`, quiet: "The email <subject> of <title> started going out", for everyone with `campaigns.view`, once the store has it. Row: the campaign card.

`campaigns_held`, quiet: "Campaign emails wait for tomorrow: today's share is used", for everyone with `campaigns.view`, once an IST day when the store's send run stopped for the day's share (or Resend's day) while emails still wait. `campaigns_stopped`, loud: "Campaign emails stopped: the email service refused the key or is not set up", for owners and admins (`campaigns.send`), once an IST day. Both read the `store_messages` run, which records the store's reason as `held: <why>` with the outcome done; both land on the Journeys tab's sending line (row `journeys`, part `sending`), and a tap on them in the Campaigns list opens that tab. A journey switched on or off is not news (it is audited).

## Blinking Dot for people

None: owners and admins add people themselves, so there is nothing new for anyone to notice.

## Blinking Dot for the calendar

None: the calendar only shows campaigns and emails that already have their own news, and a calendar link is the member's own.

## Pieces

- Server: `internal/campaigns` (service, save, handler; `people.go` and `reader.go` for 15c), `db/queries/campaigns.sql`, migrations `00095_campaigns.sql`, `00096_campaign_people.sql` and `00097_campaign_emails.sql` (`emails.go`, `emails_send.go` and `people_export.go` for 15d), `00098_calendar_feeds.sql` with `db/queries/campaign_calendar.sql`, `calendar.go` and `ical.go` for 15e, `00099_journeys.sql` with `db/queries/journeys.sql`, `journeys.go` and `journeys_run.go` for 15f (worker `campaign_journeys` in `cmd/worker/campaign_jobs.go`), `00100_campaign_discount.sql` (`content.campaigns.discount_id`, `ON DELETE RESTRICT`) for 15h with `withCode` in `emails.go`, the bot in `internal/aiwrite/campaign.go`.
- Routes: `GET /v1/campaigns?q=`, `GET /v1/campaigns/{id}` (view); `POST /v1/campaigns`, `PUT /v1/campaigns/{id}` (the body takes `discount_id`, "" for none), `DELETE /v1/campaigns/{id}?version=N`, `POST /v1/campaigns/{id}/prompt` with `{version, idea}` and `PUT /v1/campaigns/{id}/prompt` (edit; the POST may take up to a minute). People: `GET /v1/campaigns/{id}/people/summary` (view); `GET /v1/campaigns/{id}/people?q=&page=`, `GET .../people/sources`, `POST .../people/lists` with `{kind, ref}`, `POST .../people/file/preview` and `POST .../people/file` (multipart `file`), `DELETE .../people?source=&ref=` and `DELETE .../people/{personId}` (`people.manage`); `GET .../people/export?format=` (`people.manage`, fresh code). Emails: `GET .../emails` and `POST .../emails/preview` (view); `POST .../emails`, `PUT` and `DELETE .../emails/{emailId}`, `POST .../emails/test` (edit); `POST .../emails/{emailId}/send` with `{send_at}` or nothing, `.../call-back`, `.../stop` (`campaigns.send`); `GET .../emails/{emailId}/log?page=` (`people.manage`). Calendar: `GET /v1/campaigns/calendar?month=`, `GET`, `POST` and `DELETE /v1/campaigns/calendar/link` (view, each member's own); `GET /v1/calendar/<secret>.ics` with no session. Journeys: `GET /v1/campaigns/journeys` and `POST .../journeys/{kind}/preview` (view); `PUT .../journeys/{kind}` with the words and `wait_hours`, `POST .../journeys/{kind}/test` (edit); `POST .../journeys/{kind}/switch` with `{on}` (`campaigns.send`).
- Screens: `features/campaigns/` (`campaigns-view`, `campaign-sheet`, `campaign-thumb`, `campaign-pieces`, `campaign-prompt`, `campaign-people`, `people-file-dialog`, `people-list-dialog`, `campaign-emails`, `campaign-email-editor`, `email-send-dialog`, `email-log-dialog`, `campaign-calendar`, `calendar-link`, `campaign-journeys`, `campaign-discount`, `campaign-links`), page `app/(dashboard)/campaigns`.
- Search (15h): campaigns by title or code (kind `campaigns`, `campaigns.view`), and the Calendar and Journeys tabs as cards of the Campaigns page.
- MCP tools (15h, part Campaigns, `internal/mcp/tools_campaigns.go`): `get_campaigns`, `save_campaign`, `campaign_image_prompt`, `save_campaign_email`, `send_test_campaign_email`, `send_campaign_email`, `save_journey`, `switch_journey`. Stay on the screen on purpose (`how_to_in_mission_control`): people (personal data, `campaign-people`), the download (`campaign-people-download`), the send log, deleting a campaign or an email, the email pictures (`campaigns`, `campaign-emails`, `campaign-journeys`) and the calendar link, a private key (`campaign-calendar`).
