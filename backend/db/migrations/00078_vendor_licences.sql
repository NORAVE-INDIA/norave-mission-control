-- BIS licences on a vendor (Phase 12, step 12d, 6 Dec 2026). Footwear must come from a BIS licensed maker, so each
-- maker's licences are kept with their Indian Standard, what they cover, the days they are in force (IST) and one
-- optional file (a photo or PDF, kept in the private bucket like expense bills). A licence is never deleted: removing
-- one marks it, and the audit log keeps every change. Ordering footwear from a maker with none in force asks first.
-- Plan: norave-workspace/08-strategy/tech/PHASE-12-SOURCING-PLAN.md, "12d in detail".

-- +goose Up
CREATE TABLE finance.vendor_licences (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  vendor_id        uuid NOT NULL REFERENCES finance.vendors (id),
  number           text NOT NULL CHECK (char_length(number) BETWEEN 1 AND 60),
  standard         text NOT NULL CHECK (char_length(standard) BETWEEN 1 AND 60),
  covers           text NOT NULL DEFAULT '' CHECK (char_length(covers) <= 300),
  valid_from       date NOT NULL,
  valid_until      date NOT NULL,
  file_key         text,
  file_type        text CHECK (file_type IN ('application/pdf', 'image/jpeg')),
  file_name        text CHECK (char_length(file_name) <= 120),
  version          integer NOT NULL DEFAULT 1,
  created_by       uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  created_by_name  text NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  updated_by_name  text NOT NULL,
  updated_at       timestamptz NOT NULL DEFAULT now(),
  removed_at       timestamptz,
  removed_by_name  text,
  CONSTRAINT vendor_licences_days CHECK (valid_until >= valid_from),
  CONSTRAINT vendor_licences_file CHECK ((file_key IS NULL) = (file_type IS NULL) AND (file_key IS NULL) = (file_name IS NULL)),
  CONSTRAINT vendor_licences_removed CHECK ((removed_at IS NULL) = (removed_by_name IS NULL))
);
CREATE INDEX vendor_licences_vendor_idx ON finance.vendor_licences (vendor_id) WHERE removed_at IS NULL;
-- One licence number once among those kept (a removed one may be added again).
CREATE UNIQUE INDEX vendor_licences_number_key ON finance.vendor_licences (upper(number)) WHERE removed_at IS NULL;

-- A licence is never deleted, only marked removed.
REVOKE DELETE, TRUNCATE ON finance.vendor_licences FROM mc_api;

-- +goose Down
DROP TABLE finance.vendor_licences;
