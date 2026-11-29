# People lists: Every new batch

People, Lists shows one list per piece or collection with a Notify me, and one list above them all: **Every new batch**. This note is about that list.

## Who is on it

Only people who said yes to every new batch themselves:

- they filled in a signup section on the store (the home page or a published page), or
- they have an account and ticked "Email me when a new batch opens" there.

A guest who only joined one piece's list is **not** on it. The store keeps that guest's `contact_ok` true, but that yes covers only the list they joined.

The rule, in `backend/db/queries/people.sql`:

```sql
c.contact_ok AND (c.signup_page IS NOT NULL OR (c.signed_up_at IS NOT NULL AND c.contact_ok_at IS NOT NULL))
```

It is written four times there: the People list filter, the counts, the days and the download. Change all four together. `internal/people/batch_rule_test.go` fails if the copies stop matching, so the screen and the downloaded file never disagree.

The store's account page reads the same rule (`GetShopper` and `GetCustomerByID` in the store's `db/queries`), so the account box shows ticked exactly when the person is on this list.

## The day someone joined

`COALESCE(signup_at, contact_ok_at, created_at)`: the first signup, else when they ticked the box, else when the person was made.

## No told date

Other lists are marked as told once a batch opens for them. Every new batch is told every time a batch opens, so it has no told date: the Mark as told button is not shown, and the server refuses it. Download the list each time a batch opens.

## Who can do what

Same as the other lists. Roles with `people.view` see it and its counts. Downloading needs `people.manage` (owners and admins) plus the fresh security check the other downloads ask for. The server checks both on the route, not only the screen.

## Releasing

The columns come from store migrations 00016 (`signup_page`), 00017 (`signup_at`) and 00018 (the time of an account yes). Run the store migrations on a database before Mission Control reaches it. Mission Control reads those columns, and its People and Lists screens fail without them.
