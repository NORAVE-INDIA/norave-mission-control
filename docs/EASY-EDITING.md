# Easy editing

How Mission Control stays easy for a partner who is not technical (phases E0 to E8, 18 Dec 2026). Plan and history: `norave-workspace/08-strategy/tech/MC-EASY-PLAN.md`. Every new screen follows these rules and uses these parts; a screen that does not is a finding in review.

## The rules

1. **Change it where you see it.** A tile, chip, badge or number opens the control that changes it, in place (Quick edit), never a scroll to a field further down.
2. **Pick, never type, what the system already knows:** store addresses, products, collections, size charts, people, pages. Typing stays for words.
3. **Choice cards for 2 to 5 options,** each with an icon and one line on what follows. Longer lists stay on the Pixel Select.
4. **One home per job.** A second way in is a link to the first, never a copy.
5. **Nothing missed silently.** What a shopper would not find shows in Readiness and Needs you, with a one tap fix.
6. **No sideways page scroll** at 360, 390, 768, 1024, 1280 and 1536. Tables become cards on phones; a row of pills or tabs slides inside itself.
7. **Every list that does not load says so with Try again,** and a search or filter that finds nothing offers the way back (Show every …).
8. **Every number opens the list it is counted from.**
9. **Made in steps:** anything with more than a few decisions is asked one question at a time, with Back, a last look with Change, then one Save.
10. **AI fills it in,** only when tapped: Write it for me puts words in the box unsaved with Undo; Read it for me says what a screen shows in plain words. Both use only the facts on the screen (see [AI](AI.md)).
11. **Every role:** the server checks; a person who may not act is told why next to the control.

## The parts

| Part | File | Use it for |
|---|---|---|
| Store link picker | `components/shared/store-link-field.tsx` | Any field that leads to a store page; warns when the page is no longer on the store |
| Product picker | `features/pages/components/product-picker.tsx` | Choosing pieces by photo and name |
| Choice cards | `components/shared/choice-toggle.tsx` | 2 to 5 options, each with an icon (type enforced) |
| Question steps | `components/shared/question-steps.tsx` | Making something one question at a time |
| Quick edit | `components/shared/quick-edit.tsx` | A small form opened next to the tile it changes |
| Where it shows | `features/catalog/components/where-it-shows.tsx` | Every place a product appears on the store, with switches |
| Hub cards | `features/site/components/site-hub.tsx` | A big page split into cards that each open one part |
| Swipe row | `components/shared/swipe-row.tsx` | A row of pills or tabs wider than a phone |
| Load failed and empty states | `components/shared/empty-state.tsx` (`LoadFailed`, `EmptyState`) | Try again, and a way forward when a list is empty |
| KPI tile | `components/shared/kpi-tile.tsx` (`href`) | A number that opens its list |
| Write it for me | `components/shared/ai-words.tsx` (`AiWordsMenu`, `fill`) | AI words for a box, from the screen's facts |
| Read it for me | `components/shared/ai-reading.tsx` (`AiReading`) | AI reading of a screen: Funnel, Audit log, System |

Every part animates with Motion on the shared tokens, respects reduced motion, has 44 px touch targets on phones, works by keyboard, and has a unit test.
