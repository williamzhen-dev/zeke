-- name: HitRateLimit :one
INSERT INTO rate_limits AS r (key, hits, expires_at)
VALUES (@key, 1, @window_end)
ON CONFLICT (key) DO UPDATE SET
    hits = CASE WHEN r.expires_at <= @now THEN 1 ELSE r.hits + 1 END,
    expires_at = CASE WHEN r.expires_at <= @now THEN excluded.expires_at ELSE r.expires_at END
RETURNING hits, expires_at;

-- name: ClearRateLimit :exec
DELETE FROM rate_limits WHERE key = @key;

-- name: DeleteExpiredRateLimits :exec
DELETE FROM rate_limits WHERE expires_at <= @now;
