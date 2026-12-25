# CLAUDE.md: NORAVE Mission Control

The private control room for NORAVE: it runs the store and the business. Go API (`backend/`, :8200) plus Next.js app (`frontend/`, :3200). Team only, behind password and 2FA, never public. Read before any task:

1. `../CLAUDE.md` (root rules for every NORAVE project)
2. `../norave-workspace/CLAUDE.md` (brand facts and tokens) and `../norave-workspace/decisions/DECISIONS.md`
3. `../norave-workspace/08-strategy/tech/ARCHITECTURE.md` (the whole system) and `BLUEPRINT.md` (which step we are on)

## Stakes

Mission Control holds money, tax records, customer data and every secret key of the business. One bug here can change live prices, leak data or break a GST invoice. No experiments, no speculative refactors, no new library because it seems nicer. Every change is scoped to what was asked, verified, and any regression risk is said out loud before it is made.

## What lives here

Dashboards, products, collections, media library, page builder, navigation, brand and site settings, SEO, orders and fulfilment, customers, discounts, shipping and payment settings, email templates, finance (GST invoices, credit notes, expenses, vendors, purchase costs, settlements, GST reports, profit and loss), the Vault (encrypted keys and private records), integrations, team and roles, audit log, system health, and the MCP server for coding agents.

## The golden rule: everything the store shows is controlled here

If the store shows it, Mission Control edits it: products, prices, images, every word, every link, SEO, emails, launch and maintenance modes. A new store feature is not done until its content and settings have a screen here. Nothing about the store's content is hardcoded on either side.

## Commands

- From the root folder: `npm run mission-control` (or `npm run mc`) starts backend and frontend together (ports 8200 and 3200, freed first).
- Backend, from `backend/`: `air` (hot reload), `go build ./...`, `go test ./...`, `golangci-lint run`, `govulncheck ./...`, `go run ./cmd/migrate up|down|status`, `sqlc generate`.
- Frontend, from `frontend/`: `npm run dev`, `npm run build`, `npm run typecheck`, `npm run lint`, `npm run test`, `npm run e2e`.
- Charts: Bklit through the shadcn registry, `npx shadcn@latest add @bklit/<chart>`.
- Local runs use the Neon development project `norave-dev` (branch `dev`) in `backend/.env`. Agents never point a local run at the production project `norave` or production keys.

## Layout

- `backend/cmd/{api,worker,migrate}`, `backend/internal/{config,httpapi,<domain>,platform,mcp}`, `backend/db/{migrations,queries}`. One domain per folder: `handler.go`, `service.go`, `repo.go` (sqlc), `types.go`, tests beside them. MCP: every tool is a card in `internal/mcp/` (docs/MCP.md).
- This repo owns DB schemas `catalog`, `content`, `admin`, `ops`, `finance`, `vault`, the DB roles and their grants. It reads `commerce` and `analytics` and may update only order status and fulfilment columns. Never write a migration that touches a store schema.
- `frontend/src/app/(auth)` and `src/app/(dashboard)/<area>`, `src/components/ui` (primitives), `src/components/shared` (shell, entity table, form modal, confirm dialog, pagination, KPI tile, charts), `src/features/<domain>/{api/{schemas,keys,hooks}.ts, components/}`, `src/lib/{api,env,format}`, `src/styles/tokens.css`.

## Security rules (non negotiable)

