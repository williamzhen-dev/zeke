-- name: CreatePasswordToken :exec
INSERT INTO password_tokens (token_hash, artist_id, expires_at)
VALUES (@token_hash, @artist_id, @expires_at);

-- name: ConsumePasswordToken :one
-- Deleting is what makes a link single-use under concurrent requests.
DELETE FROM password_tokens
WHERE token_hash = @token_hash AND expires_at > @now
RETURNING artist_id;

-- name: DeleteArtistPasswordTokens :exec
DELETE FROM password_tokens WHERE artist_id = @artist_id;

-- name: DeleteExpiredPasswordTokens :exec
DELETE FROM password_tokens WHERE expires_at <= @now;
