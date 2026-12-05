# Pinned pages

Owner request, 5 Dec 2026. Plan: `norave-workspace/08-strategy/tech/PINNED-PAGES-PLAN.md`.

- **What a person sees:** hovering a menu item (or tabbing to it) shows a straight pin at its right edge. Clicking it tips the pin into a lean and the item glides up into **Pinned**, at the very top of the menu, above New; clicking a pinned item's pin stands it back up and the item glides home (to New when it has news not looked at yet). Pinned items keep the order they were pinned in. A group whose items are all pinned hides its heading.
- **On a phone** (no hover): only the open page and pinned items show their pin, 44 points to tap, so a tap at a row's edge never pins by accident. Tapping a pin keeps the menu open.
- **At most eight.** The ninth says "Eight pinned already. Unpin one first." at the top of the menu, in view even when it is scrolled.
- **Saved with the person's account**, so the phone and the laptop match; each person has their own. Pins on pages the person can no longer open are not shown, and are dropped on their next pin so they never count towards the eight.
- **Two tabs:** each save sends the list the page last had; a save from a tab with an older list is refused ("Your pins changed in another tab. Here they are now.") and the menu shows the current list. Fast taps save one at a time, in order.
- **Motion:** measured and glided with Motion's `animate()` (no Motion element per menu row); the row it left closes and the row it lands in opens on the same spring, so the rows around it never jump. With reduced motion everything changes place at once.
- **Keyboard and screen readers:** the pin is a button after each link ("Pin Expenses", pressed when pinned); focus stays on it after the move, and "Expenses pinned" is announced.
- **Who:** every signed in person pins their own menu (all six roles); a pin never grants a page, which still checks its own permission. Each save is in the audit log ("Pinned 2 pages in their menu").
- **Pieces:** migration `00070_nav_pins.sql` (`admin.staff_users.nav_pins`, at most 8), `GetSessionByHash` reads it and the session body carries `pins`, `internal/auth/pins.go` (`PUT /v1/auth/pins`, `SavePins`), `components/shell/app-sidebar.tsx`, `nav-pins.tsx` (the pin, after chatcn's Pin drop on 21st.dev), `nav.ts` (`placeItems`, `togglePin`), `useSavePins` in `features/auth/api/hooks.ts`.
- **Tests:** `pins_test.go` (the list checks), `TestPinsHTTP` (save, the session, another person untouched, an older tab refused, bad lists in words, audit rows, signed out), `nav.test.ts`, `app-sidebar.test.tsx` (pin, unpin, the ninth refused, a failed save and an older tab said, the closing row, reduced motion).