- **Auth:** Argon2id passwords, TOTP 2FA on by default for every account (each person may turn it off in Account settings, owner decision 2026-11-13; off means password only sign in and step up), opaque sessions hashed at rest (idle 30 min, absolute 12 h), CSRF token on every state change, Turnstile and rate limit on login, lockout after repeated failures.
- **Authorization:** every route declares the permission it needs; checked in middleware and again in the service for object rules. Roles: owner, admin, editor, operations, finance, viewer. Default deny.
- **Step up:** refunds, role changes, exports, Vault reveals and token creation ask for a fresh 2FA code.
- **Vault:** AES-256-GCM envelope encryption under `VAULT_MASTER_KEY`. Values masked by default, owner only, never sent to the browser unless revealed after step up, never logged, every reveal and change audited.
- **Audit:** every write records actor, action, target, before and after JSON, through the audit helper. A write without an audit row is a bug.
- **Publishing:** content and catalog changes save as drafts; publish creates a version and an outbox row in the same transaction. The worker calls the store with HMAC signed requests and retries until done.
- **Uploads:** presigned R2 uploads only, type and size checked on the server, server generated keys, never trust the file name.
- **MCP (Phase 18, docs/MCP.md):** apps connect by OAuth on the NORAVÉ Connect page with the member's own sign in and a fresh 2FA code (their password when they have no login code, owner 7 Dec 2026); tokens hashed, one hour access and rotating 30 day refresh, ended by the database the moment the member's password, 2FA, role, partner flag or status changes. A tool calls the screens' own routes as the person, so it can never exceed their role; Look only apps never see a change tool; changes ask the person first; refunds, the Vault, keys, the team and bulk downloads are never exposed (`how_to_in_mission_control` gives the steps instead); every call audited "through" the app. Every new route gets its tool card or a how to entry in the same step.

## Backend rules

- **Router and chain:** chi. Order: request ID, logger, recover, security headers, CORS, body limit, timeout, rate limit, session, CSRF, permission. Register every route on the main router so logging covers it.
- **SQL:** sqlc only. No string built SQL, ever. Index every list filter and sort, check with `EXPLAIN`. Soft delete with `deleted_at` where the architecture says so; orders and invoices are never deleted.
- **Validation:** every body and query param through `validator` tags plus service rules. Reject unknown JSON fields. 1 MB body limit.
- **Errors:** one envelope `{"error":{"code","message","fields","request_id"}}`, correct status codes (400, 401, 403, 404, 409, 422, 429, 500, 503). Never 200 with an error. Never leak internals; log them.
- **Money and tax:** integer paise, never floats. GST math (CGST plus SGST inside the home state, IGST outside, HSN per line) in one package with table tests. Invoice numbers gapless per financial year, issued inside a locked transaction. Tax rules double checked with the owner's CA before launch.
- **Every new batch rule:** who is on it is written five times in `db/queries/people.sql`; change all five and keep `internal/people/batch_rule_test.go` passing. Details in `docs/PEOPLE-LISTS.md`.
- **Timeouts:** context deadline on every DB call and outside call (10s), retries with backoff, circuit breaker for outside services. Graceful shutdown on SIGTERM.

## Logging (every change ships its logs, like it ships a commit message)

- `log/slog` only. Never `log.Printf` or `fmt.Printf`. Use `InfoContext`, `WarnContext`, `ErrorContext` with the request `ctx` so request ID and user follow.
- Dev output is the pretty terminal view: 12 hour time, coloured level, emoji per event kind, one plain sentence, details on an indented line, this service in its own colour. Production is JSON. Set by `LOG_FORMAT`.
- A good line reads like a sentence to a non developer: "Expense added by Simran through MCP, ₹295 for e-signature". Message is a fixed phrase, details go in fields. Names over raw IDs.
- Levels: ERROR someone must act, WARN handled problem or user mistake, INFO worth knowing, DEBUG noise.
- Already automatic, do not duplicate: every request, MCP tool call, outside HTTP call, failed or slow query, panic, job run. New goroutines and jobs go through the logging job helpers.
- Never log secrets, Vault values, tokens, request bodies, card data, OTP codes or full personal details.
- A new frequent event kind gets its own pretty layout and emoji, with a test.

## Frontend rules

