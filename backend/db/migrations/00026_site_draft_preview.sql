-- +goose Up
-- Preview of the unpublished site (S6f). The store shows the draft only to someone holding a signed link, and it
-- reads the draft through this one function: it hands back the payload of the draft that matches both the version
-- and the revision in the link, never the editor notes, and never a published row. A discarded draft that is
-- started again restarts its revision at 1 under a new version, so matching both stops an old link showing a
-- different draft. The function is owned by the migration role, which can read content.site_versions, and runs
-- with a fixed search path.
-- +goose StatementBegin
CREATE FUNCTION content_public.site_draft_v1(p_version integer, p_revision integer)
RETURNS TABLE (payload jsonb)
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = pg_catalog, pg_temp
AS $fn$
  SELECT s.payload
    FROM content.site_versions s
   WHERE s.status = 'draft' AND s.version = p_version AND s.revision = p_revision
$fn$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION content_public.site_draft_v1(integer, integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION content_public.site_draft_v1(integer, integer) TO store_api, mc_api;

-- +goose Down
DROP FUNCTION content_public.site_draft_v1(integer, integer);
