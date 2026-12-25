-- Google search (REACH-PLAN.md R8b, 24 Dec 2026): what Google Search Console says about norave.in, read by the
-- google_search job once a day and kept here, so the screen never asks Google. Only totals: Google gives no person's
-- details, and hides searches too rare to be anonymous. Days are Google's own (Pacific time), final ones only.

-- +goose Up
CREATE TABLE ops.google_search_days (
  day       date PRIMARY KEY,
  clicks    integer NOT NULL CHECK (clicks >= 0),
  shown     integer NOT NULL CHECK (shown >= 0),
  -- The average place in the results, 1 is the top.
  place     double precision NOT NULL CHECK (place >= 0),
  -- Times shown inside Google's AI answers; NULL when Google did not say.
  ai_shown  integer CHECK (ai_shown >= 0)
);

-- The same numbers for each search people typed, and for each page Google showed. A page of the store is kept as its
-- path, anything else on the domain as its address.
CREATE TABLE ops.google_search_rows (
  day     date NOT NULL,
  kind    text NOT NULL CHECK (kind IN ('search', 'page')),
  key     text NOT NULL CHECK (char_length(key) BETWEEN 1 AND 500),
  clicks  integer NOT NULL CHECK (clicks >= 0),
  shown   integer NOT NULL CHECK (shown >= 0),
  place   double precision NOT NULL CHECK (place >= 0),
  PRIMARY KEY (day, kind, key)
);

-- One row: the last day Google has settled, when a read last worked, and the last problem, shown on the screen.
CREATE TABLE ops.google_search_sync (
  id            integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  through       date,
  last_ok_at    timestamptz,
  last_try_at   timestamptz,
  last_problem  text NOT NULL DEFAULT '' CHECK (char_length(last_problem) <= 400)
);
INSERT INTO ops.google_search_sync (id) VALUES (1);

-- +goose Down
DROP TABLE ops.google_search_sync;
DROP TABLE ops.google_search_rows;
DROP TABLE ops.google_search_days;