- **Fully responsive, always.** Mission Control is used on a phone too. Every page works at 360, 390, 768, 1024, 1280 and 1536 px: sidebar becomes a bottom sheet or drawer on phones, tables become cards, charts stay readable at 360 px, touch targets at least 44 px, no horizontal page scroll.
- **Themes:** only light and dark, from CSS variables in `styles/tokens.css`. Never hex or Tailwind palette colours in components, never `style={{}}` for colour or layout. Chart colours read from tokens through one chart theme hook.
- **Look:** calm, black and white, same brand family as the store, dense where data needs it but never cramped. Components from shadcn and Bklit are restyled to tokens.
- **Analytics are shown visually (owner rule, 2026-11-15):** every screen with analytical data (Live, Visitors, Funnel, Demand, the dashboard, and later money, orders and stock) leads with charts and dashboard cards; tables are the detail underneath, never the only view. Charts come from Bklit (`npx shadcn@latest add @bklit/<chart>`: bar, area, line, funnel, pie, ring, radar); anything Bklit lacks (an hour by day heatmap) is built on the same chart tokens in `components/charts/`.
- **Every number opens where it comes from (owner rule, 2026-12-02):** every analytics card, number, chart bar and row links to the screen and list its number is counted from (`KpiTile` takes `href`; leave it out only when the person may not open that page). If no list matches the count, add a filter so it does (the Refunds tile opens `/orders?status=refunds`). Fewer, useful boxes; no dead ones. Reason: the owner found dashboard boxes that went nowhere on click.
- **A new Dashboard figure joins everything in the same change (owner rule, 2026-12-08):** the MCP `dashboard` tool reads it too (`internal/mcp/tools_analytics.go`, its wording kept in step), and a new card is a `Section` (so the search bar finds it on the page) with a line in the Dashboard's `parts` in `nav.ts` carrying the permission its card needs. Money stays with money roles on the server, and an average divides like by like (real money over real orders, never test orders). Details: `docs/DASHBOARD.md`.
- **Lists:** the URL query string is the source of truth for page, size, search, filters and sort. Shared entity table, pagination (10, 20, 50, 100), keep previous data while paging.
- **Dialogs:** every form in the shared form modal, every delete in the shared confirm dialog. While saving, buttons say "Saving", inputs are disabled and the dialog cannot be dismissed.
- **Data:** TanStack Query with the key hierarchy `all, lists, list(filters), details, detail(id)`. Every response parsed with Zod. One API client in `lib/api`; 401 sends to login, other errors map to friendly messages.
- **Forms:** React Hook Form plus Zod, field errors from the API shown on the right field.
- **Loading:** every loading state is a skeleton that mirrors the real layout with varied widths `W = [55, 70, 48, 65, 58, 72]`, exported beside the view. Never a spinner or blank space.
- **Shared components first.** Search `components/` before building. If a pattern appears twice, extract it. Never a native `<select>`, `<input type="time">`, `window.confirm()` or `alert()`.
- **Sidebar highlight (owner rule, 2026-11-25):** exactly one sidebar item is lit, the one for the page open now, and it lights the moment it is tapped. Which one is decided only by `activeHref` in `src/components/shell/nav.ts` (a link to a part of a page such as `/site#menu` wins on that part; otherwise the closest page, so `/invoices/seller` lights Seller details, not Invoices). Never compare paths by hand in the sidebar. A new nav item that is a #part of a page or sits under another item's address gets a case in `nav.test.ts`. Reason: Navigation, Brand and site and Seller details kept showing Site content or Invoices lit.
- **Blinking Dot (owner rule, 2026-12-02):** anything new a team member should notice gets a Blinking Dot. Every feature that creates such a thing (an order, a request, a complaint, a stock or batch change, a failure, a due date) registers a news kind in `internal/news` in the same step: its query, the screen's permission, tab, part, loud or quiet, a plain line, `RowDot`, `NewsPart`, `MarkAllSeen` and `NewsElsewhere` on its screens, and a test. Seen is per person and the role filters it on the server. How, the kinds and the checklist: `docs/BLINKING-DOT.md`. Reason: the owner wants nothing new missed by any partner, and the pattern reused by name.
- **Easy editing (owner rule, 18 Dec 2026):** every screen follows the rules and uses the parts in `docs/EASY-EDITING.md`: change it where you see it, pick never type what the system knows, choice cards for 2 to 5 options, Try again on every failed list, every number opens its list, made in steps, AI fills only when tapped. Reason: partners who are not technical found Mission Control too complex.
- **Dropdowns:** every dropdown, now and later, is the shared Pixel Select style, the same in the store and Mission Control. Pick one lists use `components/shared/px-select.tsx`; action menus use `components/ui/dropdown-menu.tsx`; both use the pieces in `components/shared/dropdown/`. A button that grows into a panel uses `dropdown/expanding-popup.tsx`. Never build another dropdown.
- **Fonts:** defaults are Gelasio (`--font-display`) and Inter (`--font-body`); the owner may switch them in Mission Control from the bundled set (S6f), so components always use the two tokens, never a font name. Components brought in from 21st.dev, shadcn or elsewhere lose their own fonts, canvas text included.
- **Text from Mission Control is Markdown:** every shopper facing text is stored as Markdown and shown through the one shared Markdown component (no raw HTML, links only to store paths or https). SEO title and description, alt text, link addresses, button labels, SKUs and prices stay plain text.
- **Animation:** Motion (`motion/react`) first, or another motion library where it fits better, never hand written CSS keyframes. Heavy content (WebGL, canvas) starts after the motion finishes.
- **Motion:** animation in all things (owner rule, 2026-12-17, see the root `CLAUDE.md`): every interaction and state change animates, quick and quiet, shared tokens, respects `prefers-reduced-motion`. No `motion.div` per item in lists of 10 or more.
- **Every change animates in and out (owner rule, 18 Dec 2026):** whatever appears also leaves with motion, never vanishing in one frame: panels, rows, marks, messages, empty states and skeletons swapping for content. Ease out when something arrives, ease in and out when it moves or leaves, and the leaving is quicker than the arriving (Motion's `AnimatePresence` with an `exit`). A change that only animates one way is a finding in review.
- **Code:** TypeScript strict, no `any`. Never define a component inside another's body. `React.memo` list items. No file over 700 lines, plan a split past 500.
- **No location, ever (owner rule, 2026-11-12):** never write where NORAVE or its owner is based (Ludhiana, Patiala, Punjab, or India as a place) in code, copy, READMEs, banners, docs, commits or posts. It reads cheap for a luxury house. Write Amazon.in for the marketplace and IST for the time zone. Only where the exact word is needed to work: real handles and emails (@norave.india, norave.india@gmail.com), the GitHub organisation NORAVE-INDIA, official bodies (IP India, GS1 India), and country of origin on product data (a legal field).
- **No technical details on screen:** copy never shows pixel sizes, file sizes in KB or MB, formats or other internals (for example "Saved as 512 by 512 pixels"). Say only what the person needs, in plain words.
- **Copy:** no em dashes or double dashes on screen. Prices like ₹499. Times 12 hour with uppercase AM/PM. Dates like 12 Nov 2026.

## Testing

- Tests first for backend logic (`ecc:tdd-workflow`): table driven Go tests, integration tests against the local test database `norave_test` on this Mac, never the database localhost shows (since 24 Dec 2026; the command is in `backend/db/migrations/README.md`). Database tests create only `test-` named rows and remove them, except the few orders the order lifecycle test leaves behind (orders are never deleted). Never the production project `norave`. Auth, permissions, Vault, GST and invoice numbering have exhaustive tests.
- Frontend: Vitest and Testing Library for components, Playwright e2e in headed Chrome for flows (log in with 2FA, publish a product, process an order, add an expense).
- **Test orders never email the team (owner, 2026-12-10):** staging shares the development database, so its worker sees every order a test makes. Any team alert about an order, request or complaint (new order, cancel, help, return) claims the row first, then skips the send when the shopper's address is a test one (`mail.NoMailbox`: `.invalid`, `.test`, `.example`, `.localhost`), leaving `sent_to` 0. A new alert kind does the same, with a test. Reason: on 10 Dec 2026 DB test orders NRV-2078 to 2080 emailed the whole team.
- MCP tools tested from a real agent session as well as unit tests.
- Reproduce before patching: run the exact failing input through the real code path first. If it does not reproduce, say so.

## Simulate real users and regression test (after every step)

A step is not done until it has been used the way real people will use it, and everything built before it still works.

1. **Act out every kind of user** in the real browser through the real entry point, following `../qa/mission-control/USER-JOURNEYS.md`. Roles: owner, admin, editor, operations, finance and viewer (from S3), each trying both what they may do and what they may not (a viewer trying to change a price must be refused), plus a coding agent using MCP (from S12f) and someone signed out.
2. **Each person does what they would really do,** including mistakes: wrong input, double clicks, back button, slow or lost connection, an expired session, a phone held sideways. Check what they see at every point is right and kind.
3. **Regression:** after the new journeys pass, run every journey already in `../qa/mission-control/USER-JOURNEYS.md` from earlier steps (Playwright for the ones that are automated, by hand for the rest), plus all unit and e2e tests. Anything that used to work and now does not is fixed before the step is closed.
4. **Write it down:** add the new journeys to `../qa/mission-control/USER-JOURNEYS.md` with the step that added them, and record the result of the run (date, what passed, what was fixed) in the run log at the bottom of that file.
5. **Local only, never committed:** browser test scripts (`frontend/e2e/`, `frontend/playwright.config.ts`), screenshots and QA notes stay on the Mac (gitignored, notes in the root `qa/` folder, which is not a repo). The repo only carries the product and its unit tests. Use Claude in Chrome too for checking navigation, animations and the user simulations by eye.

## QA like a user

A green build is not done. Walk the real entry point from the sidebar, screenshot every state (rest, hover, focus, loading, empty, error, saving) at all six widths in light and dark, and look at them. Check that dropdowns and popovers stay on screen, nothing overlaps, and content is right (real names, not IDs). Measure claims instead of eyeballing. Say exactly what was checked.

## Skills to use

Plan with `ecc:plan` and `ecc:blueprint`. Build with `ecc:golang-patterns`, `ecc:backend-patterns`, `ecc:api-design`, `ecc:postgres-patterns`, `ecc:database-migrations`, `ecc:mcp-server-patterns`, `ecc:finance-billing-ops`, `ecc:inventory-demand-planning`, `ecc:dashboard-builder`, `ecc:frontend-design-direction`, `ui-ux-pro-max`, `impeccable`, `ecc:make-interfaces-feel-better`. Test with `ecc:tdd-workflow`, `ecc:golang-testing`, `ecc:react-testing`, `ecc:e2e-testing`, `ecc:browser-qa`. Review with `ecc:go-review`, `ecc:react-review`, `ecc:security-review`, `ecc:database-reviewer`. Close with `ecc:verification-loop`.

## Git and docs

- Work on `phases-v2` (it replaced `phases` on 2026-12-03, after the phase plans were revised); once a step is built and tested, merge it through `dev` into `stage` and test it there, then carry on to the next step; never `main` unless the owner says so, and never ask about it (owner rule, 2026-12-03, "Working on its own" in the root `CLAUDE.md`). A push to `phases-v2` or `dev` runs no pipeline, `stage` deploys staging, `main` is production. No force push, hard reset or branch deletion without asking.
- **Commit at once, push only when asked, checks alongside (owner rule, 2026-11-15):** commit the moment a change works, in small commits, then start `golangci-lint run`, `go test ./...` and the frontend `npm run lint`, `typecheck` and `test` in the background at the same time. Anything that fails is fixed as its own follow up commit. Nothing waits for a check before committing. Pushing `dev` runs nothing and is free. Merge `dev` into `stage` (`--no-ff`) only when the owner asks, then watch the GitHub "CI and staging deploy" run (`gh run watch`) in the background and fix anything it finds as a new commit on `dev`. Reason: the page builder work was pushed on 2026-11-14 without the lint ever being run locally, and staging deploys stopped for a day before anyone saw it; and the owner decides what reaches staging.
- **Check like GitHub before every release (owner rule, 2026-12-07):** before any merge into `stage`, run `scripts/check-like-ci.sh` and merge only when it ends with "All checks GitHub runs passed here." It runs exactly the CI steps (Go tests with `-race`, golangci-lint, govulncheck, the frontend typecheck, lint, tests and build) with the Go version in `backend/go.mod`, which is the one GitHub uses, not the Mac's newer Go. Reason: on 7 Dec 2026 a test passed on the Mac's Go 1.27 and failed on GitHub's Go 1.26, and releases kept failing once and passing after a fix. Never write a test that depends on compiler details (function names, inlining); test what the code does. When a step is added to `ci.yml`, add it to the script in the same commit.
- After every task give a one line commit message: `FEATURE:`, `ENHANCEMENT:`, `BUG:`, `REFACTOR:`, `STYLE:`, `CHORE:`. Written for users, plain words, no internal names, no em dashes. Never mention Claude or AI.
- `.env` and `.env.local` are gitignored; never print or commit them, back them up before any reset. Keep `.env.example` in step with every new setting.
- Scratch scripts and debug logging stay local and are removed when done.
- After a significant feature or a fix with non obvious context, ask whether to note it here (a rule) or in `docs/` (feature detail). Log final decisions in `../norave-workspace/decisions/DECISIONS.md`.
