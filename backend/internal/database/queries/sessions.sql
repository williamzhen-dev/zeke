-- name: CreateSession :execrows
-- Inserts nothing if the password changed after it was verified. The row lock
-- makes a concurrent password change wait, or be seen.
INSERT INTO sessions (token_hash, artist_id, last_seen_at, expires_at)
SELECT @token_hash, id, @now, @expires_at
FROM artists
WHERE id = @artist_id AND password_hash = @password_hash::text
FOR SHARE;

-- name: TouchSession :one
UPDATE sessions SET last_seen_at = @now
FROM artists
WHERE sessions.token_hash = @token_hash
  AND artists.id = sessions.artist_id
  AND sessions.expires_at > @now
  AND sessions.last_seen_at > @idle_cutoff
RETURNING artists.id, artists.name, artists.email;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = @token_hash;

-- name: DeleteArtistSessions :exec
DELETE FROM sessions WHERE artist_id = @artist_id;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= @now OR last_seen_at <= @idle_cutoff;
