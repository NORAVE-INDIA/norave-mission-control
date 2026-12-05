# AI in Mission Control

Groq does every AI job, with the one key saved in Integrations. Only words and facts a person could read on the store go to Groq: never a shopper, an order, a price or a key.

## The jobs

| Job | Where | Default model |
|---|---|---|
| Writing | Write with AI on a product's and a collection's search words | `openai/gpt-oss-120b` |
| Reading bills | Scan a bill in Expenses | `qwen/qwen3.8-27b` (a preview model Groq may withdraw) |
| Word help (uses the writing model) | The AI menu by every word field (Phase D, De) | as Writing |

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
