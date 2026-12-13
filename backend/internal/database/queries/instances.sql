-- name: CreateInstance :one
-- Starting while a live instance exists keeps its expiry, so repeated starts
-- cannot extend it. An expired row is replaced with a fresh expiry.
INSERT INTO instances (team_id, challenge_id, expires_at)
VALUES (@team_id, @challenge_id, now() + make_interval(secs => @ttl_seconds::int))
ON CONFLICT (team_id, challenge_id) DO UPDATE
SET expires_at = CASE WHEN instances.expires_at <= now()
                      THEN EXCLUDED.expires_at ELSE instances.expires_at END
RETURNING *;

-- name: ExtendInstance :one
-- Adds extend_seconds to the expiry, capped at now() + max_seconds.
-- No row means there is no live instance.
UPDATE instances
SET expires_at = LEAST(expires_at + make_interval(secs => @extend_seconds::int),
                       now() + make_interval(secs => @max_seconds::int))
WHERE team_id = @team_id AND challenge_id = @challenge_id AND expires_at > now()
RETURNING *;

-- name: GetLiveInstance :one
-- No row means there is no live instance.
SELECT * FROM instances
WHERE team_id = $1 AND challenge_id = $2 AND expires_at > now();

-- name: DeleteInstance :exec
DELETE FROM instances WHERE team_id = $1 AND challenge_id = $2;

-- name: ClaimExpiredInstances :many
DELETE FROM instances WHERE expires_at <= now() RETURNING team_id, challenge_id;

-- name: ListLiveInstances :many
SELECT team_id, challenge_id FROM instances WHERE expires_at > now();

-- name: ListLiveInstancesAdmin :many
SELECT i.team_id, t.name AS team_name,
       i.challenge_id, c.title AS challenge_title,
       i.expires_at
FROM instances i
JOIN teams t      ON t.id = i.team_id
JOIN challenges c ON c.id = i.challenge_id
WHERE i.expires_at > now()
ORDER BY i.expires_at;
