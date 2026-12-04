# Expenses and partners

Phase 9 (plan: `norave-workspace/08-strategy/tech/PHASE-9-EXPENSES-PLAN.md`). Every expense is the company's and is split between the partners. This page grows with each step; 9a (partners) is built.

## Partners (9a)

- **What a team member sees:** Money, Partners. The owner chooses who the partners are (from the team) and how they share: **Equal shares** splits each expense by head (three partners pay ₹983.34, ₹983.33 and ₹983.33 of ₹2,950, never by the rounded 33.34 percent), **Set shares** by percentages that must add to 100. Save asks for a fresh code. Everyone else who may see expenses reads the list with "Only the owner chooses the partners and their shares."
- **Partners keep their history.** A partner row has its own id and keeps the person's name. Disabling someone ends their sign in, not their partnership; removing someone from the team leaves the row (its team link set to null), and it stops being a partner on the owner's next save. People who were partners are listed under "Partners before". Past expenses keep the shares they were saved with.
- **Rights:** `expenses.view` and `expenses.manage` for owners, admins and finance, and for every partner whatever their role (it is their money); `partners.manage` for the owner only. The session carries `Partner` (read on every request from `finance.partners`), and one check, `auth.Allowed(role, partner, perm)`, is used by routes, the session body (the menu and `can()`), and, from 9b, news and search.
- **Changing shares safely:** the owner replaces the whole set at once under the partner set's lock; a deferred database check keeps active shares adding to 10,000; the page sends the revision it read, so a page left open while another tab saved is refused and shows the change. An expense save (9b) reads the set `FOR SHARE`, so a split never changes under it.
- **Pieces:** migration `00064_partners.sql` (`finance.partners`, `finance.partner_set` with `revision` and `equal`), queries `db/queries/finance_partners.sql`, `internal/finance/split` (the split, pure Go: largest remainder, odd paise in the partners' order), `internal/finance/partners` (service and routes `GET /v1/partners`, `PUT /v1/partners`), screen `frontend/src/features/finance/components/partners-view.tsx`, page `/partners`.
- **Tests:** `split_test.go` (the parts always add up on 20,000 random splits), `TestExpensePermissions`, `TestPartnersHTTP` (owner with a fresh code, admin refused, a partner who is an editor gains and loses expenses at once, a stale page, shares not adding up, a disabled partner kept, the audit log), `partners-view.test.tsx`.

## Next

9b expenses by hand, 9c bills attached, 9d balances and settle up, 9e reading the bill (waits for the owner's choice of service).
