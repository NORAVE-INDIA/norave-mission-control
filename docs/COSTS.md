# Costs (Phase 11)

Vendors, purchase cost per size, recurring costs and input credit. Plan: `norave-workspace/08-strategy/tech/PHASE-11-COSTS-PLAN.md`.

## 11a Vendors (built 5 Dec 2026)

The people and companies NORAVÉ buys from or pays: makers, services, marketplaces.

- **Where:** Money, Vendors (`/vendors`, `?vendor=<id>` opens one, `?show=no|all` for switched off ones). Also the search bar (name, GSTIN, what they make).
- **A vendor:** name (unique, case ignored), GSTIN (checked like invoices, unique), what they make or do, phone, email, notes, active. Never deleted: switched off, it is no longer offered on new expenses and old expenses keep it.
- **From a lead:** Leads, open a lead, Make a vendor. Carries the name, the category as "what they make" and the phone, and links back to the lead. A second tap opens the vendor already made. A lead whose name is already a vendor says so and offers Open that vendor.
- **On an expense:** the Vendor pick fills Who was paid and the GSTIN. The expense keeps the name it was saved with (`vendor_name`) beside `vendor_id`; typing another name drops the pick. Old Phase 9 expenses have no vendor until edited.
- **What was spent:** the vendor sheet shows the total, the count and the five latest expenses, each a link, for people who see expenses.

### Who may do what

| Role | Sees vendors | Sees spend | Adds or changes | Make a vendor from a lead |
|---|---|---|---|---|
| Owner, admin | yes | yes | yes | yes |
| Finance | yes | yes | yes | no (no Leads) |
| Operations | yes | no | no | no |
| Editor, viewer | only as partners | as partners | no | no |

Permissions `vendors.view` (partners get it through `partnerPermissions`) and `vendors.manage`. Every refusal says who may, beside the control.

### Code

- Table `finance.vendors` (migration `00069_vendors.sql`), `finance.expenses.vendor_id`. Queries `db/queries/finance_vendors.sql`, search in `search.sql`.
- Service `internal/finance/vendors` (List, Get, Save, FromLead; audit `vendor.added`, `vendor.changed`). `Input.Active` left out keeps what is stored.
- Screens `features/finance/components/vendors-view.tsx`, `vendor-sheet.tsx`, the pick in `expense-sheet.tsx`, the button in `features/leads/components/lead-sheet.tsx`.
- Tests: `internal/app/vendors_http_test.go` (roles, duplicates, versions, from a lead, expenses), `internal/auth/permissions_test.go`, `vendors-view.test.tsx`, `expense-sheet.test.tsx`.
- Blinking Dot: none (a vendor is not news).

## Next

9e Quick add and Scan a bill come before 11b (owner, 5 Dec 2026). Then 11b purchase cost per size, 11c recurring costs, 11d input credit by hand, 11e the GSTR-2B upload once a real file arrives.
