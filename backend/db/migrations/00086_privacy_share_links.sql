-- The Privacy page learns about share links (Phase 17, owner's request 7 Dec 2026: "change the privacy line with
-- migrations ... next deployment it should be changed automatically"). The page's words live in the site itself
-- (Mission Control > Pages), and a published version never changes (00012), so this publishes the site again the way
-- Publish does: the current version is archived and a new one, the same site with the privacy words added, becomes
-- the published one, named after Mission Control with a note saying why. A draft waiting to be published gets the same
-- words and moves one version up, so a later publish never drops them and the history stays in order. The store reads
-- the published site and refreshes its copy within minutes. The approved source copy is
-- norave-workspace/02-legal-compliance/website/privacy.md.
-- Three additions, each after a line the page already has: what a shared link keeps (a section after "When you write to
-- us"), its two cookies (after the sign in cookies) and how long (after sign in codes). A site whose privacy page
-- already has the new section is left alone, so the migration does nothing twice.

-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION pg_temp.privacy_with_share_links(p_payload jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE
AS $fn$
  SELECT CASE WHEN jsonb_typeof(p_payload->'pages'->'list') <> 'array' THEN p_payload ELSE
  jsonb_set(p_payload, '{pages,list}', (
    SELECT coalesce(jsonb_agg(
      CASE WHEN p->>'slug' = 'privacy' AND jsonb_typeof(p->'sections') = 'array' AND jsonb_array_length(p->'sections') > 0
      THEN jsonb_set(p, '{sections}', (
        SELECT jsonb_agg(
          CASE WHEN s->>'type' = 'document' AND position('### When someone shares a link with you' IN s->>'body') = 0 THEN
            s || jsonb_build_object('updated', '2026-12-07', 'body',
              replace(replace(replace(s->>'body',
                E'\n\n## Cookies and similar storage',
                E'\n\n### When someone shares a link with you\n\nSomeone at NORAVÉ may send you a private link to the lookbook or a collection. If it asks for your email, we send a six digit code to that email and keep the code only in a scrambled form, for 10 minutes. Once you open the link, we keep your email, when you opened it, how long you looked and what you saw, so the person who sent it knows it reached you. Only the few people at NORAVÉ who make these links can see this. If the link does not ask for an email, we keep the same without one.\n\n## Cookies and similar storage'),
                E'They make sure the sign in finishes in the same browser that started it.\n',
                E'They make sure the sign in finishes in the same browser that started it.\n- **nv_share_flow**, set only while you type the code for a shared link, ends after 15 minutes, and a second cookie beside it, named after the link, keeps that link open on this device for 12 hours. Both hold random keys that only our own server can read.\n'),
                E'- Sign in codes are deleted after **10 minutes**, and the count of tries after **a day**.\n',
                E'- Sign in codes are deleted after **10 minutes**, and the count of tries after **a day**.\n- What we keep when you open a shared link is deleted after **12 months**, and its codes after **10 minutes**.\n'))
          ELSE s END
          ORDER BY s_ord)
        FROM jsonb_array_elements(p->'sections') WITH ORDINALITY AS secs(s, s_ord)))
      ELSE p END
      ORDER BY p_ord), '[]'::jsonb)
    FROM jsonb_array_elements(p_payload->'pages'->'list') WITH ORDINALITY AS pages(p, p_ord)))
  END
$fn$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $do$
DECLARE
  v_pub   content.site_versions%ROWTYPE;
  v_draft content.site_versions%ROWTYPE;
  v_new   jsonb;
  v_top   integer;
BEGIN
  PERFORM pg_advisory_xact_lock(hashtext('content.site_versions'));
  SELECT coalesce(max(version), 0) INTO v_top FROM content.site_versions;

  SELECT * INTO v_draft FROM content.site_versions WHERE status = 'draft';
  IF FOUND THEN
    -- A draft keeps its place above the new published version.
    UPDATE content.site_versions
    SET version = v_top + 2, payload = pg_temp.privacy_with_share_links(payload), revision = revision + 1
    WHERE status = 'draft';
  END IF;

  SELECT * INTO v_pub FROM content.site_versions WHERE status = 'published';
  IF NOT FOUND THEN
    RETURN;
  END IF;
  v_new := pg_temp.privacy_with_share_links(v_pub.payload);
  IF v_new = v_pub.payload THEN
    RETURN; -- no privacy page, or it already says this
  END IF;
  UPDATE content.site_versions SET status = 'archived' WHERE status = 'published';
  INSERT INTO content.site_versions (version, status, payload, editor_meta, published_at, published_by_name, note)
  VALUES (v_top + 1, 'published', v_new, v_pub.editor_meta, now(), 'Mission Control',
          'Privacy page: what a shared link keeps, added with the release of 7 Dec 2026');
END
$do$;
-- +goose StatementEnd

-- +goose Down
-- Words a shopper has read are not taken back by a rollback; Mission Control > Pages edits them if ever needed.
SELECT 1;
