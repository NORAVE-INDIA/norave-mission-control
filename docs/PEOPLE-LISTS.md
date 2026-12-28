# People lists: Every new batch

People, Lists shows one list per piece, collection or sold out size with a Notify me, and one list above them all: **Every new batch**. This note is about that list.

## Who is on it

Only people who said yes to every new batch themselves:

- they filled in a signup section on the store (the home page or a published page), or
- they have an account and ticked "Email me when a new batch opens" there.

A guest who only joined one piece's list is **not** on it. The store keeps that guest's `contact_ok` true, but that yes covers only the list they joined.

The rule, in `backend/db/queries/people.sql`:

```sql
c.contact_ok AND (c.signup_page IS NOT NULL OR (c.signed_up_at IS NOT NULL AND c.contact_ok_at IS NOT NULL))
```

It is written five times there: the People list filter, the counts, the days, the download and a person's Message choices (Phase 6a). Change all five together. `internal/people/batch_rule_test.go` fails if the copies stop matching, so the screen and the downloaded file never disagree. A campaign's "Add from our lists" (15c) reads the download's query (`PeopleBatchExport`, and `PeopleListExport` for Notify me lists), which also returns each person's id for that, so it adds exactly the people the download holds and is not a sixth copy.

The store's account page reads the same rule (`GetShopper` and `GetCustomerByID` in the store's `db/queries`), so the account box shows ticked exactly when the person is on this list. The store's `internal/account/batch_rule_test.go` holds the same string: change it in both repos together.

## The day someone joined

`COALESCE(signup_at, contact_ok_at, created_at)`: the first signup, else when they ticked the box, else when the person was made.

## No told date

Other lists are marked as told once a batch opens for them. Every new batch is told every time a batch opens, so it has no told date: the Mark as told button is not shown, and the server refuses it. Download the list each time a batch opens.

## Who can do what

Same as the other lists. Roles with `people.view` see it and its counts. Downloading needs `people.manage` (owners and admins) plus the fresh security check the other downloads ask for. The server checks both on the route, not only the screen.

## Sold out sizes (G3)

On a Ready to ship piece, a sold out size can be tapped and asks "Tell me when it is back". That wait is a list of its own: kind `variant`, the size's id. It is named as the piece, its size and its colour, everywhere a list is named. A piece's own page counts each person once, whether they wait for the piece, one of its sizes or both. Two helpful emails read these lists: Back in stock and Back for your size (`docs/CAMPAIGNS.md`, Journeys).

Someone who left only a number gets no email. Once their piece or size can be bought, the list's row says how many "left only a number", and owners and admins get news (`waiting_by_phone`) until it is marked told (G5).

## Releasing

Run the store migrations on a database before Mission Control reaches it:

- **00016** (`signup_page`) and **00017** (`signup_at`) add columns Mission Control reads. Without them its People and Lists screens fail.
- **00018** changes how the store saves the account box. Without it nothing fails, but shoppers who tick the box are quietly left off Every new batch. Unticking would also stop the emails of products they joined as a guest.
- **00061** lets the store save a wait for a size and a no to the birthday note. Mission Control may go first: its screens and emails read these lists, and find none until the store saves one.

## Unticking keeps the product lists

A guest's `contact_ok` was also the yes for the products they joined. When they untick the box in their account, those joins first get their own yes (`told_ok`), so only the batch emails stop. The store's `update_shopper` (migration 00018) does this.
