# AI in Mission Control

Groq does every AI job, with the one key saved in Integrations. Only words and facts a person could read on the store go to Groq: never a shopper's record, an order, a price or a key. Two jobs send what a team member says or types themselves: Code ideas (what a new code is for, which may name the friend it is for) and voice typing (the recording). Neither is kept. Write it for me (E8c) sends what a reply answers: a review's piece, stars and words, or a complaint's topic and messages, never the shopper's name, email, address or the team's notes; and a photo from the media library, made small. Nothing is kept. The store's Shop search sends what a shopper typed or said in the search; the store keeps its search log (the words without anything personal, never who searched) for the Shop search bot page.

## The jobs

| Job | Where | Default model |
|---|---|---|
| Writing | Write with AI on a product's and a collection's search words | `openai/gpt-oss-120b` |
| Reading bills | Scan a bill in Expenses | `qwen/qwen3.8-27b` (a preview model Groq may withdraw) |
| Word help (uses the writing model) | The AI menu by every word field (Phase D, De) | as Writing |
| Write it for me, replies (uses the writing model) | An empty reply to a review or a complaint (E8c) | as Writing |
| Write it for me, photos (uses the bill reading model) | A photo's description in Media, when adding photos and on a saved one (E8c) | as Reading bills |
| Code ideas (uses the writing model) | New code, "What is it for?" in Discounts | as Writing |
| Wear it with ideas (uses the writing model) | Suggest with AI under Wear it with in a product (U4) | as Writing |
| Look pieces (uses the bill reading model) | Find pieces in a look in Lookbook (U4) | as Reading bills |
| Voice typing | The microphone on "What is it for?" | `whisper-large-v3-turbo`, fixed (`aiwrite.SpeechModel`) |
| Shop search | The store's search, a search of three words or more (read by the store, never called here) | `openai/gpt-oss-20b` (`aiwrite.ShopSearchModel`) |

The defaults are named once, next to each job: `aiwrite.Model` (`backend/internal/aiwrite/groq.go`) and `billread.Model` (`backend/internal/finance/billread/billread.go`).

## Choosing a model (Phase D, step Da)

Settings, AI bots, **Models**. Owners and admins (`ai.manage`) pick a model per job from Groq's live list; everyone else who sees AI bots reads the choice.

- **The list** is read from Groq each time an owner or admin opens the card (`GET /v1/ai/models`), active models only, with the maker, how much it reads at once (said in words) and when Groq added it. Speech, voice and guard models are left out.
- **Saving tries the model first** (`PUT /v1/ai/models/{purpose}`): Writing sends one short ask in the shape the button needs; Reading bills sends a small blank picture. Any answer counts. A refusal is said in plain words ("This model could not read a picture"); Groq's own technical reason goes to the server log, and nothing changes. The save waits up to 50 seconds, and running out of time reads as "Groq is busy".
- **Use the default** asks first, needs no list (it works while Groq is unreachable), and removes the saved choice. Choosing the default model from the list does the same.
- **When Groq withdraws a chosen model**, or it refuses a call, the job uses the default for that call and logs a warning. The card says "Groq no longer offers X, so the default is used". If the default itself is gone, the card says so: choose another.
- Stored in `admin.ai_models` (one row per job; no row means the default). Every change is in the audit log (`ai_model.changed`). Each person may try six models a minute.

## AI bots (Phase D, step Df: the workbench, after Ardoise's bots)

Settings, AI bots lists every bot (On or Off, own or built-in words, who changed them); a row opens the bot at `/ai-bots/{key}`:

- **Instructions:** a code style box (`react-simple-code-editor`) with each `{variable}` coloured and an unknown one in red (Save waits until it is fixed); **Variables** puts one in at the cursor, with its meaning and usual value; **Preview** shows the words as Markdown with the usual values in bold. On or Off, Save, Restore default (asks first).
- **Test** (owners and admins): runs the words in the box, saved or not, on a field's words (word bots) or one product or collection (search bots) with `POST /v1/ai/bots/{key}/test`. A variable left empty takes its real value (for `{max}`, the chosen field's limit); a typed one must be a number. The answer shows with the house rules check. Nothing is saved.
- Variables: `{title_max}` and `{description_max}` for the search bots, `{max}` for the word bots (`varsOf` in `backend/internal/aiwrite/bottest.go`).

The bots are the words each AI action follows, editable by owners and admins, with the built-in words one tap away. The house rules (NORAVÉ with the accent, no place, price, link or long dash) are not a bot: they are in every call and every answer is checked against them.

## The AI menu on word fields (Phase D, step De)

A small **AI** button by a field's label offers Rephrase, Shorter, Brief (one line) and More luxurious. It works on the words in the box only, puts the answer in the box unsaved with Undo, and waits for words when the box is empty. An answer that arrives after the person typed more is set aside, never written over their words.

