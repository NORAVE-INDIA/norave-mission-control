-- The emails of a campaign (Phase 15, 15d). Mission Control keeps each until it is due, then hands it to the store,
-- which keeps the send log (commerce.message_sends) read here by the email's id. Plan:
-- norave-workspace/08-strategy/tech/PHASE-15-CAMPAIGNS-PLAN.md 10.9.

-- name: CampaignEmails :many
-- A campaign's emails, oldest first, each with what the store did with it so far.
SELECT e.id, e.subject, e.body, e.button_label, e.button_path, e.state, e.send_at, e.handed_at, e.people,
       e.stopped_at, e.updated_at, e.updated_by_name, COALESCE(e.sent_by_name, '')::text AS sent_by_name,
       COALESCE(m.sent, 0)::int AS sent, COALESCE(m.waiting, 0)::int AS waiting, COALESCE(m.said_no, 0)::int AS said_no,
       COALESCE(m.called_off, 0)::int AS called_off, COALESCE(m.cannot, 0)::int AS cannot,
       COALESCE(m.failed, 0)::int AS failed, COALESCE(m.unsubscribed, 0)::int AS unsubscribed
  FROM content.campaign_emails e
  LEFT JOIN LATERAL (
    SELECT count(*) FILTER (WHERE s.status IN ('sent', 'unknown')) AS sent,
           count(*) FILTER (WHERE s.status IN ('queued', 'sending')) AS waiting,
           count(*) FILTER (WHERE s.status = 'skipped' AND s.reason = 'said_no') AS said_no,
           count(*) FILTER (WHERE s.status = 'skipped' AND s.reason = 'called_off') AS called_off,
           count(*) FILTER (WHERE s.status = 'skipped' AND s.reason NOT IN ('said_no', 'called_off')) AS cannot,
           count(*) FILTER (WHERE s.status = 'failed') AS failed,
           count(*) FILTER (WHERE s.unsub_at IS NOT NULL) AS unsubscribed
      FROM commerce.message_sends s WHERE s.email_id = e.id
  ) m ON e.handed_at IS NOT NULL
 WHERE e.campaign_id = $1
 ORDER BY e.created_at, e.id;

-- name: LockCampaignEmail :one
SELECT id, campaign_id, subject, body, button_label, button_path, state, send_at, handed_at, people, stopped_at
  FROM content.campaign_emails WHERE id = sqlc.arg(id) AND campaign_id = sqlc.arg(campaign_id) FOR UPDATE;

-- name: CampaignEmailCount :one
SELECT count(*)::int FROM content.campaign_emails WHERE campaign_id = $1;

-- name: CampaignEmailsBusy :one
-- How many of a campaign's emails wait for their time or are still going out: a campaign is not deleted while any is.
-- A stop the store has not heard about yet counts as going, as the store still sends it until told.
SELECT count(*)::int FROM content.campaign_emails e
 WHERE e.campaign_id = $1
   AND (e.state = 'scheduled'
        OR (e.state = 'stopped' AND e.stop_told_at IS NULL)
        OR (e.state = 'sent' AND EXISTS (SELECT 1 FROM commerce.message_sends s
                                          WHERE s.email_id = e.id AND s.status IN ('queued', 'sending'))));

-- name: InsertCampaignEmail :one
INSERT INTO content.campaign_emails (campaign_id, subject, body, button_label, button_path, created_by_name, updated_by_name)
VALUES (sqlc.arg(campaign_id), sqlc.arg(subject), sqlc.arg(body), sqlc.arg(button_label), sqlc.arg(button_path),
        sqlc.arg(by_name), sqlc.arg(by_name))
RETURNING id;

-- name: UpdateCampaignEmail :execrows
UPDATE content.campaign_emails
   SET subject = sqlc.arg(subject), body = sqlc.arg(body), button_label = sqlc.arg(button_label),
       button_path = sqlc.arg(button_path), updated_by_name = sqlc.arg(by_name)
 WHERE id = sqlc.arg(id) AND state = 'draft';

-- name: DeleteCampaignEmail :execrows
DELETE FROM content.campaign_emails WHERE id = $1 AND state = 'draft';

-- name: ScheduleCampaignEmail :execrows
UPDATE content.campaign_emails
   SET state = 'scheduled', send_at = sqlc.arg(send_at), sent_by_name = sqlc.arg(by_name), updated_by_name = sqlc.arg(by_name)
 WHERE id = sqlc.arg(id) AND state = 'draft';

