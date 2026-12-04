-- Bills on expenses (Phase 9, step 9c, 5 Dec 2026). A bill is uploaded before its expense is saved: it waits with no
-- expense, belonging to whoever uploaded it, and is attached when the expense is saved. One never attached is removed
-- by the bill_cleanup job after a day. Taken off an expense, a bill keeps its row and its file (bills are tax
-- records): triggers refuse deleting an attached bill, moving or changing it, or emptying the table.
-- Files live in the private bucket at bills/<id>.<pdf|jpg>.
-- Plan: norave-workspace/08-strategy/tech/PHASE-9-EXPENSES-PLAN.md.

-- +goose Up
CREATE TABLE finance.expense_bills (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  expense_id       uuid REFERENCES finance.expenses (id),
  file_key         text NOT NULL UNIQUE CHECK (file_key ~ '^bills/[0-9a-f-]{36}\.(pdf|jpg)$'),
  content_type     text NOT NULL CHECK (content_type IN ('application/pdf', 'image/jpeg')),
  size_bytes       integer NOT NULL CHECK (size_bytes > 0),
  -- The stored file's SHA-256, so the same file on two expenses is pointed out.
  sha256           text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
  -- The upload it came from, once: two confirms of one upload at once make one bill.
  upload_token     text NOT NULL UNIQUE CHECK (upload_token ~ '^[0-9a-f]{32}$'),
  -- The name the person's file had, shown only to tell bills apart; never used as a key.
  file_name        text NOT NULL CHECK (char_length(file_name) BETWEEN 1 AND 120),
  uploaded_by      uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  uploaded_by_name text NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  attached_at      timestamptz,
  detached_at      timestamptz,
  detached_by_name text,
  CONSTRAINT expense_bills_attached CHECK ((expense_id IS NULL) = (attached_at IS NULL)),
  CONSTRAINT expense_bills_detached CHECK (detached_at IS NULL OR expense_id IS NOT NULL)
);
CREATE INDEX expense_bills_expense_idx ON finance.expense_bills (expense_id) WHERE expense_id IS NOT NULL;
CREATE INDEX expense_bills_waiting_idx ON finance.expense_bills (created_at) WHERE expense_id IS NULL;
CREATE INDEX expense_bills_sha_idx ON finance.expense_bills (sha256);

-- +goose StatementBegin
CREATE FUNCTION finance.keep_attached_bills() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
  IF TG_OP = 'DELETE' AND OLD.expense_id IS NOT NULL THEN
    RAISE EXCEPTION 'a bill attached to an expense is never deleted' USING ERRCODE = 'restrict_violation';
  END IF;
  IF TG_OP = 'UPDATE' AND OLD.expense_id IS NOT NULL AND (NEW.expense_id IS DISTINCT FROM OLD.expense_id
      OR NEW.file_key <> OLD.file_key OR NEW.sha256 <> OLD.sha256 OR NEW.content_type <> OLD.content_type) THEN
    RAISE EXCEPTION 'a bill stays on the expense it was attached to, as it was' USING ERRCODE = 'restrict_violation';
  END IF;
  IF TG_OP = 'DELETE' THEN
    RETURN OLD;
  END IF;
  RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER expense_bills_keep
  BEFORE UPDATE OR DELETE ON finance.expense_bills
  FOR EACH ROW EXECUTE FUNCTION finance.keep_attached_bills();

-- +goose StatementBegin
CREATE FUNCTION finance.no_truncate_bills() RETURNS trigger
LANGUAGE plpgsql
SET search_path = pg_catalog, pg_temp
AS $$
BEGIN
  RAISE EXCEPTION 'bills are tax records and are never emptied' USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER expense_bills_no_truncate
  BEFORE TRUNCATE ON finance.expense_bills
  FOR EACH STATEMENT EXECUTE FUNCTION finance.no_truncate_bills();

-- +goose Down
DROP TABLE finance.expense_bills;
DROP FUNCTION finance.keep_attached_bills();
DROP FUNCTION IF EXISTS finance.no_truncate_bills();