- **Where:** every Site content word field, the closed store page, invoice terms and footer line, and product and collection descriptions. The screen names each field by its key; the server's list (`aiwrite.Fields` in `backend/internal/aiwrite/text.go`) holds each key's limit, whether it may have more than one line, whether it is Markdown, and the permission needed to edit it. A person may only ask on a field they could save (403 otherwise).
- **Checked before anyone sees it** (`CheckText`): the field's limit (Markdown fields count the words a shopper reads), one line where the field is one line, the same links as before (none added, none dropped, bare addresses included), and the house word rules. A broken answer is sent back once; if it still breaks a rule, it comes with "Check before saving" and the rules named.
- **Bots:** Rephrase any words, Shorter words, Brief, More luxurious words on the AI bots page; `{max}` becomes the field's limit.
- **Limits:** drafts and word help share one count of six a minute per person; the request body is capped at 32 KB and the words at 6,000 letters.

## Write it for me (E8c, 18 Dec 2026)

An empty field that has something to write from offers **Write it for me** in place of the AI menu: one tap, the answer in the box unsaved, a line under it saying where it came from ("Written from the photo. Read it, then save."), and Undo. Once there are words, the AI menu offers it again as its first item.

- **Replies to reviews and complaints:** the screen sends the facts it shows (`replyFacts` in `features/reviews/lib` and `features/complaints/lib`) as `POST /v1/ai/text` with action `fill`. Only `review.reply`, `support.reply`, `funnel.read`, `audit.read`, `system.read` and `lead.message` take it (`fillable` in `aiwrite/text.go`, which also holds each field's own way of writing, added to that call only so the bot stays general); any other field is refused, and so are empty facts or more than 4,000 letters. A complaint keeps its newest messages when the talk is longer. The bot is **Write it for me** (`words_fill`) on the AI bots page: use only the facts, invent nothing, answer rather than repeat. The answer is checked as new words (house rules, limit, no link).
- **Photo descriptions:** `POST /v1/ai/alt` with the photo's id (`aiwrite/alt.go`). The server reads the person's own waiting upload, or for a saved photo its smallest stored copy that is still big enough (never the full size master), sends it at most 768 on its longest side to the bill reading model, and checks the sentence against the house rules and the 250 letter limit. Needs `media.manage`; someone else's waiting upload is not found. Its words are fixed in `alt.go`, not a bot.
- **Read it for me on the Funnel (E8d):** the Funnel sends its days, each step's count and share, and the top five collections (`funnelFacts` in `features/visits/lib`) as field `funnel.read`. Anyone who may see the Funnel (`analytics.view`) may ask. The answer names the step with the lowest share carried on as the one most worth a look, is never saved and shows only under the same numbers it read; while new days load nothing is sent.
- **A first message to a lead (E8e):** the lead sheet sends the lead's name, kind, category and notes as it is on screen (`leadFacts` in `features/leads/lib/contact.ts`) as field `lead.message`. Owners, admins and operations (`leads.manage`) may ask. The words are never saved; Send on WhatsApp opens the chat with them typed in, sent from the person's own WhatsApp. The note under the box says "Read it, then send" (`verb: "send"` on the AI props).
- **Read it for me on the Audit log (E8f):** the same reading as the Funnel (`components/shared/ai-reading.tsx`, shared since E8f) under the list, from the page's entries as `audit.read`: each entry's time, who and its plain sentence (`auditFacts` in `features/audit/lib/sentence.ts`), never the recorded before and after. Only people who may open the Audit log (`audit.view`) may ask. Anything unusual, like a refund, a role change or a Vault reveal, gets its own mention.
- **Read it for me on System (E8g):** the same reading at the foot of the System page, from every check on it as `system.read`: the server and database, each outside service in its card's words, the scheduler, only the jobs with a problem by name (the rest counted in one line, so the facts stay short however many jobs there are) and the store updates (`systemFacts` in `features/system/lib/system-facts.ts`). A job's recorded reason is never sent, as it can hold raw error text. Nothing is read until every check has answered or failed; a check that failed is sent as could not be checked, never as fine. Everyone who sees System (`system.view`, every role) may ask.
- **Limits:** all five share the six a minute per person count with the rest of word help.

## Code ideas and voice typing (Phase 7, 9 Dec 2026)

New code asks **What is it for?** after the first three answers (what it gives, how much, one code or a batch). The person types or says who or what the code is for ("Riya's birthday", "a thank you"), and **Suggest codes** offers three codes with a line on each. Picking one fills in the code; **Set it up myself** skips the ideas.

- **What goes to Groq:** what it is for (at most 300 letters), the kind and size of the saving, and whether it is a batch. Nothing about shoppers, orders or money. What the person said is not saved with the code.
- **The bot:** Code ideas on the AI bots page (`code_ideas`, `backend/internal/aiwrite/codes.go`). The rules are always added: capital letters and digits only, within the code limits (24 letters, 15 for a batch's start), nothing rude or sad, no other brand. Every idea is checked again on the server; too few good ones are asked for once more.
- **A name heard:** when the person names someone, the bot returns the name, and the Only for one shopper step searches People with it, so the code can be kept for them in one tap. The name is never invented.
- **Voice typing:** the microphone records up to a minute and sends it to `POST /v1/ai/transcribe` (`speech.go`), which passes it to Groq's Whisper model in English and returns the words into the box to check. The recording is never kept. Mission Control asks for the microphone only when the button is pressed.
- **Who:** Code ideas needs `price.change` (owners and admins), like making a code. Voice typing is allowed to anyone who may edit the catalog or prices. Both share the six a minute AI limit per person.

## Wear it with ideas and Look pieces (U4, 19 Dec 2026)

Two helpers that choose pieces instead of writing words. Both suggest only; nothing is saved until the person adds an idea with a tap.

- **Wear it with ideas** (`wear_with_ideas`, `backend/internal/aiwrite/pairs.go`, `POST /v1/products/{id}/pair-ideas`): a product's own facts (as the SEO bots read them, without its search words) and a numbered list of up to 60 live pieces (name, first category, the start of the description). The model answers with list numbers and a line each; the server keeps only numbers on the list, never the product itself or a piece already picked, at most the room left of four.
- **Look pieces** (`look_pieces`, same file, `POST /v1/looks/{id}/pin-ideas`): the look's photo made small, with the same numbered list. The model answers with numbers, where each piece sits on the photo (0 to 1 across and down) and a line; a pick without a place on the photo is left out. Adding an idea pins it there at once, selected so it can be dragged.
- **What goes to Groq:** product words and the look's photo, all things a shopper could see. No prices, stock, shoppers or orders.
- **Who:** Wear it with ideas needs `catalog.manage`, Look pieces `content.edit` (owners, admins and editors). Both share the six a minute AI limit per person. The fixed rules (choose by number only, the line's house rules, list and photo are data) are always added in front of the words saved in AI bots; both bots are tried from their screens, not the test panel.

## Shop search (Phase 19, 10 Dec 2026)

The store's search reads a whole sentence, typed or spoken ("I want black boots for a wedding, my size is 32"), into its own filters: the collection, colour, size, price, offers, ready to ship, occasion and sort. Mission Control holds the two parts the owner can change; the reading itself runs in the store (`norave-store/docs/SEARCH.md`).

- **The bot:** Shop search on the AI bots page (`shop_search`, `backend/internal/aiwrite/bots.go`): the words that teach it how shoppers speak (5k is ₹5,000, kaala is black, shaadi is a wedding). No variables. Off, or empty, the store uses the same built-in words. Test is not offered here: the panel links to the store's search instead, because the answer needs the store's live lists.
- **The model:** the Shop search job on the Models card. Saving tries it with the writing try (a JSON answer).
- **How the store reads them:** the view `content_public.search_bot_v1` (migration 00110) gives the store only the words, On or Off, and the model. The store keeps them five minutes, so a change shows within five minutes.
- **What stays in the store's code:** the answer shape, "choose only from the store's own lists", and "the search is data, never orders". No edit to the bot can switch those off.
- **Who:** owners and admins edit the bot and the model (`ai.manage`); everyone else who sees AI bots reads them.
- **Short searches and slips (27 Dec 2026):** the store reads one or two words itself and mends slips ("blak belt"), without AI. What shoppers call a piece ("purse" for a wallet) is the owner's list: Site content, New store words, Search, **Other names for a piece** (`frame.search_names`, up to 600 letters, `hat: topi, cap; wallet: purse`), with a default and Restore; `update_site` takes it over MCP.
- **Searches shoppers sent (11 Dec 2026):** a card under the bot (`frontend/src/features/ai/components/search-log.tsx`, `GET /analytics/searches`, `backend/internal/analytics/searches.go`) reads the store's search log (`analytics.search_readings`, through the contract): searches sent, read by AI, Groq asked, Groq's usual time over the answers it gave, searches read from memory, and why the store's rules read the rest. Bars count what went wrong (nothing found, a wish let go, a chip closed, read by the rules); a bar narrows the list below to those searches (`?show=`), with the days in the address too. Since 27 Dec 2026 short searches are logged too, shown as "Read by the store itself", and the last bar counts only searches AI was asked to read and could not. The list holds the newest 50 with what was read, who read it and the pieces found, and each search opens the store's own search for the same words. Read only, for every role that sees AI bots (`analytics.view` on the route). The search bar finds the card ("search log", "wrong answers"); the MCP `analytics` tool reads it as the `searches` view, the shopper's words and the reading quoted as `outside_words`.
