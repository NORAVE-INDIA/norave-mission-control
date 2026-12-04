-- name: ListAIBots :many
SELECT b.bot_key, b.name, b.description, b.prompt, b.enabled, b.seed_hash, b.updated_at,
       coalesce(s.full_name, '')::text AS updated_by_name
  FROM admin.ai_bots b LEFT JOIN admin.staff_users s ON s.id = b.updated_by
 ORDER BY b.bot_key <> 'product_seo', b.name; -- the main bot first, the menu's bots after it

-- name: GetAIBot :one
SELECT bot_key, name, description, prompt, enabled, seed_hash FROM admin.ai_bots WHERE bot_key = $1;

-- name: SeedAIBot :exec
-- Adds a built-in bot when it is missing, and gives an unedited one (its words still match the hash it started from)
-- the new built-in words. An edited bot keeps its words.
INSERT INTO admin.ai_bots (bot_key, name, description, prompt, seed_hash)
VALUES (sqlc.arg(bot_key), sqlc.arg(name), sqlc.arg(description), sqlc.arg(prompt), sqlc.arg(seed_hash))
ON CONFLICT (bot_key) DO UPDATE SET
  name = EXCLUDED.name, description = EXCLUDED.description,
  prompt = CASE WHEN encode(sha256(convert_to(admin.ai_bots.prompt, 'UTF8')), 'hex') = admin.ai_bots.seed_hash
                THEN EXCLUDED.prompt ELSE admin.ai_bots.prompt END,
  seed_hash = EXCLUDED.seed_hash
WHERE admin.ai_bots.seed_hash <> EXCLUDED.seed_hash OR admin.ai_bots.name <> EXCLUDED.name OR admin.ai_bots.description <> EXCLUDED.description;

-- name: UpdateAIBot :one
UPDATE admin.ai_bots SET prompt = sqlc.arg(prompt), enabled = sqlc.arg(enabled), updated_by = sqlc.narg(updated_by)::uuid, updated_at = now()
 WHERE bot_key = sqlc.arg(bot_key)
RETURNING bot_key, name, description, prompt, enabled, seed_hash, updated_at;