-- name: CallBackCampaignEmail :execrows
UPDATE content.campaign_emails
   SET state = 'draft', send_at = NULL, sent_by_name = NULL, updated_by_name = sqlc.arg(by_name)
 WHERE id = sqlc.arg(id) AND state = 'scheduled';

-- name: StopCampaignEmail :execrows
UPDATE content.campaign_emails
   SET state = 'stopped', stopped_at = now(), updated_by_name = sqlc.arg(by_name)
 WHERE id = sqlc.arg(id) AND state = 'sent';

-- name: HandOverCampaignEmail :execrows
-- The store took the email and its people.
UPDATE content.campaign_emails SET state = 'sent', handed_at = now(), people = sqlc.arg(people)
 WHERE id = sqlc.arg(id) AND state = 'scheduled';

-- name: StopToldCampaignEmail :exec
UPDATE content.campaign_emails SET stop_told_at = now() WHERE id = $1 AND state = 'stopped';

-- name: DueCampaignEmails :many
-- The worker's work: emails whose time has come and stops the store has not heard about, oldest first.
SELECT id, campaign_id FROM content.campaign_emails
 WHERE (state = 'scheduled' AND send_at <= now()) OR (state = 'stopped' AND stop_told_at IS NULL)
 ORDER BY COALESCE(stopped_at, send_at), id
 LIMIT 20;

-- name: CampaignEmailRecipients :many
-- Who a campaign's email goes to: its NORAVÉ people who said yes to offers now and can get email. The store checks
-- each yes again at the moment of sending.
SELECT p.customer_id::text AS customer_id
  FROM content.campaign_people p
  JOIN commerce.customers c ON c.id = p.customer_id
 WHERE p.campaign_id = $1 AND c.offers_ok AND c.anonymised_at IS NULL AND c.email IS NOT NULL
   AND lower(c.email::text) NOT LIKE '%.invalid'
 ORDER BY p.customer_id;

-- name: CampaignEmailAudience :one
-- How many of the campaign's people its emails reach now (the same people as CampaignEmailRecipients), and how many
-- of its NORAVÉ people they leave out.
SELECT count(*) FILTER (WHERE c.offers_ok AND c.email IS NOT NULL AND lower(c.email::text) NOT LIKE '%.invalid')::int AS reach,
       count(*) FILTER (WHERE NOT (c.offers_ok AND c.email IS NOT NULL AND lower(c.email::text) NOT LIKE '%.invalid'))::int AS left_out
  FROM content.campaign_people p
  JOIN commerce.customers c ON c.id = p.customer_id AND c.anonymised_at IS NULL
 WHERE p.campaign_id = $1;

-- name: CampaignSendLog :many
-- One page of an email's send log, the latest first, with the person as they are now.
SELECT s.id::text AS id, s.customer_id::text AS customer_id, COALESCE(c.email::text, '')::text AS email,
       COALESCE(c.full_name, '')::text AS full_name, COALESCE(s.status, '')::text AS status,
       COALESCE(s.reason, '')::text AS reason, s.not_before, s.sent_at, s.unsub_at,
       count(*) OVER ()::bigint AS total_rows
  FROM commerce.message_sends s
  LEFT JOIN commerce.customers c ON c.id = s.customer_id AND c.anonymised_at IS NULL
 WHERE s.email_id = sqlc.arg(email_id)
 ORDER BY COALESCE(s.sent_at, s.not_before) DESC, s.id
 LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CampaignResults :one
-- Visits that came with the campaign's code since it was made, and the paid orders those visits made (test orders
-- left out), as the funnel counts them.
-- shortcut: walks the visits since the campaign was made by the store's started_at index, filtering by code; add a
-- store index on lower(campaign) once a campaign spans many thousands of visits.
WITH v AS (
  SELECT id FROM analytics.visits WHERE lower(campaign) = sqlc.arg(code)::text AND started_at >= sqlc.arg(since)::timestamptz
)
SELECT (SELECT count(*) FROM v)::int AS visits,
       (SELECT count(DISTINCT o.id) FROM analytics.events e
          JOIN v ON v.id = e.visit_id
          JOIN commerce.orders o ON o.number = e.props->>'order'
         WHERE e.name = 'pay_start' AND o.paid_at IS NOT NULL AND NOT o.is_test)::int AS paid_orders;
